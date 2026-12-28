package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// newRepo creates a repository isolated from the machine's own git configuration.
func newRepo(t *testing.T, local, global string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	writeFile(t, filepath.Join(home, ".gitconfig"), global)

	repo := filepath.Join(home, "repo")
	run(t, "init", "-q", repo)
	path := filepath.Join(repo, ".git", "config")
	existing, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(existing)+local)
	return repo
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCLIConfigExtractor_Extract(t *testing.T) {
	defaults := GitConfig{UserName: "gitcomm", UserEmail: "gitcomm@local"}
	signing := func(set, enabled bool) GitConfig {
		c := defaults
		c.CommitGPGSignSet, c.CommitGPGSign = set, enabled
		return c
	}
	tests := []struct {
		name   string
		local  string
		global string
		want   GitConfig
	}{
		{"nothing configured", "", "", defaults},
		{"local only", "[user]\nname = L\nemail = l@x\n", "", GitConfig{UserName: "L", UserEmail: "l@x"}},
		{"global only", "", "[user]\nname = G\nemail = g@x\n", GitConfig{UserName: "G", UserEmail: "g@x"}},
		{"local wins per key", "[user]\nname = L\n", "[user]\nname = G\nemail = g@x\n", GitConfig{UserName: "L", UserEmail: "g@x"}},
		{"ssh signing", "[user]\nsigningkey = k.pub\n[gpg]\nformat = ssh\n[commit]\ngpgsign = true\n", "",
			GitConfig{UserName: "gitcomm", UserEmail: "gitcomm@local", SigningKey: "k.pub", GPGFormat: "ssh", CommitGPGSign: true, CommitGPGSignSet: true}},
		{"gpgsign yes", "[commit]\ngpgsign = yes\n", "", signing(true, true)},
		{"gpgsign 1", "[commit]\ngpgsign = 1\n", "", signing(true, true)},
		{"gpgsign without value", "[commit]\ngpgsign\n", "", signing(true, true)},
		{"gpgsign false", "[commit]\ngpgsign = false\n", "", signing(true, false)},
		{"local false wins over global true", "[commit]\ngpgsign = false\n", "[commit]\ngpgsign = true\n", signing(true, false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t, tt.local, tt.global)
			if got := *NewCLIConfigExtractor("git").Extract(repo); got != tt.want {
				t.Errorf("Extract() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCLIConfigExtractor_ExtractFollowsIncludesAndWorktrees(t *testing.T) {
	repo := newRepo(t, "[include]\npath = extra\n", "")
	writeFile(t, filepath.Join(repo, ".git", "extra"), "[user]\nname = Included\nemail = i@x\n")
	run(t, "-C", repo, "commit", "-q", "--allow-empty", "-m", "init")
	worktree := filepath.Join(t.TempDir(), "wt")
	run(t, "-C", repo, "worktree", "add", "-q", worktree)

	for _, path := range []string{repo, worktree} {
		if got := NewCLIConfigExtractor("git").Extract(path); got.UserName != "Included" {
			t.Errorf("Extract(%s).UserName = %q, want Included", path, got.UserName)
		}
	}
}
