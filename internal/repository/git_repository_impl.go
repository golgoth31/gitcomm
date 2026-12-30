package repository

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	gitconfig "github.com/golgoth31/gitcomm/pkg/git/config"
)

const (
	// maxDiffSize is the maximum size in bytes of diff content before showing metadata only
	maxDiffSize = 5000
	// maxRawDiffSize is the maximum size in bytes of condensed rtk diffs sent to AI
	maxRawDiffSize = 50000
	// maxMetadataReadBytes caps how much of a large file is read when counting lines
	maxMetadataReadBytes = 64 * 1024
	// gitExitDelay is how long a cancelled git process may take to exit before it is killed
	gitExitDelay = time.Second
	// minGitMajor is the minimum required git major version
	minGitMajor = 2
	// minGitMinor is the minimum required git minor version (for SSH signing support)
	minGitMinor = 34
)

// contextKey is a type for context keys to avoid collisions
type contextKey string

const (
	// IncludeNewFilesKey is the context key for controlling whether new files are included in repository state
	// This key is used to pass the addAll flag from service layer to repository layer via context
	IncludeNewFilesKey contextKey = "includeNewFiles"
	// AllowEmptyKey records explicit confirmation for this commit workflow only.
	AllowEmptyKey contextKey = "allowEmpty"
)

// gitRepositoryImpl implements GitRepository using external git CLI commands
type gitRepositoryImpl struct {
	path      string               // Repository root path
	indexPath string               // Absolute path of the git index file
	gitBin    string               // Resolved path to git executable
	rtkBin    string               // Resolved path to rtk executable (empty if not found)
	useRTK    bool                 // Whether to proxy git commands through rtk
	config    *gitconfig.GitConfig // Git configuration
	noSign    bool                 // When true, pass --no-gpg-sign even if git config enables signing
}

// NewGitRepository creates a new GitRepository implementation using external git CLI.
// When noRTK is true, rtk proxy is disabled even if rtk is available on PATH.
func NewGitRepository(repoPath string, noSign bool, noRTK bool) (GitRepository, error) {
	// Lookup git executable (FR-016)
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return nil, ErrGitNotFound
	}

	// Validate git version >= 2.34.0 (FR-016)
	if err := validateGitVersion(gitBin); err != nil {
		return nil, err
	}

	// Check if rtk is available for proxying git commands
	var rtkBin string
	var useRTK bool
	if !noRTK {
		if rtkPath, rtkErr := exec.LookPath("rtk"); rtkErr == nil && isRTKGitProxy(rtkPath) {
			rtkBin = rtkPath
			useRTK = true
			utils.Logger.Debug().Str("rtk", rtkPath).Msg("rtk found, proxying git commands through rtk")
		} else {
			utils.Logger.Debug().Msg("rtk not found or not a git proxy, using git directly")
		}
	} else {
		utils.Logger.Debug().Msg("rtk disabled by --no-rtk flag")
	}

	path := repoPath
	if path == "" {
		var err error
		path, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("failed to get current directory: %w", err)
		}
	}

	path, indexPath, err := resolveRepoPaths(gitBin, path)
	if err != nil {
		return nil, err
	}

	extractor := gitconfig.NewCLIConfigExtractor(gitBin)
	gitConfig := extractor.Extract(path)

	return &gitRepositoryImpl{
		path:      path,
		indexPath: indexPath,
		gitBin:    gitBin,
		rtkBin:    rtkBin,
		useRTK:    useRTK,
		config:    gitConfig,
		noSign:    noSign,
	}, nil
}

// UsesRTK returns true if git commands are being proxied through rtk
func (r *gitRepositoryImpl) UsesRTK() bool {
	return r.useRTK
}

// SigningHint returns advice when an SSH signing key is configured but unused because
// commit.gpgsign is unset, and "" otherwise.
func (r *gitRepositoryImpl) SigningHint() string {
	if r.noSign || r.config.GPGFormat != "ssh" || r.config.SigningKey == "" || r.config.CommitGPGSignSet {
		return ""
	}
	return "Commits will not be signed: an SSH signing key is configured but commit.gpgsign is unset. To sign, run: git config --global commit.gpgsign true"
}

