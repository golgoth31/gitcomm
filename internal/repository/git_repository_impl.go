package repository

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	gitconfig "github.com/golgoth31/gitcomm/pkg/git/config"
)

const (
	// maxDiffSize is the maximum character count for diff content before showing metadata only
	maxDiffSize = 5000
	// maxRawDiffSize is the maximum character count for condensed rtk diffs sent to AI
	maxRawDiffSize = 50000
	// maxMetadataReadBytes caps how much of a large file is read when counting lines
	maxMetadataReadBytes = 64 * 1024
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
)

// gitRepositoryImpl implements GitRepository using external git CLI commands
type gitRepositoryImpl struct {
	path   string                  // Repository root path
	gitBin string                  // Resolved path to git executable
	rtkBin string                  // Resolved path to rtk executable (empty if not found)
	useRTK bool                    // Whether to proxy git commands through rtk
	config *gitconfig.GitConfig    // Git configuration
	signer *gitconfig.CommitSigner // Commit signer configuration
	noSign bool                    // When true, pass --no-gpg-sign even if git config enables signing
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

	root, err := resolveRepoRoot(gitBin, path)
	if err != nil {
		return nil, err
	}
	path = root

	extractor := gitconfig.NewCLIConfigExtractor(gitBin)
	gitConfig := extractor.Extract(path)

	// Prepare commit signer if SSH signing is configured
	signer := prepareCommitSigner(gitConfig, noSign)

	return &gitRepositoryImpl{
		path:   path,
		gitBin: gitBin,
		rtkBin: rtkBin,
		useRTK: useRTK,
		config: gitConfig,
		signer: signer,
		noSign: noSign,
	}, nil
}

