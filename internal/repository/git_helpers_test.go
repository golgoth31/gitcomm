package repository

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStatusZ_RenameAndUntracked(t *testing.T) {
	t.Parallel()

	output := "R  new.txt\x00old.txt\x00?? spaced file.txt\x00 M dirty.go\x00"
	staged, unstaged := parseStatus(output)

	if len(staged) != 1 || staged[0].Path != "new.txt" || staged[0].Status != "renamed" {
		t.Fatalf("staged = %+v, want renamed new.txt", staged)
	}
	if len(unstaged) != 2 {
		t.Fatalf("unstaged = %+v, want 2 files", unstaged)
	}
	if unstaged[0].Path != "spaced file.txt" || unstaged[0].Status != "added" {
		t.Errorf("untracked file = %+v", unstaged[0])
	}
	if unstaged[1].Path != "dirty.go" || unstaged[1].Status != "modified" {
		t.Errorf("modified file = %+v", unstaged[1])
	}
}

func TestSafeRepoPath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	got, err := safeRepoPath(root, "internal/main.go")
	if err != nil {
		t.Fatalf("safeRepoPath() error = %v", err)
	}
	want := filepath.Join(root, "internal/main.go")
	if got != want {
		t.Errorf("safeRepoPath() = %s, want %s", got, want)
	}

	if _, err := safeRepoPath(root, "../secret"); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
	if _, err := safeRepoPath(root, filepath.Join(string(os.PathSeparator), "etc", "passwd")); err == nil {
		t.Fatal("expected absolute path to be rejected")
	}
}

func TestSanitizeGitIdentity(t *testing.T) {
	t.Parallel()

	got := sanitizeGitIdentity("Ada\nLovelace <ada@example.com>")
	if got != "Ada Lovelace ada@example.com" {
		t.Errorf("sanitizeGitIdentity() = %q", got)
	}
}

func TestIsRTKGitProxy_RejectsNonProxy(t *testing.T) {
	t.Parallel()

	if isRTKGitProxy("/usr/bin/false") {
		t.Fatal("expected non-rtk binary to be rejected")
	}
}
