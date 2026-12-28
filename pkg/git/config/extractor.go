package config

// GitConfig holds the git configuration values gitcomm uses
type GitConfig struct {
	UserName         string
	UserEmail        string
	SigningKey       string
	GPGFormat        string
	CommitGPGSign    bool
	CommitGPGSignSet bool // Whether commit.gpgsign is configured at all
}

// ConfigExtractor defines the interface for extracting git configuration
type ConfigExtractor interface {
	// Extract returns the git configuration that applies to repoPath.
	// Errors are logged but not returned (silent ignore per FR-009)
	Extract(repoPath string) *GitConfig
}