// UsesRTK returns true if git commands are being proxied through rtk
func (r *gitRepositoryImpl) UsesRTK() bool {
	return r.useRTK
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

// execGit executes a git command, proxied through rtk when available.
// rtk preserves raw output when porcelain/machine-readable flags are used,
// so all commands (including status --porcelain and diff --cached) go through this path.
func (r *gitRepositoryImpl) execGit(ctx context.Context, args ...string) (string, string, error) {
	if r.useRTK {
		return r.runGitCommand(ctx, r.rtkBin, true, args...)
	}
	return r.runGitCommand(ctx, r.gitBin, false, args...)
}

// runGitCommand is the shared implementation for executing git commands.
// When viaRTK is true, the command is proxied as: <bin> git <subcommand> <args...>
// with cmd.Dir set to the repo path (rtk doesn't support git's global -C flag).
// Otherwise, -C <path> is prepended to run in the repo directory.
func (r *gitRepositoryImpl) runGitCommand(ctx context.Context, bin string, viaRTK bool, args ...string) (string, string, error) {
	// Handle nil context gracefully
	if ctx == nil {
		ctx = context.Background()
	}

	var cmd *exec.Cmd
	if viaRTK {
		// rtk git <subcommand> <args...> — run in repo directory via cmd.Dir
		rtkArgs := append([]string{"git"}, args...)
		cmd = exec.CommandContext(ctx, bin, rtkArgs...)
		cmd.Dir = r.path
	} else {
		// git -C <path> <args...>
		allArgs := append([]string{"-C", r.path}, args...)
		cmd = exec.CommandContext(ctx, bin, allArgs...)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	startTime := time.Now()
	err := cmd.Run()
	duration := time.Since(startTime)

	subcommand := ""
	if len(args) > 0 {
		subcommand = args[0]
	}

	logEvent := utils.Logger.Debug().
		Str("subcommand", subcommand).
		Int("argc", len(args)).
		Dur("duration", duration)

	if err != nil {
		exitCode := 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		logEvent.Int("exit_code", exitCode).
			Str("stderr", strings.TrimSpace(stderr.String())).
			Msg("git command failed")

		// Categorize the error
		return stdout.String(), stderr.String(), categorizeError(subcommand, args[1:], exitCode, stderr.String())
	}

	logEvent.Int("exit_code", 0).Msg("git command succeeded")
	return stdout.String(), stderr.String(), nil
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
		strings.Contains(stderrLower, "error signing") {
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

// parseStatus parses `git status --porcelain=v1` output into staged and unstaged file lists.
// Supports both newline porcelain and NUL-terminated `-z` porcelain.
func parseStatus(output string) (staged []model.FileChange, unstaged []model.FileChange) {
	if strings.Contains(output, "\x00") {
		return parseStatusZ(output)
	}

	staged = []model.FileChange{}
	unstaged = []model.FileChange{}

	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if len(line) < 4 {
			continue
		}

		if line[2] != ' ' {
			continue
		}

		x := line[0]
		y := line[1]

		if !isValidPorcelainCode(x) || !isValidPorcelainCode(y) {
			continue
		}

		rawPath := unquotePorcelainPath(line[3:])

		filePath := rawPath
		if strings.Contains(rawPath, " -> ") {
			parts := strings.SplitN(rawPath, " -> ", 2)
			filePath = unquotePorcelainPath(parts[1])
		}

		// Staged files: X is not ' ', not '?', not '!'
		if x != ' ' && x != '?' && x != '!' {
			staged = append(staged, model.FileChange{
				Path:   filePath,
				Status: porcelainStatusToString(x),
				Diff:   "",
			})
		}

		// Unstaged/worktree files: Y is not ' '
		if y != ' ' {
			status := porcelainStatusToString(y)
			// Untracked files ('?') are mapped as "added" for worktree display
			if y == '?' {
				status = "added"
			}
			unstaged = append(unstaged, model.FileChange{
				Path:   filePath,
				Status: status,
				Diff:   "", // Unstaged files always have empty diff (FR-011)
			})
		}
	}

	return staged, unstaged
}

func parseStatusZ(output string) (staged []model.FileChange, unstaged []model.FileChange) {
	staged = []model.FileChange{}
	unstaged = []model.FileChange{}

	parts := strings.Split(output, "\x00")
	for i := 0; i < len(parts); i++ {
		entry := parts[i]
		if len(entry) < 4 || entry[2] != ' ' {
			continue
		}
		x := entry[0]
		y := entry[1]
		if !isValidPorcelainCode(x) || !isValidPorcelainCode(y) {
			continue
		}

		// With -z, rename/copy records are "XY DEST NUL ORIG NUL".
		filePath := entry[3:]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if i+1 < len(parts) {
				i++ // consume original path
			}
		}

		if x != ' ' && x != '?' && x != '!' {
			staged = append(staged, model.FileChange{
				Path:   filePath,
				Status: porcelainStatusToString(x),
			})
		}
		if y != ' ' {
			status := porcelainStatusToString(y)
			if y == '?' {
				status = "added"
			}
			unstaged = append(unstaged, model.FileChange{
				Path:   filePath,
				Status: status,
			})
		}
	}
	return staged, unstaged
}

func unquotePorcelainPath(path string) string {
	if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
		unquoted, err := strconv.Unquote(path)
		if err == nil {
			return unquoted
		}
	}
	return path
}

// parseDiff parses `git diff --cached --unified=0` output into a per-file diff map.
// Splits on "diff --git" boundaries, detects binary files, returns map[filepath]diffContent.
// Only used in direct git mode (not rtk, which provides condensed output via RawDiff).
func parseDiff(output string) map[string]string {
	result := make(map[string]string)

	if strings.TrimSpace(output) == "" {
		return result
	}

	// Split on "diff --git" boundaries
	// Each chunk starts with "diff --git a/... b/..."
	chunks := strings.Split(output, "diff --git ")

	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}

		// Re-add the header for proper diff format
		fullChunk := "diff --git " + chunk

		// Extract file path from "a/<path> b/<path>"
		firstLine := strings.SplitN(chunk, "\n", 2)[0]
		filePath := extractPathFromDiffHeader(firstLine)
		if filePath == "" {
			continue
		}

		// Check for binary file
		if strings.Contains(fullChunk, "Binary files") || strings.Contains(fullChunk, "GIT binary patch") {
			result[filePath] = "" // Binary files have empty diff
			continue
		}

		result[filePath] = fullChunk
	}

	return result
}

