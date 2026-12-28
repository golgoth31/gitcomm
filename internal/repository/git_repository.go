package repository

import (
	"context"

	"github.com/golgoth31/gitcomm/internal/model"
)

// GitRepository defines the interface for git operations
type GitRepository interface {
	// GetRepositoryState retrieves the current repository state (staged and unstaged changes)
	GetRepositoryState(ctx context.Context) (*model.RepositoryState, error)

	// CreateCommit creates a git commit with the given message
	CreateCommit(ctx context.Context, message *model.CommitMessage) error

	// CaptureStagingState captures the current staging state of the repository for restoration purposes
	CaptureStagingState(ctx context.Context) (*model.StagingState, error)

	// StagingFingerprint identifies the currently staged content
	StagingFingerprint(ctx context.Context) (string, error)

	// RestoreStagingState puts the index back to before, unless the staged content no longer
	// matches the staged fingerprint ("" skips that check)
	RestoreStagingState(ctx context.Context, before *model.StagingState, staged string) error

	// StageModifiedFiles stages all modified (but not untracked) files in the repository.
	// Like StageAllFilesIncludingUntracked, it stages every file or returns an error.
	StageModifiedFiles(ctx context.Context) (*model.AutoStagingResult, error)

	// StageAllFilesIncludingUntracked stages all modified and untracked files in the repository (equivalent to git add -A)
	StageAllFilesIncludingUntracked(ctx context.Context) (*model.AutoStagingResult, error)

	// SigningHint returns advice when a configured SSH signing key is not used, or ""
	SigningHint() string

	// UsesRTK returns true if git commands are being proxied through rtk
	UsesRTK() bool
}
