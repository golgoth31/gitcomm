package cmd

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/golgoth31/gitcomm/internal/utils"
)

func TestExitCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"no changes", fmt.Errorf("x: %w", utils.ErrNoChanges), 0},
		{"aborted prompt", fmt.Errorf("x: %w", utils.ErrUserCancelled), 130},
		{"signal", fmt.Errorf("x: %w", context.Canceled), 130},
		{"provider timeout", fmt.Errorf("x: %w", context.DeadlineExceeded), 1},
		{"failure", errors.New("x"), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := exitCode(tt.err); got != tt.want {
				t.Errorf("exitCode(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}