// extractPathFromDiffHeader extracts the file path from "a/<path> b/<path>" header line
func extractPathFromDiffHeader(header string) string {
	// Header format: "a/<path> b/<path>"
	parts := strings.SplitN(header, " b/", 2)
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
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
// Valid codes: ' ' (unmodified), M, A, D, R, C, U (unmerged), ? (untracked), ! (ignored).
func isValidPorcelainCode(c byte) bool {
	switch c {
	case ' ', 'M', 'A', 'D', 'R', 'C', 'U', '?', '!':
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
//   - For files/diffs exceeding 5000 characters, shows only metadata (file size, line count, change summary)
//   - Binary files have empty diff
//   - Errors are logged but don't stop processing (empty diff is set on error)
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
	statusOut, _, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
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
		diffOut, _, err := r.execGit(ctx, "diff", "--cached")
		if err != nil {
			return nil, fmt.Errorf("failed to get staged diffs: %w", err)
		}
		raw := strings.TrimSpace(diffOut)
		if len(raw) > maxRawDiffSize {
			raw = raw[:maxRawDiffSize] + "\n[diff truncated]"
		}
		state.RawDiff = raw
		utils.Logger.Debug().Int("raw_diff_len", len(state.RawDiff)).Msg("rtk diff output captured for AI prompt")
	} else {
		diffOut, _, err := r.execGit(ctx, "diff", "--cached", "--unified=0")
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

// CaptureStagingState captures the current staging state of the repository for restoration purposes
func (r *gitRepositoryImpl) CaptureStagingState(ctx context.Context) (*model.StagingState, error) {
	statusOut, _, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	staged, _ := parseStatus(statusOut)

	var stagedFiles []string
	for _, file := range staged {
		stagedFiles = append(stagedFiles, file.Path)
	}

	return &model.StagingState{
		StagedFiles:    stagedFiles,
		CapturedAt:     time.Now(),
		RepositoryPath: r.path,
	}, nil
}

// CreateCommit creates a git commit with the given message.
// The message is passed on stdin (-F -) so it never appears on the process argv.
// When SSH signing is enabled, a signing failure is returned to the caller (fail-closed).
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

	if r.signer.Enabled {
		signArgs := []string{
			"-c", "gpg.format=ssh",
			"-c", "user.signingkey=" + r.signer.PublicKeyPath,
			"-c", "commit.gpgsign=true",
			"commit", "-S", "-F", "-",
		}
		if err := r.execGitWithEnvRaw(ctx, commitEnv, commitMsg, signArgs...); err != nil {
			return fmt.Errorf("failed to create signed commit: %w", err)
		}
		return nil
	}

	unsignedArgs := []string{"commit", "-F", "-"}
	if r.noSign {
		unsignedArgs = []string{"commit", "--no-gpg-sign", "-F", "-"}
	}
	if err := r.execGitWithEnv(ctx, commitEnv, commitMsg, unsignedArgs...); err != nil {
		return fmt.Errorf("failed to create commit: %w", err)
	}

	return nil
}

// execGitWithEnv executes a git command with custom environment variables.
// Used for commit commands that need GIT_AUTHOR_NAME/EMAIL and signing config.
// Commit commands are fire-and-forget, so they are proxied through rtk when available.
func (r *gitRepositoryImpl) execGitWithEnv(ctx context.Context, env []string, stdin string, args ...string) error {
	// Handle nil context gracefully
	if ctx == nil {
		ctx = context.Background()
	}

	var cmd *exec.Cmd
	if r.useRTK {
		// rtk git <args...> — run in repo directory via cmd.Dir
		rtkArgs := append([]string{"git"}, args...)
		cmd = exec.CommandContext(ctx, r.rtkBin, rtkArgs...)
		cmd.Dir = r.path
	} else {
		// git -C <path> <args...>
		allArgs := append([]string{"-C", r.path}, args...)
		cmd = exec.CommandContext(ctx, r.gitBin, allArgs...)
	}
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	startTime := time.Now()
	err := cmd.Run()
	duration := time.Since(startTime)

	// Determine subcommand for error categorization
	subcommand := ""
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			subcommand = arg
			break
		}
	}

	logEvent := utils.Logger.Debug().
		Str("subcommand", subcommand).
		Int("argc", len(args)).
		Dur("duration", duration)

	if err != nil {
		exitCode := 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		logEvent.Int("exit_code", exitCode).
			Str("stderr", strings.TrimSpace(stderr.String())).
			Msg("git command failed")
		return categorizeError(subcommand, args, exitCode, stderr.String())
	}

	logEvent.Int("exit_code", 0).Msg("git command succeeded")
	return nil
}

