package config

import (
	"os/exec"
	"strings"

	"github.com/golgoth31/gitcomm/internal/utils"
)

// CLIConfigExtractor reads git configuration through the git CLI so includes,
// worktrees, and global XDG config are honored.
type CLIConfigExtractor struct {
	gitBin string
}

var _ ConfigExtractor = (*CLIConfigExtractor)(nil)

// NewCLIConfigExtractor creates an extractor backed by the git executable.
func NewCLIConfigExtractor(gitBin string) *CLIConfigExtractor {
	return &CLIConfigExtractor{gitBin: gitBin}
}

// Extract returns git configuration for repoPath using `git config --get`.
// A missing name or email falls back to gitcomm <gitcomm@local>.
func (e *CLIConfigExtractor) Extract(repoPath string) *GitConfig {
	config := &GitConfig{
		UserName:      "gitcomm",
		UserEmail:     "gitcomm@local",
		SigningKey:    "",
		GPGFormat:     "",
		CommitGPGSign: false,
	}

	if name := e.get(repoPath, "user.name"); name != "" {
		config.UserName = name
	}
	if email := e.get(repoPath, "user.email"); email != "" {
		config.UserEmail = email
	}
	config.SigningKey = e.get(repoPath, "user.signingkey")
	config.GPGFormat = e.get(repoPath, "gpg.format")
	gpgSign := e.get(repoPath, "commit.gpgsign", "--type=bool")
	config.CommitGPGSign = gpgSign == "true"
	config.CommitGPGSignSet = gpgSign != ""
	return config
}

func (e *CLIConfigExtractor) get(repoPath, key string, options ...string) string {
	args := append([]string{"-C", repoPath, "config"}, options...)
	cmd := exec.Command(e.gitBin, append(args, "--get", key)...)
	out, err := cmd.Output()
	if err != nil {
		utils.Logger.Debug().Err(err).Str("key", key).Msg("git config --get returned no value")
		return ""
	}
	return strings.TrimSpace(string(out))
}
