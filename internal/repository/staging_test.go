package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
)

type testRepo struct {
	t   *testing.T
	dir string
}

// newTestRepo creates a repository with a.txt and b.txt committed.
func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	r := &testRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q")
	r.git("config", "user.name", "Test User")
	r.git("config", "user.email", "test@example.com")
	r.git("config", "commit.gpgsign", "false")
	r.write("a.txt", "one\ntwo\nthree\n")
	r.write("b.txt", "b\n")
	r.git("add", "-A")
	r.git("commit", "-qm", "init")
	return r
}

func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", r.dir}, args...)...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *testRepo) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testRepo) rename(from, to string) {
	r.t.Helper()
	if err := os.Rename(filepath.Join(r.dir, from), filepath.Join(r.dir, to)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testRepo) open(noSign bool) *gitRepositoryImpl {
	r.t.Helper()
	repo, err := NewGitRepository(r.dir, noSign, true)
	if err != nil {
		r.t.Fatal(err)
	}
	return repo.(*gitRepositoryImpl)
}

func TestStageModifiedFiles_StagesTrackedChanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*testRepo)
		want  []string
	}{
		{"modified", func(r *testRepo) { r.write("a.txt", "x") }, []string{"a.txt"}},
		{"deleted", func(r *testRepo) { _ = os.Remove(filepath.Join(r.dir, "a.txt")) }, []string{"a.txt"}},
		{"untracked is skipped", func(r *testRepo) { r.write("new.txt", "x") }, []string{}},
		{"intent to add", func(r *testRepo) { r.write("new.txt", "x"); r.git("add", "-N", "new.txt") }, []string{"new.txt"}},
		{"type change", func(r *testRepo) {
			_ = os.Remove(filepath.Join(r.dir, "a.txt"))
			_ = os.Symlink("b.txt", filepath.Join(r.dir, "a.txt"))
		}, []string{"a.txt"}},
		{"unusual names", func(r *testRepo) {
			for _, n := range []string{"sp ace.txt", "é.txt", "x -> y.txt"} {
				r.write(n, "1")
			}
			r.git("add", "-A")
			r.git("commit", "-qm", "names")
			for _, n := range []string{"sp ace.txt", "é.txt", "x -> y.txt"} {
				r.write(n, "2")
			}
		}, []string{"sp ace.txt", "x -> y.txt", "é.txt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			tt.setup(r)
			result, err := r.open(true).StageModifiedFiles(context.Background())
			if err != nil {
				t.Fatalf("StageModifiedFiles() error = %v", err)
			}
			got := slices.Clone(result.StagedFiles)
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("StagedFiles = %q, want %q", got, tt.want)
			}
			if rest := r.git("diff", "--name-only"); rest != "" {
				t.Errorf("tracked changes left unstaged: %q", rest)
			}
		})
	}
}

func TestStageModifiedFiles_FailurePreservesIndexAndNamesFile(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can read files without permission")
	}
	r := newTestRepo(t)
	r.write("a.txt", "staged version\n")
	r.git("add", "a.txt")
	r.write("a.txt", "worktree version\n")
	r.write("b.txt", "unreadable\n")
	if err := os.Chmod(filepath.Join(r.dir, "b.txt"), 0); err != nil {
		t.Fatal(err)
	}

	result, err := r.open(true).StageModifiedFiles(context.Background())
	if !errors.Is(err, utils.ErrStagingFailed) {
		t.Fatalf("error = %v, want ErrStagingFailed", err)
	}
	if !strings.Contains(err.Error(), "b.txt") || !strings.Contains(strings.ToLower(err.Error()), "permission denied") {
		t.Errorf("error %q does not name the file and reason", err)
	}
	if got := result.GetFailedFilePaths(); !slices.Equal(got, []string{"b.txt"}) {
		t.Errorf("failed files = %q", got)
	}
	if got := r.git("show", ":a.txt"); got != "staged version\n" {
		t.Errorf("staged content = %q, want the user's staged version", got)
	}
}

