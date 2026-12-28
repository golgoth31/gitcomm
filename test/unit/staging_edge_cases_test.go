package unit

import (
	"testing"

	"github.com/golgoth31/gitcomm/internal/model"
)

func TestAutoStagingResult_EdgeCases(t *testing.T) {
	tests := []struct {
		name   string
		result *model.AutoStagingResult
		want   bool
	}{
		{
			name: "success with no files",
			result: &model.AutoStagingResult{
				StagedFiles: []string{},
				FailedFiles: []model.StagingFailure{},
				Success:     true,
			},
			want: false,
		},
		{
			name: "failure with no failed files (invalid state)",
			result: &model.AutoStagingResult{
				StagedFiles: []string{},
				FailedFiles: []model.StagingFailure{},
				Success:     false,
			},
			want: false,
		},
		{
			name: "partial failure",
			result: &model.AutoStagingResult{
				StagedFiles: []string{"file1.txt"},
				FailedFiles: []model.StagingFailure{
					{FilePath: "file2.txt"},
				},
				Success: false,
			},
			want: true,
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