// validateGitVersion checks that git version is >= 2.34.0 (required for SSH signing support)
func validateGitVersion(gitBin string) error {
	cmd := exec.Command(gitBin, "--version")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: failed to run git --version: %v", ErrGitVersionTooOld, err)
	}

	// Parse "git version X.Y.Z" or "git version X.Y.Z (Apple Git-NNN)"
	output := strings.TrimSpace(stdout.String())
	parts := strings.Fields(output)
	if len(parts) < 3 {
		return fmt.Errorf("%w: unexpected git version output: %s", ErrGitVersionTooOld, output)
	}

	versionStr := parts[2]
	versionParts := strings.Split(versionStr, ".")
	if len(versionParts) < 2 {
		return fmt.Errorf("%w: unable to parse git version: %s", ErrGitVersionTooOld, versionStr)
	}

	major, err := strconv.Atoi(versionParts[0])
	if err != nil {
		return fmt.Errorf("%w: unable to parse major version: %s", ErrGitVersionTooOld, versionStr)
	}

	minor, err := strconv.Atoi(versionParts[1])
	if err != nil {
		return fmt.Errorf("%w: unable to parse minor version: %s", ErrGitVersionTooOld, versionStr)
	}

	if major < minGitMajor || (major == minGitMajor && minor < minGitMinor) {
		return fmt.Errorf("%w: found %s, need >= %d.%d.0", ErrGitVersionTooOld, versionStr, minGitMajor, minGitMinor)
	}

	utils.Logger.Debug().Str("version", versionStr).Msg("Git version validated")
	return nil
}

// gitCommand describes one git invocation.
type gitCommand struct {
	args   []string
	env    []string // nil inherits the process environment
	stdin  string
	direct bool // bypass rtk: for global git options and plumbing output rtk does not preserve
}

// execGit executes a git command, proxied through rtk when available.
// rtk preserves raw output when porcelain/machine-readable flags are used.
func (r *gitRepositoryImpl) execGit(ctx context.Context, args ...string) (string, error) {
	return r.runGit(ctx, gitCommand{args: args})
}

// runGit executes a git command in the repository and returns its stdout.
func (r *gitRepositoryImpl) runGit(ctx context.Context, command gitCommand) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var cmd *exec.Cmd
	if r.useRTK && !command.direct {
		// rtk doesn't support git's global -C flag, so run in the repo directory
		cmd = exec.CommandContext(ctx, r.rtkBin, append([]string{"git"}, command.args...)...)
		cmd.Dir = r.path
	} else {
		cmd = exec.CommandContext(ctx, r.gitBin, append([]string{"-C", r.path}, command.args...)...)
	}
	// Let git remove its lock files when cancelled; kill it if it does not exit.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = gitExitDelay
	cmd.Env = command.env
	if command.stdin != "" {
		cmd.Stdin = strings.NewReader(command.stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	startTime := time.Now()
	err := cmd.Run()
	subcommand := gitSubcommand(command.args)
	logEvent := utils.Logger.Debug().
		Str("subcommand", subcommand).
		Int("argc", len(command.args)).
		Dur("duration", time.Since(startTime))
	if err == nil {
		logEvent.Int("exit_code", 0).Msg("git command succeeded")
		return stdout.String(), nil
	}

	exitCode := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode = exitErr.ExitCode()
	}
	detail := strings.TrimSpace(stderr.String())
	if exitErr == nil && detail == "" {
		detail = err.Error()
	}
	failure := categorizeError(subcommand, command.args, exitCode, detail)
	if generic, ok := failure.(*ErrGitCommandFailed); ok && subcommand == "commit" && exitErr != nil {
		// Only commit stdout is diagnostic. It can list file names, so do not categorize it.
		if output := strings.TrimSpace(stdout.String()); output != "" {
			detail = strings.TrimSpace(detail + "\n" + output)
			generic.Stderr = detail
		}
	}
	logEvent.Int("exit_code", exitCode).Str("detail", detail).Msg("git command failed")
	if ctx.Err() != nil {
		return "", fmt.Errorf("git %s interrupted: %w", subcommand, ctx.Err())
	}
	return "", failure
}

