package prompt

import (
	"strings"
	"testing"

	"github.com/golgoth31/gitcomm/internal/model"
)

func TestContainsSecrets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "plain diff", text: "+func Hello() {}", want: false},
		{name: "github token", text: "token ghp_abcdefghijklmnopqrstuv", want: true},
		{name: "aws key", text: "AKIAIOSFODNN7EXAMPLE", want: true},
		{name: "assignment", text: "api_key = super-secret-value", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ContainsSecrets(tt.text); got != tt.want {
				t.Errorf("ContainsSecrets() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRedactSecrets(t *testing.T) {
	t.Parallel()

	got := RedactSecrets("Authorization: Bearer ghp_abcdefghijklmnopqrstuv")
	if strings.Contains(got, "ghp_") {
		t.Errorf("RedactSecrets() leaked token: %s", got)
	}
	if !strings.Contains(got, redactedSecret) {
		t.Errorf("RedactSecrets() = %s, want redaction marker", got)
	}
}

func TestWrapUntrustedDiff(t *testing.T) {
	t.Parallel()

	wrapped := wrapUntrustedDiff("+password = hunter2")
	if !strings.Contains(wrapped, diffBeginMarker) || !strings.Contains(wrapped, diffEndMarker) {
		t.Fatalf("wrapUntrustedDiff() missing markers: %s", wrapped)
	}
	if strings.Contains(wrapped, "hunter2") {
		t.Errorf("wrapUntrustedDiff() leaked secret: %s", wrapped)
	}
}

func TestRepositoryStateContainsSecrets(t *testing.T) {
	t.Parallel()

	state := &model.RepositoryState{
		StagedFiles: []model.FileChange{
			{Path: "config.env", Status: "modified", Diff: "+API_KEY=sk-abcdefghijklmnopqrstuvwxyz"},
		},
	}
	if !RepositoryStateContainsSecrets(state) {
		t.Fatal("expected secrets to be detected in staged diff")
	}
}
