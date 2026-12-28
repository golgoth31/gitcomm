package integration

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/golgoth31/gitcomm/internal/repository"
)

// TestSignalInterruptDuringStaging tests that staging state is restored when CLI is interrupted during staging
func TestSignalInterruptDuringStaging(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// Create a temporary git repository
	tmpDir, err := os.MkdirTemp("", "gitcomm-signal-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Initialize git repository
	cmd := exec.Command("git", "init", tmpDir)
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to initialize git repository: %v", err)
	}

	// Configure git user
	cmd = exec.Command("git", "-C", tmpDir, "config", "user.name", "Test User")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to configure git user.name: %v", err)
	}

	cmd = exec.Command("git", "-C", tmpDir, "config", "user.email", "test@example.com")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to configure git user.email: %v", err)
	}

	// Create and modify a file
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("initial content"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	cmd = exec.Command("git", "-C", tmpDir, "add", testFile)
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to stage initial file: %v", err)
	}

	cmd = exec.Command("git", "-C", tmpDir, "commit", "-m", "initial commit")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to create initial commit: %v", err)
	}

	// Modify the file (now it's modified but not staged)
	if err := os.WriteFile(testFile, []byte("modified content"), 0644); err != nil {
		t.Fatalf("Failed to modify test file: %v", err)
	}

	// Test staging state capture and restoration
	repo, err := repository.NewGitRepository(tmpDir, false, false)
	if err != nil {
		t.Fatalf("Failed to create repository: %v", err)
	}

	ctx := context.Background()

	// Capture pre-staging state (should be empty - no files staged)
	preState, err := repo.CaptureStagingState(ctx)
	if err != nil {
		t.Fatalf("Failed to capture pre-staging state: %v", err)
	}

	stagedFiles := func() string {
		out, err := exec.Command("git", "-C", tmpDir, "diff", "--cached", "--name-only").Output()
		if err != nil {
			t.Fatalf("Failed to list staged files: %v", err)
		}
		return string(out)
	}

	// Stage modified files
	result, err := repo.StageModifiedFiles(ctx)
	if err != nil {
		t.Fatalf("Failed to stage files: %v", err)
	}

	if !result.Success {
		t.Fatalf("Staging failed: %v", result.FailedFiles)
	}

	// Verify file is staged
	if got := stagedFiles(); got != "test.txt\n" {
		t.Errorf("Staged files = %q, want test.txt", got)
	}
	fingerprint, err := repo.StagingFingerprint(ctx)
	if err != nil {
		t.Fatalf("Failed to fingerprint staged content: %v", err)
	}

	// Simulate interruption by restoring state
	if err := repo.RestoreStagingState(ctx, preState, fingerprint); err != nil {
		t.Fatalf("Failed to restore staging state: %v", err)
	}
	if got := stagedFiles(); got != "" {
		t.Errorf("Staged files after restoration = %q, want none", got)
	}

	t.Log("Signal interrupt test passed - staging state restored successfully")
}

// TestSignalHandling tests signal handling setup (structure test)
func TestSignalHandling(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// Test that signal channel can be created and signals can be received
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Send a test signal in a goroutine
	go func() {
		time.Sleep(10 * time.Millisecond)
		sigChan <- os.Interrupt
	}()

	// Wait for signal with timeout
	select {
	case sig := <-sigChan:
		if sig != os.Interrupt {
			t.Errorf("Expected SIGINT, got %v", sig)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for signal")
	}

	// Cleanup
	signal.Stop(sigChan)
	close(sigChan)
}