// gitSubcommand returns the first argument that is not a global option.
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++ // skip its value
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

// categorizeError parses stderr and exit code to produce a categorized error type (FR-006)
func categorizeError(command string, args []string, exitCode int, stderr string) error {
	stderrLower := strings.ToLower(stderr)

	// Check for specific error patterns
	if strings.Contains(stderrLower, "not a git repository") {
		return utils.ErrNotGitRepository
	}

	if strings.Contains(stderrLower, "permission denied") {
		return fmt.Errorf("%w: %s", ErrGitPermissionDenied, strings.TrimSpace(stderr))
	}

	if strings.Contains(stderrLower, "signing failed") ||
		strings.Contains(stderrLower, "gpg failed") ||
		strings.Contains(stderrLower, "error signing") ||
		strings.Contains(stderrLower, "load public key") {
		return fmt.Errorf("%w: %s", ErrGitSigningFailed, strings.TrimSpace(stderr))
	}

	if strings.Contains(stderrLower, "pathspec") ||
		strings.Contains(stderrLower, "does not exist") {
		return fmt.Errorf("%w: %s", ErrGitFileNotFound, strings.TrimSpace(stderr))
	}

	// Generic command failure
	return &ErrGitCommandFailed{
		Command:  command,
		Args:     args,
		ExitCode: exitCode,
		Stderr:   strings.TrimSpace(stderr),
	}
}

// parseStatus parses `git status --porcelain=v1 -z` output into staged and unstaged file lists.
func parseStatus(output string) (staged []model.FileChange, unstaged []model.FileChange) {
	staged = []model.FileChange{}
	unstaged = []model.FileChange{}
	for _, entry := range parseStatusEntries(output) {
		if entry.isStaged() {
			staged = append(staged, model.FileChange{Path: entry.path, Status: porcelainStatusToString(entry.index)})
		}
		if entry.worktree != ' ' {
			status := porcelainStatusToString(entry.worktree)
			// Untracked files ('?') are mapped as "added" for worktree display
			if entry.isUntracked() {
				status = "added"
			}
			unstaged = append(unstaged, model.FileChange{Path: entry.path, Status: status})
		}
	}
	return staged, unstaged
}

// statusEntry is one porcelain record: "XY PATH", X being the index and Y the worktree status.
type statusEntry struct {
	index    byte
	worktree byte
	path     string
}

func (e statusEntry) isStaged() bool {
	return e.index != ' ' && e.index != '?' && e.index != '!'
}

func (e statusEntry) isUntracked() bool {
	return e.worktree == '?'
}

func parseStatusEntries(output string) []statusEntry {
	var entries []statusEntry
	parts := strings.Split(output, "\x00")
	for i := 0; i < len(parts); i++ {
		record := parts[i]
		if len(record) < 4 || record[2] != ' ' {
			continue
		}
		entry := statusEntry{index: record[0], worktree: record[1], path: record[3:]}
		if !isValidPorcelainCode(entry.index) || !isValidPorcelainCode(entry.worktree) {
			continue
		}
		entries = append(entries, entry)
		// Rename/copy records are "XY DEST NUL ORIG NUL".
		if strings.ContainsAny(record[:2], "RC") {
			i++
		}
	}
	return entries
}

// parseDiff parses `git diff --cached --unified=0` output into a per-file diff map.
// Binary files map to an empty diff.
// Only used in direct git mode (not rtk, which provides condensed output via RawDiff).
func parseDiff(output string) map[string]string {
	const header = "diff --git "
	result := make(map[string]string)

	// Content lines are always prefixed, so only a header can start a line this way.
	for _, chunk := range strings.Split("\n"+output, "\n"+header) {
		chunk = strings.TrimSpace(chunk)
		filePath := extractPathFromDiff(chunk)
		if filePath == "" {
			continue
		}
		if strings.Contains(chunk, "\nBinary files ") || strings.Contains(chunk, "\nGIT binary patch") {
			result[filePath] = ""
			continue
		}
		result[filePath] = header + chunk
	}

	return result
}

