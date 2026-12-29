package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/golgoth31/gitcomm/internal/model"
	gitconfig "github.com/golgoth31/gitcomm/pkg/git/config"
)

func TestCreateCommit_AllowEmpty(t *testing.T) {
	t.Parallel()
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
				path: t.TempDir(), gitBin: "/bin/false", noSign: tt.noSign,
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
		{"stderr first", "commit", "hook rejected", "hook rejected"},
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
