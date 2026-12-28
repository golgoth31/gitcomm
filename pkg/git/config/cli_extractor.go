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

// NewCLIConfigExtractor creates an extractor backed by the git executable.
func NewCLIConfigExtractor(gitBin string) *CLIConfigExtractor {
	return &CLIConfigExtractor{gitBin: gitBin}
}

// Extract returns git configuration for repoPath using `git config --get`.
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
	config.CommitGPGSign = strings.EqualFold(e.get(repoPath, "commit.gpgsign"), "true")
	return config
}

func (e *CLIConfigExtractor) get(repoPath, key string) string {
	cmd := exec.Command(e.gitBin, "-C", repoPath, "config", "--get", key)
	out, err := cmd.Output()
	if err != nil {
		utils.Logger.Debug().Err(err).Str("key", key).Msg("git config --get returned no value")
		return ""
	}
	return strings.TrimSpace(string(out))
}