// execGitWithEnvRaw executes a git command with custom environment variables, bypassing rtk.
// Required for signed commits which use git's -c flag (rtk doesn't support -c).
func (r *gitRepositoryImpl) execGitWithEnvRaw(ctx context.Context, env []string, stdin string, args ...string) error {
	// Handle nil context gracefully
	if ctx == nil {
		ctx = context.Background()
	}

	allArgs := append([]string{"-C", r.path}, args...)
	cmd := exec.CommandContext(ctx, r.gitBin, allArgs...)
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	startTime := time.Now()
	err := cmd.Run()
	duration := time.Since(startTime)

	// Determine subcommand for error categorization
	subcommand := ""
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			subcommand = arg
			break
		}
	}

	logEvent := utils.Logger.Debug().
		Str("subcommand", subcommand).
		Int("argc", len(args)).
		Dur("duration", duration)

	if err != nil {
		exitCode := 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		logEvent.Int("exit_code", exitCode).
			Str("stderr", strings.TrimSpace(stderr.String())).
			Msg("git command failed")
		return categorizeError(subcommand, args, exitCode, stderr.String())
	}

	logEvent.Int("exit_code", 0).Msg("git command succeeded")
	return nil
}

// StageAllFiles stages all unstaged files (equivalent to git add -A)
func (r *gitRepositoryImpl) StageAllFiles(ctx context.Context) error {
	_, _, err := r.execGit(ctx, "add", "-A")
	if err != nil {
		return fmt.Errorf("failed to stage files: %w", err)
	}
	return nil
}

// StageModifiedFiles stages all modified (but not untracked) files in the repository
func (r *gitRepositoryImpl) StageModifiedFiles(ctx context.Context) (*model.AutoStagingResult, error) {
	startTime := time.Now()

	statusOut, _, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	_, unstaged := parseStatus(statusOut)
	var filesToStage []string
	for _, file := range unstaged {
		// Untracked files are mapped as "added"; skip them unless -a is used.
		if file.Status == "added" {
			continue
		}
		filesToStage = append(filesToStage, file.Path)
	}

	return r.stageFiles(ctx, filesToStage, startTime)
}