// extractPathFromDiff extracts the new path from a file diff that starts with
// "a/<old> b/<new>". Git C-quotes paths that contain special characters.
func extractPathFromDiff(chunk string) string {
	header, rest, _ := strings.Cut(chunk, "\n")

	// Renames and copies state the new path on a line of its own.
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "@@") {
			break
		}
		for _, prefix := range []string{"rename to ", "copy to "} {
			if path, ok := strings.CutPrefix(line, prefix); ok {
				return unquotePath(path)
			}
		}
	}

	// Otherwise both paths are equal, so the header splits in the middle.
	if len(header)%2 == 0 {
		return ""
	}
	oldPath, newPath := unquotePath(header[:len(header)/2]), unquotePath(header[len(header)/2+1:])
	path, ok := strings.CutPrefix(newPath, "b/")
	if !ok || oldPath != "a/"+path {
		return ""
	}
	return path
}

func unquotePath(path string) string {
	if strings.HasPrefix(path, `"`) {
		if unquoted, err := strconv.Unquote(path); err == nil {
			return unquoted
		}
	}
	return path
}

// isBinaryFile checks if a file is binary by reading the first 512 bytes
// and checking for NUL bytes or known binary file extensions
func (r *gitRepositoryImpl) isBinaryFile(filePath string) bool {
	// Check known binary extensions first
	ext := strings.ToLower(filepath.Ext(filePath))
	binaryExts := map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
		".ico": true, ".webp": true, ".svg": true, ".tiff": true, ".tif": true,
		".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".zip": true, ".tar": true, ".gz": true, ".bz2": true, ".xz": true,
		".7z": true, ".rar": true, ".jar": true, ".war": true,
		".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
		".ppt": true, ".pptx": true, ".odt": true, ".ods": true,
		".mp3": true, ".mp4": true, ".avi": true, ".mkv": true, ".mov": true,
		".wav": true, ".flac": true, ".ogg": true, ".webm": true,
		".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
		".class": true, ".pyc": true, ".pyo": true, ".o": true, ".a": true,
		".wasm": true, ".bin": true, ".dat": true, ".db": true, ".sqlite": true,
	}
	if binaryExts[ext] {
		return true
	}

	// Read first 512 bytes and check for NUL bytes
	fullPath, err := safeRepoPath(r.path, filePath)
	if err != nil {
		return false
	}
	file, err := os.Open(fullPath)
	if err != nil {
		return false
	}
	defer file.Close()

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil {
		return false
	}

	for i := 0; i < n; i++ {
		if buffer[i] == 0 {
			return true
		}
	}

	return false
}

// isValidPorcelainCode returns true if the byte is a valid git porcelain v1 status code.
// Valid codes: ' ' (unmodified), M, T (type changed), A, D, R, C, U (unmerged), ? (untracked), ! (ignored).
func isValidPorcelainCode(c byte) bool {
	switch c {
	case ' ', 'M', 'T', 'A', 'D', 'R', 'C', 'U', '?', '!':
		return true
	default:
		return false
	}
}

// porcelainStatusToString converts a porcelain status character to string representation
func porcelainStatusToString(c byte) string {
	switch c {
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	case 'M':
		return "modified"
	case 'T':
		return "type changed"
	case 'R':
		return "renamed"
	case 'C':
		return "copied"
	case 'U':
		return "unmerged"
	case '?':
		return "untracked"
	default:
		return "unmodified"
	}
}