func TestGetRepositoryState_ReturnsDiffForEveryFile(t *testing.T) {
	t.Parallel()
	names := []string{"plain.txt", "sp ace.txt", "é.txt", "x -> y.txt", "a b/c.txt", `quo"te.txt`, "tab\t.txt"}
	r := newTestRepo(t)
	for _, n := range names {
		r.write(n, "1\n")
	}
	r.git("add", "-A")
	r.git("commit", "-qm", "names")
	for _, n := range names {
		r.write(n, "diff --git a/z b/z changed; Binary files\n")
	}
	r.git("mv", "a.txt", "mové.txt")
	r.write("mové.txt", "one\ntwo\nthree\nfour\n")
	r.git("config", "diff.noprefix", "true")
	r.git("add", "-A")

	state, err := r.open(true).GetRepositoryState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.StagedFiles) != len(names)+1 {
		t.Fatalf("staged files = %d, want %d", len(state.StagedFiles), len(names)+1)
	}
	for _, f := range state.StagedFiles {
		want := "+diff --git a/z"
		if f.Path == "mové.txt" {
			want = "+four"
		}
		if !strings.Contains(f.Diff, want) {
			t.Errorf("%q: diff = %q, want it to contain %q", f.Path, f.Diff, want)
		}
	}
}

func TestTruncateDiff_CutsAtLineBoundary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		in    string
		limit int
		want  string
	}{
		{"short", "abc", 5, "abc"},
		{"line boundary", "+ab\n+token=secret\n", 10, "+ab\n[diff truncated]"},
		{"single long line", "ééé", 3, "é\n[diff truncated]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := truncateDiff(tt.in, tt.limit); got != tt.want {
				t.Errorf("truncateDiff() = %q, want %q", got, tt.want)
			}
		})
	}
}

func signingRepo(t *testing.T, key string) *testRepo {
	t.Helper()
	r := newTestRepo(t)
	r.git("config", "gpg.format", "ssh")
	r.git("config", "user.signingkey", key)
	r.git("config", "commit.gpgsign", "true")
	r.write("a.txt", "changed\n")
	r.git("add", "a.txt")
	return r
}

func TestCreateCommit_SigningFailureDoesNotCommit(t *testing.T) {
	t.Parallel()
	for _, gpgsign := range []string{"true", "yes"} {
		t.Run(gpgsign, func(t *testing.T) {
			t.Parallel()
			r := signingRepo(t, "/nonexistent/key.pub")
			r.git("config", "commit.gpgsign", gpgsign)
			head := r.git("rev-parse", "HEAD")

			err := r.open(false).CreateCommit(context.Background(), &model.CommitMessage{Type: "feat", Subject: "x"})
			if !errors.Is(err, ErrGitSigningFailed) {
				t.Errorf("error = %v, want ErrGitSigningFailed", err)
			}
			if got := r.git("rev-parse", "HEAD"); got != head {
				t.Error("an unsigned commit was created after signing failed")
			}
			if got := r.git("diff", "--cached", "--name-only"); got != "a.txt\n" {
				t.Errorf("staged files = %q, want a.txt", got)
			}
		})
	}
}

func TestCreateCommit_Signing(t *testing.T) {
	t.Parallel()
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen not available")
	}
	for _, noSign := range []bool{false, true} {
		t.Run(map[bool]string{false: "signed", true: "no-sign"}[noSign], func(t *testing.T) {
			t.Parallel()
			key := filepath.Join(t.TempDir(), "key")
			if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
				t.Fatalf("ssh-keygen: %v\n%s", err, out)
			}
			r := signingRepo(t, key+".pub")
			msg := &model.CommitMessage{Type: "feat", Subject: "é", Body: "# kept\n-x", Signoff: true}
			if err := r.open(noSign).CreateCommit(context.Background(), msg); err != nil {
				t.Fatalf("CreateCommit() error = %v", err)
			}
			if signed := strings.Contains(r.git("cat-file", "commit", "HEAD"), "gpgsig "); signed == noSign {
				t.Errorf("signed = %v with noSign = %v", signed, noSign)
			}
			want := "feat: é\n\n# kept\n-x\n\nSigned-off-by: Test User <test@example.com>"
			if got := strings.TrimSpace(r.git("log", "-1", "--format=%B")); got != want {
				t.Errorf("message = %q, want %q", got, want)
			}
		})
	}
}

func TestNewGitRepository_ReportsGitStderr(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	_, err := NewGitRepository(filepath.Join(r.dir, ".git"), true, true)
	if err == nil || !strings.Contains(err.Error(), "work tree") {
		t.Fatalf("error = %v, want git's own message", err)
	}
}

func TestGitCommands_ReportCancellation(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.open(true).CaptureStagingState(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
