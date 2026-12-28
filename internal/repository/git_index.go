package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
)

func (r *gitRepositoryImpl) readIndex() (*model.IndexSnapshot, error) {
	content, err := os.ReadFile(r.indexPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to read git index: %w", err)
	}
	return &model.IndexSnapshot{Content: content, Exists: err == nil}, nil
}

// writeIndex puts a copy back, following git's own protocol: take index.lock, then rename it.
func (r *gitRepositoryImpl) writeIndex(index *model.IndexSnapshot) error {
	lockPath := r.indexPath + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("%w: failed to lock git index: %w", utils.ErrRestorationFailed, err)
	}
	_, writeErr := lock.Write(index.Content)
	err = errors.Join(writeErr, lock.Close())
	if err == nil && index.Exists {
		err = os.Rename(lockPath, r.indexPath)
	} else if err == nil {
		if err = os.Remove(r.indexPath); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		err = errors.Join(err, os.Remove(lockPath))
	} else {
		_ = os.Remove(lockPath)
	}
	if err != nil {
		return fmt.Errorf("%w: failed to write git index: %w", utils.ErrRestorationFailed, err)
	}
	return nil
}

// CaptureStagingState captures the current staging state of the repository for restoration purposes
func (r *gitRepositoryImpl) CaptureStagingState(ctx context.Context) (*model.StagingState, error) {
	index, err := r.readIndex()
	if err != nil {
		return nil, err
	}
	head, err := r.currentHead(ctx)
	if err != nil {
		return nil, err
	}
	fingerprint, err := r.StagingFingerprint(ctx)
	if err != nil {
		return nil, err
	}
	return &model.StagingState{Index: index, Head: head, Fingerprint: fingerprint}, nil
}

// currentHead returns the current commit, or "" before the first commit.
func (r *gitRepositoryImpl) currentHead(ctx context.Context) (string, error) {
	head, err := r.runGit(ctx, gitCommand{direct: true, args: []string{"rev-parse", "--verify", "--quiet", "HEAD"}})
	if err != nil && ctx.Err() != nil {
		return "", err
	}
	return strings.TrimSpace(head), nil
}

// StagingFingerprint returns a hash of the staged content.
func (r *gitRepositoryImpl) StagingFingerprint(ctx context.Context) (string, error) {
	entries, err := r.runGit(ctx, gitCommand{direct: true, args: []string{"ls-files", "--stage", "-z"}})
	if err != nil {
		return "", fmt.Errorf("failed to list git index: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(entries))), nil
}

// RestoreStagingState puts the index back to before. It refuses to discard changes made
// outside gitcomm: staged is the fingerprint gitcomm itself left behind, or "" if unknown
// because staging was interrupted.
func (r *gitRepositoryImpl) RestoreStagingState(ctx context.Context, before *model.StagingState, staged string) error {
	head, err := r.currentHead(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", utils.ErrRestorationFailed, err)
	}
	if head != before.Head {
		return fmt.Errorf("%w: a commit was created in the meantime", utils.ErrRestorationFailed)
	}
	fingerprint, err := r.StagingFingerprint(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", utils.ErrRestorationFailed, err)
	}
	if fingerprint == before.Fingerprint {
		return nil
	}
	if staged != "" && fingerprint != staged {
		return fmt.Errorf("%w: files were staged outside gitcomm in the meantime", utils.ErrRestorationFailed)
	}
	return r.writeIndex(before.Index)
}
