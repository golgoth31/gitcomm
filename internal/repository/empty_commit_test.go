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
	gitconfig "github.com/golgoth31/gitcomm/pkg/git/config"
)

func TestCreateCommit_AllowEmpty(t *testing.T) {
	t.Parallel()
	falseBin, err := exec.LookPath("false")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name                   string
		confirmed, noSign, ssh bool
	}{
		{"ordinary", false, false, false},
		{"confirmed", true, false, false},
		{"no sign", true, true, false},
		{"ssh", true, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// A failing stand-in lets us inspect the exact arguments without creating a commit.
			r := &gitRepositoryImpl{
				path: t.TempDir(), gitBin: falseBin, noSign: tt.noSign,
				config: &gitconfig.GitConfig{CommitGPGSign: tt.ssh, GPGFormat: "ssh", SigningKey: "test"},
			}
			ctx := t.Context()
			if tt.confirmed {
				ctx = context.WithValue(ctx, AllowEmptyKey, true)
			}
			err := r.CreateCommit(ctx, &model.CommitMessage{Type: "chore", Subject: "test"})
			var failure *ErrGitCommandFailed
			if !errors.As(err, &failure) {
				t.Fatalf("expected a git command failure, got %v", err)
			}
			if failure.ExitCode != 1 {
				t.Fatalf("exit code = %d, want 1", failure.ExitCode)
			}
			if slices.Contains(failure.Args, "--allow-empty") != tt.confirmed ||
				slices.Contains(failure.Args, "-S") != tt.ssh ||
				slices.Contains(failure.Args, "--no-gpg-sign") != tt.noSign {
				t.Fatalf("unexpected git arguments: %v", failure.Args)
			}
		})
	}
}

func TestRunGit_FailureOutput(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, command, stderr, want string }{
		{"stdout only", "commit", " ", "nothing to commit"},
		{"hook output and Git status", "commit", "hook message", "hook message\nnothing to commit"},
		{"ignore diff output", "diff", "", "No additional details"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bin := filepath.Join(dir, "git")
			const script = `#!/bin/sh
echo 'nothing to commit'
echo "$DIAGNOSTIC" >&2
exit 1
`
			if err := os.WriteFile(bin, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			// The proxy runs `sh git <command>` in the temporary directory.
			r := &gitRepositoryImpl{path: dir, useRTK: true, rtkBin: "/bin/sh"}
			_, err := r.runGit(t.Context(), gitCommand{args: []string{tt.command}, env: []string{"DIAGNOSTIC=" + tt.stderr}})
			if !strings.Contains(FormatErrorForDisplay(err), tt.want) {
				t.Fatalf("want %q in %v", tt.want, err)
			}
		})
	}
}

func TestCreateCommit_EmptyIndex(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	r := repo.open(true)
	msg := &model.CommitMessage{Type: "chore", Subject: "empty"}
	before := repo.git("rev-parse", "HEAD")
	err := r.CreateCommit(t.Context(), msg)
	var failure *ErrGitCommandFailed
	if !errors.As(err, &failure) || !strings.Contains(failure.Stderr, "nothing to commit") {
		t.Fatalf("expected Git's empty-index diagnostic, got %v", err)
	}
	if repo.git("rev-parse", "HEAD") != before {
		t.Fatal("rejected empty commit moved HEAD")
	}
	if err := r.CreateCommit(context.WithValue(t.Context(), AllowEmptyKey, true), msg); err != nil {
		t.Fatal(err)
	}
	if repo.git("rev-parse", "HEAD^") != before || repo.git("diff", "HEAD^", "HEAD") != "" {
		t.Fatal("expected a child of the original HEAD with an empty diff")
	}
}

func TestCreateCommit_UntrackedNameIsNotAnErrorCategory(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"pathspec.md", "not a git repository.md"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			repo.write(name, "untracked")
			err := repo.open(true).CreateCommit(t.Context(), &model.CommitMessage{Type: "chore", Subject: "empty"})
			var failure *ErrGitCommandFailed
			if !errors.As(err, &failure) || !strings.Contains(failure.Stderr, "nothing added to commit") {
				t.Fatalf("expected Git's untracked-files diagnostic, got %v", err)
			}
		})
	}
}
