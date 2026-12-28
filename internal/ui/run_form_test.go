package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/golgoth31/gitcomm/internal/utils"
)

func TestRunForm(t *testing.T) {
	const ctrlC, enter = "\x03", "\r"
	tests := []struct {
		name    string
		input   string
		cancel  bool
		wantErr error
	}{
		{"submitted", enter, false, nil},
		{"ctrl+c", ctrlC, false, utils.ErrUserCancelled},
		{"signal", "", true, utils.ErrUserCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if tt.cancel {
				time.AfterFunc(50*time.Millisecond, cancel)
			}
			reader, writer := io.Pipe() // stays open, like a terminal
			defer func() { _ = writer.Close() }()
			go func() { _, _ = io.Copy(writer, strings.NewReader(tt.input)) }()

			t.Setenv("TERM", "xterm")
			value := "x"
			form := huh.NewForm(huh.NewGroup(huh.NewInput().Value(&value))).WithInput(reader).WithOutput(io.Discard)
			if err := runForm(ctx, form); !errors.Is(err, tt.wantErr) {
				t.Fatalf("runForm() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