// GetRepositoryState retrieves the current repository state, including computed diffs for staged files.
// For each staged file, this method uses git diff to compute a unified diff (patch format) between staged and HEAD.
// The diff computation is optimized for token usage:
//   - Uses 0 lines of context (minimal token usage)
//   - For files/diffs exceeding maxDiffSize, shows only metadata (file size, line count, change summary)
//   - Binary files have empty diff
//   - With rtk, the condensed diff goes to RawDiff (cut at maxRawDiffSize) and per-file diffs stay empty
//
// A failing git status or git diff is returned as an error; no partial state is returned.
//
// Filtering behavior:
//   - New files (added status) are excluded when includeNewFiles context value is false
//   - Modified, deleted, renamed files are always included regardless of flag
//   - When context value is not present, defaults to including all files (backward compatible)
//
// Unstaged files always have empty diff field (FR-011).
func (r *gitRepositoryImpl) GetRepositoryState(ctx context.Context) (*model.RepositoryState, error) {
	// Extract includeNewFiles from context (default: true for backward compatibility)
	includeNewFiles := true
	if val := ctx.Value(IncludeNewFilesKey); val != nil {
		if includeNewFilesVal, ok := val.(bool); ok {
			includeNewFiles = includeNewFilesVal
		}
	}

	// Get status (porcelain format for structured parsing — rtk preserves this format)
	statusOut, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	staged, unstaged := parseStatus(statusOut)

	// Apply filtering to staged files
	state := &model.RepositoryState{
		StagedFiles:   []model.FileChange{},
		UnstagedFiles: unstaged,
	}

	for _, file := range staged {
		// Skip new files when includeNewFiles is false
		if file.Status == "added" && !includeNewFiles {
			continue
		}
		state.StagedFiles = append(state.StagedFiles, file)
	}

	if r.useRTK {
		// With rtk: get condensed diff output and store as-is for the AI prompt.
		// No per-file diff parsing needed — rtk produces a human/LLM-optimized format.
		diffOut, err := r.execGit(ctx, "diff", "--cached")
		if err != nil {
			return nil, fmt.Errorf("failed to get staged diffs: %w", err)
		}
		state.RawDiff = truncateDiff(strings.TrimSpace(diffOut), maxRawDiffSize)
		utils.Logger.Debug().Int("raw_diff_len", len(state.RawDiff)).Msg("rtk diff output captured for AI prompt")
	} else {
		diffOut, err := r.runGit(ctx, gitCommand{direct: true, args: []string{
			// Pin the output format parseDiff expects, whatever the user's git config says
			"-c", "core.quotePath=false", "-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false",
			"diff", "--cached", "--unified=0", "--no-color", "--no-ext-diff",
		}})
		if err != nil {
			return nil, fmt.Errorf("failed to get staged diffs: %w", err)
		}

		diffs := parseDiff(diffOut)

		for i, file := range state.StagedFiles {
			diff, ok := diffs[file.Path]
			if !ok {
				continue
			}
			if diff == "" || r.isBinaryFile(file.Path) {
				state.StagedFiles[i].Diff = ""
				continue
			}
			state.StagedFiles[i].Diff = r.applySizeLimit(diff, file.Path, file.Status)
		}
	}

	return state, nil
}

// truncateDiff cuts diff to at most limit bytes, at a line boundary when there is one so
// that no partial credential escapes redaction.
func truncateDiff(diff string, limit int) string {
	if len(diff) <= limit {
		return diff
	}
	cut := strings.LastIndexByte(diff[:limit], '\n')
	if cut < 0 {
		cut = limit
		for cut > 0 && !utf8.RuneStart(diff[cut]) {
			cut--
		}
	}
	return diff[:cut] + "\n[diff truncated]"
}