// StageAllFilesIncludingUntracked stages all modified and untracked files in the repository (equivalent to git add -A)
func (r *gitRepositoryImpl) StageAllFilesIncludingUntracked(ctx context.Context) (*model.AutoStagingResult, error) {
	startTime := time.Now()

	statusOut, _, err := r.execGit(ctx, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	_, unstaged := parseStatus(statusOut)
	var filesToStage []string
	for _, file := range unstaged {
		filesToStage = append(filesToStage, file.Path)
	}

	return r.stageFiles(ctx, filesToStage, startTime)
}

func (r *gitRepositoryImpl) stageFiles(ctx context.Context, filesToStage []string, startTime time.Time) (*model.AutoStagingResult, error) {
	if len(filesToStage) == 0 {
		return &model.AutoStagingResult{
				StagedFiles: []string{},
				FailedFiles: []model.StagingFailure{},
				Success:     true,
				Duration:    time.Since(startTime),
			},
			nil
	}

	addArgs := append([]string{"add", "--"}, filesToStage...)
	if _, _, err := r.execGit(ctx, addArgs...); err == nil {
		return &model.AutoStagingResult{
				StagedFiles: filesToStage,
				FailedFiles: []model.StagingFailure{},
				Success:     true,
				Duration:    time.Since(startTime),
			},
			nil
	}

	var stagedFiles []string
	var failedFiles []model.StagingFailure
	for _, file := range filesToStage {
		if _, _, err := r.execGit(ctx, "add", "--", file); err != nil {
			failedFiles = append(failedFiles, model.StagingFailure{
				FilePath:  file,
				Error:     err,
				ErrorType: "other",
			})
		} else {
			stagedFiles = append(stagedFiles, file)
		}
	}

	if len(failedFiles) > 0 {
		if len(stagedFiles) > 0 {
			rollbackArgs := append([]string{"reset", "HEAD", "--"}, stagedFiles...)
			_, _, _ = r.execGit(ctx, rollbackArgs...)
		}
		return &model.AutoStagingResult{
				StagedFiles: []string{},
				FailedFiles: failedFiles,
				Success:     false,
				Duration:    time.Since(startTime),
			},
			fmt.Errorf("%w: failed to stage %d file(s)", utils.ErrStagingFailed, len(failedFiles))
	}

	return &model.AutoStagingResult{
			StagedFiles: stagedFiles,
			FailedFiles: []model.StagingFailure{},
			Success:     true,
			Duration:    time.Since(startTime),
		},
		nil
}

// UnstageFiles unstages the specified files, restoring them to their pre-staged state
func (r *gitRepositoryImpl) UnstageFiles(ctx context.Context, files []string) error {
	if len(files) == 0 {
		return nil
	}

	// Use git reset HEAD to unstage files
	resetArgs := append([]string{"reset", "HEAD", "--"}, files...)
	_, _, err := r.execGit(ctx, resetArgs...)
	if err != nil {
		return fmt.Errorf("%w: git reset failed: %v", utils.ErrRestorationFailed, err)
	}

	return nil
}

// prepareCommitSigner creates a CommitSigner from GitConfig if SSH signing is configured.
//
// Signing is enabled when all of the following are true:
//   - gpg.format = "ssh"
//   - user.signingkey is set
//   - commit.gpgsign is not explicitly false
//   - noSign flag is false
//
// Signing is delegated to git CLI, so no private key loading is needed here.
func prepareCommitSigner(gitConfig *gitconfig.GitConfig, noSign bool) *gitconfig.CommitSigner {
	signer := &gitconfig.CommitSigner{
		PrivateKeyPath: "",
		PublicKeyPath:  gitConfig.SigningKey,
		Format:         gitConfig.GPGFormat,
		Enabled:        false,
	}

	// Check if signing should be disabled by flag (highest precedence)
	if noSign || !gitConfig.CommitGPGSign || gitConfig.GPGFormat != "ssh" {
		utils.Logger.Debug().Bool("noSign", noSign).Bool("commitGPGSign", gitConfig.CommitGPGSign).Str("gpgFormat", gitConfig.GPGFormat).Msg("signing disabled")
		return signer
	}

	// Check if signing key is configured
	if gitConfig.SigningKey == "" {
		utils.Logger.Debug().Msg("No signing key configured, signing disabled")
		return signer
	}

	// Derive private key path from public key path (remove .pub extension)
	privateKeyPath := strings.TrimSuffix(gitConfig.SigningKey, ".pub")

	signer.PrivateKeyPath = privateKeyPath
	signer.Enabled = true

	utils.Logger.Debug().
		Str("publicKey", signer.PublicKeyPath).
		Str("privateKey", signer.PrivateKeyPath).
		Str("format", signer.Format).
		Bool("enabled", signer.Enabled).
		Msg("SSH commit signing configured (delegated to git CLI)")

	return signer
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

func resolveRepoRoot(gitBin, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve repository path: %w", err)
	}

	cmd := exec.Command(gitBin, "-C", abs, "rev-parse", "--show-toplevel")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(strings.ToLower(stderr.String()), "not a git repository") {
			return "", utils.ErrNotGitRepository
		}
		return "", fmt.Errorf("failed to resolve git repository root: %w", err)
	}

	root := strings.TrimSpace(stdout.String())
	if root == "" {
		return "", utils.ErrNotGitRepository
	}
	return root, nil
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
