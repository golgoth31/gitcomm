package model

// StagingState represents a snapshot of the git repository staging state at a specific point in time
type StagingState struct {
	// Index is a copy of the git index, used to restore the exact staging state
	Index *IndexSnapshot

	// Head is the current commit ("" before the first commit)
	Head string

	// Fingerprint identifies the staged content; it ignores git's internal bookkeeping
	Fingerprint string
}

// IndexSnapshot is a copy of git's index file. Copying the file keeps everything git
// records in it: partially staged files, intent-to-add entries, renames and conflicts.
type IndexSnapshot struct {
	// Content is the raw index file content
	Content []byte

	// Exists is false for a repository where nothing was ever staged
	Exists bool
}

// AutoStagingResult represents the result of an automatic staging operation
type AutoStagingResult struct {
	// StagedFiles is the list of file paths successfully staged
	StagedFiles []string

	// FailedFiles is the list of files that failed to stage
	FailedFiles []StagingFailure

	// Success is the overall success status (true if all files staged)
	Success bool
}

// HasFailures returns true if any files failed to stage
func (r *AutoStagingResult) HasFailures() bool {
	return len(r.FailedFiles) > 0
}

// GetFailedFilePaths returns the list of failed file paths
func (r *AutoStagingResult) GetFailedFilePaths() []string {
	var paths []string
	for _, failure := range r.FailedFiles {
		paths = append(paths, failure.FilePath)
	}
	return paths
}

// StagingFailure represents a single file staging failure
type StagingFailure struct {
	// FilePath is the path to the file that failed to stage
	FilePath string

	// Error is the error that occurred during staging
	Error error
}