// CreateCommit creates a git commit with the given message.
// The message is passed on stdin (-F -) so it never appears on the process argv.
// A signing failure is returned to the caller; there is no unsigned fallback.
func (r *gitRepositoryImpl) CreateCommit(ctx context.Context, message *model.CommitMessage) error {
	formatter := &formattingService{}
	commitMsg := formatter.format(message)

	if message.Signoff {
		userName := sanitizeGitIdentity(r.config.UserName)
		userEmail := sanitizeGitIdentity(r.config.UserEmail)
		if userName != "" && userEmail != "" {
			commitMsg += fmt.Sprintf("\n\nSigned-off-by: %s <%s>", userName, userEmail)
		}
	}

	commitEnv := append(os.Environ(),
		"GIT_AUTHOR_NAME="+r.config.UserName,
		"GIT_AUTHOR_EMAIL="+r.config.UserEmail,
		"GIT_COMMITTER_NAME="+r.config.UserName,
		"GIT_COMMITTER_EMAIL="+r.config.UserEmail,
	)

	signed := r.signsWithSSH()
	args := []string{"commit"}
	if signed {
		args = []string{
			"-c", "gpg.format=ssh",
			"-c", "user.signingkey=" + r.config.SigningKey,
			"-c", "commit.gpgsign=true",
			"commit", "-S",
		}
	} else if r.noSign {
		args = append(args, "--no-gpg-sign")
	}
	if ctx != nil && ctx.Value(AllowEmptyKey) == true {
		args = append(args, "--allow-empty")
	}
	args = append(args, "-F", "-")
	if _, err := r.runGit(ctx, gitCommand{args: args, env: commitEnv, stdin: commitMsg, direct: signed}); err != nil {
		if signed {
			return fmt.Errorf("failed to create signed commit: %w", err)
		}
		return fmt.Errorf("failed to create commit: %w", err)
	}

	return nil
}

// StageModifiedFiles stages all modified (but not untracked) files in the repository
func (r *gitRepositoryImpl) StageModifiedFiles(ctx context.Context) (*model.AutoStagingResult, error) {
	return r.stageWorktree(ctx, false)
}

// StageAllFilesIncludingUntracked stages all modified and untracked files in the repository (equivalent to git add -A)
func (r *gitRepositoryImpl) StageAllFilesIncludingUntracked(ctx context.Context) (*model.AutoStagingResult, error) {
	return r.stageWorktree(ctx, true)
}

func (r *gitRepositoryImpl) stageWorktree(ctx context.Context, includeUntracked bool) (*model.AutoStagingResult, error) {
	statusOut, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	var filesToStage []string
	for _, entry := range parseStatusEntries(statusOut) {
		if entry.worktree != ' ' && (includeUntracked || !entry.isUntracked()) {
			filesToStage = append(filesToStage, entry.path)
		}
	}
	return r.stageFiles(ctx, filesToStage)
}

// stageFiles stages all files or none: on failure the index is put back as it was.
func (r *gitRepositoryImpl) stageFiles(ctx context.Context, filesToStage []string) (*model.AutoStagingResult, error) {
	result := &model.AutoStagingResult{StagedFiles: []string{}, FailedFiles: []model.StagingFailure{}, Success: true}
	if len(filesToStage) == 0 {
		return result, nil
	}

	index, err := r.readIndex()
	if err != nil {
		return nil, err
	}
	if _, err := r.execGit(ctx, append([]string{"add", "--"}, filesToStage...)...); err == nil {
		result.StagedFiles = filesToStage
		return result, nil
	}

	// Retry one by one to find out which files fail
	for _, file := range filesToStage {
		if ctx.Err() != nil {
			break
		}
		if _, err := r.execGit(ctx, "add", "--", file); err != nil {
			result.FailedFiles = append(result.FailedFiles, model.StagingFailure{FilePath: file, Error: err})
		}
	}
	if ctx.Err() == nil && len(result.FailedFiles) == 0 {
		result.StagedFiles = filesToStage
		return result, nil
	}

	result.Success = false
	stagingErr := ctx.Err()
	if stagingErr == nil {
		stagingErr = result.FailedFiles[0].Error
	}
	stagingErr = fmt.Errorf("%w: %s: %w", utils.ErrStagingFailed, strings.Join(result.GetFailedFilePaths(), ", "), stagingErr)
	if err := r.writeIndex(index); err != nil {
		stagingErr = errors.Join(stagingErr, err)
	}
	return result, stagingErr
}

// signsWithSSH reports whether gitcomm requests SSH signing itself. Otherwise git's own
// configuration applies. Signing is delegated to the git CLI either way.
func (r *gitRepositoryImpl) signsWithSSH() bool {
	return !r.noSign && r.config.CommitGPGSign && r.config.GPGFormat == "ssh" && r.config.SigningKey != ""
}

