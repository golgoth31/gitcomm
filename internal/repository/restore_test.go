package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gitconfig "github.com/golgoth31/gitcomm/pkg/git/config"
)

func TestRestoreStagingState_RoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*testRepo)
	}{
		{"modified file", func(r *testRepo) { r.write("a.txt", "x\n") }},
		{"partially staged file", func(r *testRepo) {
			r.write("a.txt", "ONE\ntwo\nthree\n")
			r.git("add", "a.txt")
			r.write("a.txt", "ONE\ntwo\nTHREE\n")
		}},
		{"renamed file", func(r *testRepo) { r.rename("a.txt", "moved.txt") }},
		{"deleted file", func(r *testRepo) { _ = os.Remove(filepath.Join(r.dir, "a.txt")) }},
		{"untracked file in directory", func(r *testRepo) { r.write("dir/new.txt", "x") }},
		{"intent to add", func(r *testRepo) { r.write("new.txt", "x"); r.git("add", "-N", "new.txt") }},
		{"first commit", func(r *testRepo) {
			r.git("update-ref", "-d", "HEAD")
			r.git("rm", "-rqf", "--cached", ".")
		}},
		{"no index file", func(r *testRepo) {
			r.git("update-ref", "-d", "HEAD")
			_ = os.Remove(filepath.Join(r.dir, ".git", "index"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			r := newTestRepo(t)
			tt.setup(r)
			snapshot := func() string { return r.git("status", "--porcelain") + r.git("diff", "--cached") }
			want := snapshot()

			repo := r.open(true)
			before, err := repo.CaptureStagingState(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := repo.StageAllFilesIncludingUntracked(ctx); err != nil {
				t.Fatal(err)
			}
			if snapshot() == want {
				t.Fatal("staging changed nothing; the test proves nothing")
			}
			staged, err := repo.StagingFingerprint(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := repo.RestoreStagingState(ctx, before, staged); err != nil {
				t.Fatalf("RestoreStagingState() error = %v", err)
			}
			if got := snapshot(); got != want {
				t.Errorf("after restore:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestRestoreStagingState_KeepsChangesMadeElsewhere(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*testRepo)
	}{
		{"staged in another terminal", func(r *testRepo) { r.write("other.txt", "x"); r.git("add", "other.txt") }},
		{"committed in another terminal", func(r *testRepo) { r.git("commit", "-qm", "elsewhere") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			r := newTestRepo(t)
			r.write("a.txt", "x\n")
			repo := r.open(true)
			before, _ := repo.CaptureStagingState(ctx)
			if _, err := repo.StageModifiedFiles(ctx); err != nil {
				t.Fatal(err)
			}
			staged, _ := repo.StagingFingerprint(ctx)
			tt.change(r)
			want := r.git("status", "--porcelain")

			if err := repo.RestoreStagingState(ctx, before, staged); err == nil {
				t.Error("expected an error explaining that nothing was restored")
			}
			if got := r.git("status", "--porcelain"); got != want {
				t.Errorf("status = %q, want untouched %q", got, want)
			}
		})
	}
}

func TestRestoreStagingState_ReportsLockedIndex(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newTestRepo(t)
	r.write("a.txt", "x\n")
	repo := r.open(true)
	before, _ := repo.CaptureStagingState(ctx)
	if _, err := repo.StageModifiedFiles(ctx); err != nil {
		t.Fatal(err)
	}
	r.write(".git/index.lock", "")
	if err := repo.RestoreStagingState(ctx, before, ""); err == nil || !strings.Contains(err.Error(), "index.lock") {
		t.Fatalf("error = %v, want index.lock error", err)
	}
}

func TestSigningHint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		gpgsign string
		format  string
		noSign  bool
		want    bool
	}{
		{"unset", "", "ssh", false, true},
		{"enabled", "true", "ssh", false, false},
		{"disabled on purpose", "false", "ssh", false, false},
		{"no-sign flag", "", "ssh", true, false},
		{"other format", "", "openpgp", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &gitRepositoryImpl{noSign: tt.noSign, config: &gitconfig.GitConfig{
				SigningKey: "k.pub", GPGFormat: tt.format,
				CommitGPGSign: tt.gpgsign == "true", CommitGPGSignSet: tt.gpgsign != "",
			}}
			if got := repo.SigningHint(); (got != "") != tt.want {
				t.Errorf("SigningHint() = %q, want hint: %v", got, tt.want)
			}
		})
	}
}
