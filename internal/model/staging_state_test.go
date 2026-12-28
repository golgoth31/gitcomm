package model

import (
	"testing"
)

func TestAutoStagingResult_HasFailures(t *testing.T) {
	tests := []struct {
		name   string
		result *AutoStagingResult
		want   bool
	}{
		{
			name: "has failures",
			result: &AutoStagingResult{
				FailedFiles: []StagingFailure{
					{FilePath: "file1.txt"},
				},
			},
			want: true,
		},
		{
			name: "no failures",
			result: &AutoStagingResult{
				FailedFiles: []StagingFailure{},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.result.HasFailures(); got != tt.want {
				t.Errorf("AutoStagingResult.HasFailures() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAutoStagingResult_GetFailedFilePaths(t *testing.T) {
	result := &AutoStagingResult{
		FailedFiles: []StagingFailure{
			{FilePath: "file1.txt"},
			{FilePath: "file2.txt"},
		},
	}

	got := result.GetFailedFilePaths()
	want := []string{"file1.txt", "file2.txt"}

	if len(got) != len(want) {
		t.Errorf("AutoStagingResult.GetFailedFilePaths() length = %d, want %d", len(got), len(want))
		return
	}

	for i, f := range want {
		if got[i] != f {
			t.Errorf("AutoStagingResult.GetFailedFilePaths()[%d] = %q, want %q", i, got[i], f)
		}
	}
}