// generateMetadata generates metadata string for large files/diffs
func (r *gitRepositoryImpl) generateMetadata(filePath string, status string) string {
	fullPath, err := safeRepoPath(r.path, filePath)
	if err != nil {
		return fmt.Sprintf("file: %s\nsize: unknown\nlines: unknown\nchanges: %s", filePath, status)
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return fmt.Sprintf("file: %s\nsize: unknown\nlines: unknown\nchanges: %s", filePath, status)
	}

	lineCount := 0
	truncated := false
	file, err := os.Open(fullPath)
	if err == nil {
		defer file.Close()
		limited := io.LimitReader(file, maxMetadataReadBytes+1)
		scanner := bufio.NewScanner(limited)
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 64*1024)
		var readBytes int64
		for scanner.Scan() {
			lineCount++
			readBytes += int64(len(scanner.Bytes()) + 1)
			if readBytes > maxMetadataReadBytes {
				truncated = true
				break
			}
		}
	}

	lines := fmt.Sprintf("%d", lineCount)
	if truncated || info.Size() > maxMetadataReadBytes {
		lines = fmt.Sprintf("%d+", lineCount)
	}
	return fmt.Sprintf("file: %s\nsize: %d bytes\nlines: %s\nchanges: %s", filePath, info.Size(), lines, status)
}

// applySizeLimit checks if diff exceeds 5000 characters and replaces with metadata if needed.
// This token optimization ensures large files/diffs don't consume excessive tokens for AI models.
func (r *gitRepositoryImpl) applySizeLimit(diff string, filePath string, status string) string {
	if len(diff) > maxDiffSize {
		return r.generateMetadata(filePath, status)
	}
	return diff
}

// formattingService is a temporary helper for formatting
// TODO: Use the actual service once dependency injection is set up
type formattingService struct{}

func (f *formattingService) format(message *model.CommitMessage) string {
	var parts []string

	header := message.Type
	if message.Scope != "" {
		header = fmt.Sprintf("%s(%s)", header, message.Scope)
	}
	header = fmt.Sprintf("%s: %s", header, message.Subject)
	parts = append(parts, header)

	if message.Body != "" {
		parts = append(parts, "")
		parts = append(parts, message.Body)
	}

	if message.Footer != "" {
		parts = append(parts, "")
		parts = append(parts, message.Footer)
	}

	return strings.Join(parts, "\n")
}

// resolveRepoPaths returns the absolute paths of the repository root and of the git index file.
func resolveRepoPaths(gitBin, path string) (root, indexPath string, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve repository path: %w", err)
	}

	cmd := exec.Command(gitBin, "-C", abs, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-path", "index")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(strings.ToLower(stderr.String()), "not a git repository") {
			return "", "", utils.ErrNotGitRepository
		}
		return "", "", fmt.Errorf("failed to resolve git repository root: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	root, indexPath, _ = strings.Cut(strings.TrimSpace(stdout.String()), "\n")
	if root == "" || indexPath == "" {
		return "", "", utils.ErrNotGitRepository
	}
	return root, indexPath, nil
}

func isRTKGitProxy(rtkPath string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, rtkPath, "git", "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "git version")
}

func safeRepoPath(repoRoot, filePath string) (string, error) {
	if filePath == "" {
		return "", fmt.Errorf("empty file path")
	}
	if filepath.IsAbs(filePath) {
		return "", fmt.Errorf("absolute paths are not allowed: %s", filePath)
	}

	cleaned := filepath.Clean(filePath)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes repository: %s", filePath)
	}

	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", fmt.Errorf("failed to resolve repository root: %w", err)
	}
	absFull, err := filepath.Abs(filepath.Join(absRoot, cleaned))
	if err != nil {
		return "", fmt.Errorf("failed to resolve file path: %w", err)
	}

	rel, err := filepath.Rel(absRoot, absFull)
	if err != nil {
		return "", fmt.Errorf("failed to relativize path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes repository: %s", filePath)
	}
	return absFull, nil
}

func sanitizeGitIdentity(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "<", "")
	value = strings.ReplaceAll(value, ">", "")
	return strings.TrimSpace(value)
}
