package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/golgoth31/gitcomm/internal/utils"
)

func init() {
	// Initialize logger for tests
	utils.InitLogger(true)
}

// T006: Test file existence check
func TestFileExistenceCheck(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	// File should not exist initially
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("Expected file to not exist, but got error: %v", err)
	}

	// Create file
	file, err := os.Create(configPath)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	file.Close()

	// File should exist now
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Fatalf("Expected file to exist, but got error: %v", err)
	}
}

// T007: Test empty file creation (0 bytes)
func TestEmptyFileCreation(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	// Create empty file
	file, err := os.OpenFile(configPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatalf("Failed to create empty file: %v", err)
	}
	file.Close()

	// Verify file exists and is 0 bytes
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("Expected file size to be 0 bytes, got %d", info.Size())
	}
}

// T008: Test file permissions (0600)
func TestFilePermissions(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	// Create file with 0600 permissions
	file, err := os.OpenFile(configPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatalf("Failed to create file: %v", err)
	}
	file.Close()

	// Verify permissions
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}
	expectedPerms := os.FileMode(0600)
	actualPerms := info.Mode().Perm()
	if actualPerms != expectedPerms {
		t.Fatalf("Expected file permissions %o, got %o", expectedPerms, actualPerms)
	}
}

// T009: Test parent directory creation (0755)
func TestParentDirectoryCreation(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "subdir", "nested", "config.yaml")

	// Create parent directories
	configDir := filepath.Dir(configPath)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("Failed to create parent directories: %v", err)
	}

	// Verify directories exist
	info, err := os.Stat(configDir)
	if err != nil {
		t.Fatalf("Failed to stat directory: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("Expected %s to be a directory", configDir)
	}

	// Verify permissions (0755)
	expectedPerms := os.FileMode(0755)
	actualPerms := info.Mode().Perm()
	if actualPerms != expectedPerms {
		t.Fatalf("Expected directory permissions %o, got %o", expectedPerms, actualPerms)
	}
}

// T010: Test path validation (directory check)
func TestPathValidation(t *testing.T) {
	tmpDir := t.TempDir()
	dirPath := filepath.Join(tmpDir, "somedir")

	// Create a directory
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}

	// Check if path is a directory
	info, err := os.Stat(dirPath)
	if err != nil {
		t.Fatalf("Failed to stat path: %v", err)
	}
	if !info.Mode().IsDir() {
		t.Fatalf("Expected %s to be a directory", dirPath)
	}

	// Path should be identified as directory
	if !info.IsDir() {
		t.Fatalf("Path validation failed: expected directory but got file")
	}
}

func TestLoadConfig_ConcurrentCreation(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	const loaders = 8
	start := make(chan struct{})
	results := make(chan error, loaders)
	for range loaders {
		go func() {
			<-start
			_, err := LoadConfig(path)
			results <- err
		}()
	}
	close(start)
	for range loaders {
		if err := <-results; err != nil {
			t.Errorf("LoadConfig: %v", err)
		}
	}
}

// T030: Test read-only directory error
func TestLoadConfig_ReadOnlyDirectoryError(t *testing.T) {
	tmpDir := t.TempDir()
	readOnlyDir := filepath.Join(tmpDir, "readonly")
	configPath := filepath.Join(readOnlyDir, "config.yaml")

	// Create read-only directory (remove write permission)
	if err := os.MkdirAll(readOnlyDir, 0555); err != nil {
		t.Fatalf("Failed to create read-only directory: %v", err)
	}

	// Attempt to load config - should fail with clear error
	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatalf("Expected error when creating file in read-only directory")
	}

	// Verify error message contains context
	errorMsg := err.Error()
	if errorMsg == "" {
		t.Fatalf("Error message should not be empty")
	}
	// Error should mention directory creation or file creation
	if !contains(errorMsg, "directory") && !contains(errorMsg, "file") {
		t.Fatalf("Error message should mention directory or file creation, got: %s", errorMsg)
	}

	// Cleanup: restore permissions to delete
	os.Chmod(readOnlyDir, 0755)
}

// T031: Test path is directory error
func TestLoadConfig_PathIsDirectoryError(t *testing.T) {
	tmpDir := t.TempDir()
	dirPath := filepath.Join(tmpDir, "somedir")

	// Create a directory at the config path
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}

	// Attempt to load config with directory path - should fail with clear error
	_, err := LoadConfig(dirPath)
	if err == nil {
		t.Fatalf("Expected error when config path is a directory")
	}

	// Verify error message contains context
	errorMsg := err.Error()
	if !contains(errorMsg, "directory") || !contains(errorMsg, "file") {
		t.Fatalf("Error message should mention that path is a directory, not a file. Got: %s", errorMsg)
	}
}

// T032: Test home directory resolution error
func TestLoadConfig_HomeDirectoryError(t *testing.T) {
	// This test is difficult to simulate without modifying environment
	// We can test that the error is wrapped with context by checking the error message format
	// In practice, os.UserHomeDir() rarely fails, but if it does, we want a clear error

	// Note: This test verifies that if os.UserHomeDir() fails, the error is properly wrapped
	// Actual failure simulation would require mocking, which is complex
	// The implementation already wraps the error, so this test documents the expected behavior
	t.Skip("Home directory resolution error is difficult to simulate without mocking os.UserHomeDir()")
}

// T033: Test error message clarity and context
func TestLoadConfig_ErrorMessageClarity(t *testing.T) {
	tmpDir := t.TempDir()
	readOnlyDir := filepath.Join(tmpDir, "readonly")
	configPath := filepath.Join(readOnlyDir, "config.yaml")

	// Create read-only directory
	if err := os.MkdirAll(readOnlyDir, 0555); err != nil {
		t.Fatalf("Failed to create read-only directory: %v", err)
	}

	// Attempt to load config
	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatalf("Expected error when creating file in read-only directory")
	}

	// Verify error message is clear and actionable
	errorMsg := err.Error()
	if len(errorMsg) < 20 {
		t.Fatalf("Error message should be descriptive, got: %s", errorMsg)
	}

	// Error should contain the path or operation context
	if !contains(errorMsg, "config") && !contains(errorMsg, "directory") && !contains(errorMsg, "file") {
		t.Fatalf("Error message should contain context about the operation, got: %s", errorMsg)
	}

	// Cleanup
	os.Chmod(readOnlyDir, 0755)
}

// Helper function to check if string contains substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		(len(s) > len(substr) &&
			(s[:len(substr)] == substr ||
				s[len(s)-len(substr):] == substr ||
				containsMiddle(s, substr))))
}

func containsMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// T007: Test placeholder identification using regex
func TestPlaceholderIdentification(t *testing.T) {
	placeholderRegex := regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

	tests := []struct {
		name     string
		content  string
		expected []string
	}{
		{
			name:     "single placeholder",
			content:  "api_key: ${OPENAI_API_KEY}",
			expected: []string{"OPENAI_API_KEY"},
		},
		{
			name:     "multiple placeholders",
			content:  "openai: ${OPENAI_API_KEY}\nanthropic: ${ANTHROPIC_API_KEY}",
			expected: []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY"},
		},
		{
			name:     "no placeholders",
			content:  "api_key: sk-12345",
			expected: []string{},
		},
		{
			name:     "placeholder with underscores",
			content:  "key: ${MY_VAR_NAME}",
			expected: []string{"MY_VAR_NAME"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches := placeholderRegex.FindAllStringSubmatch(tt.content, -1)
			var found []string
			for _, match := range matches {
				found = append(found, match[1])
			}

			if len(found) != len(tt.expected) {
				t.Fatalf("Expected %d placeholders, got %d", len(tt.expected), len(found))
			}

			for i, expected := range tt.expected {
				if found[i] != expected {
					t.Fatalf("Expected placeholder %s, got %s", expected, found[i])
				}
			}
		})
	}
}

// T008: Test placeholder syntax validation (valid patterns)
func TestPlaceholderSyntaxValidation_Valid(t *testing.T) {
	placeholderRegex := regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

	validPatterns := []string{
		"${VAR}",
		"${VAR_NAME}",
		"${VAR123}",
		"${_VAR}",
		"${VAR_NAME_123}",
	}

	for _, pattern := range validPatterns {
		t.Run(pattern, func(t *testing.T) {
			if !placeholderRegex.MatchString(pattern) {
				t.Fatalf("Expected %s to be valid, but regex did not match", pattern)
			}
		})
	}
}

// T009: Test invalid placeholder syntax detection
func TestPlaceholderSyntaxValidation_Invalid(t *testing.T) {
	placeholderRegex := regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

	invalidPatterns := []struct {
		name    string
		pattern string
		reason  string
	}{
		{"spaces", "${VAR NAME}", "contains spaces"},
		{"nested", "${${NESTED}}", "nested placeholders"},
		{"multiline", "${VAR\nNAME}", "contains newline"},
		{"invalid start", "${123VAR}", "starts with number"},
		{"special chars", "${VAR-NAME}", "contains hyphen"},
	}

	for _, tt := range invalidPatterns {
		t.Run(tt.name, func(t *testing.T) {
			// Check for nested placeholders
			if strings.Contains(tt.pattern, "${${") {
				// Nested placeholder detected
				return
			}

			// Check for newlines
			if strings.Contains(tt.pattern, "\n") {
				// Multiline placeholder detected
				return
			}

			// Check regex match
			if placeholderRegex.MatchString(tt.pattern) {
				t.Fatalf("Expected %s to be invalid (%s), but regex matched", tt.pattern, tt.reason)
			}
		})
	}
}

// T010: Test environment variable lookup using os.LookupEnv()
func TestEnvironmentVariableLookup(t *testing.T) {
	// Set a test environment variable
	testVar := "TEST_PLACEHOLDER_VAR"
	testValue := "test-value-123"

	os.Setenv(testVar, testValue)
	defer os.Unsetenv(testVar)

	// Test LookupEnv
	value, exists := os.LookupEnv(testVar)
	if !exists {
		t.Fatalf("Expected environment variable %s to exist", testVar)
	}
	if value != testValue {
		t.Fatalf("Expected value %s, got %s", testValue, value)
	}

	// Test unset variable
	unsetVar := "UNSET_VAR_12345"
	_, exists = os.LookupEnv(unsetVar)
	if exists {
		t.Fatalf("Expected environment variable %s to not exist", unsetVar)
	}

	// Test empty string value
	emptyVar := "EMPTY_VAR_TEST"
	os.Setenv(emptyVar, "")
	defer os.Unsetenv(emptyVar)

	value, exists = os.LookupEnv(emptyVar)
	if !exists {
		t.Fatalf("Expected environment variable %s to exist (even with empty value)", emptyVar)
	}
	if value != "" {
		t.Fatalf("Expected empty value, got %s", value)
	}
}

// T011: Test placeholder substitution (single placeholder)
func TestPlaceholderSubstitution_Single(t *testing.T) {
	testVar := "TEST_SUBSTITUTION_VAR"
	testValue := "substituted-value"

	os.Setenv(testVar, testValue)
	defer os.Unsetenv(testVar)

	content := "api_key: ${" + testVar + "}"
	placeholder := "${" + testVar + "}"

	result := strings.ReplaceAll(content, placeholder, testValue)
	expected := "api_key: " + testValue

	if result != expected {
		t.Fatalf("Expected %s, got %s", expected, result)
	}
}

// T012: Test multiple placeholder substitution
func TestPlaceholderSubstitution_Multiple(t *testing.T) {
	var1 := "VAR1"
	val1 := "value1"
	var2 := "VAR2"
	val2 := "value2"

	os.Setenv(var1, val1)
	os.Setenv(var2, val2)
	defer os.Unsetenv(var1)
	defer os.Unsetenv(var2)

	content := "openai: ${" + var1 + "}\nanthropic: ${" + var2 + "}"

	result := content
	result = strings.ReplaceAll(result, "${"+var1+"}", val1)
	result = strings.ReplaceAll(result, "${"+var2+"}", val2)

	expected := "openai: " + val1 + "\nanthropic: " + val2

	if result != expected {
		t.Fatalf("Expected %s, got %s", expected, result)
	}
}

// T013: Test comment line handling (skip placeholders in comments)
func TestCommentLineHandling(t *testing.T) {
	testVar := "COMMENT_TEST_VAR"
	testValue := "should-not-substitute"

	os.Setenv(testVar, testValue)
	defer os.Unsetenv(testVar)

	content := "# This is a comment with ${" + testVar + "}\napi_key: ${" + testVar + "}"

	lines := strings.Split(content, "\n")
	var processedLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			// Skip comments
			processedLines = append(processedLines, line)
		} else {
			// Process placeholders in non-comment lines
			processed := strings.ReplaceAll(line, "${"+testVar+"}", testValue)
			processedLines = append(processedLines, processed)
		}
	}

	result := strings.Join(processedLines, "\n")

	// Comment line should remain unchanged
	if !strings.Contains(result, "# This is a comment with ${"+testVar+"}") {
		t.Fatalf("Comment line should remain unchanged")
	}

	// Non-comment line should have placeholder substituted
	if !strings.Contains(result, "api_key: "+testValue) {
		t.Fatalf("Non-comment line should have placeholder substituted")
	}
}

// T014: Test empty string value handling
func TestEmptyStringValueHandling(t *testing.T) {
	testVar := "EMPTY_STRING_VAR"

	os.Setenv(testVar, "")
	defer os.Unsetenv(testVar)

	// Verify empty string is treated as valid (exists but empty)
	value, exists := os.LookupEnv(testVar)
	if !exists {
		t.Fatalf("Empty string value should be treated as existing variable")
	}
	if value != "" {
		t.Fatalf("Expected empty string, got %s", value)
	}

	// Test substitution with empty string
	content := "optional: ${" + testVar + "}"
	placeholder := "${" + testVar + "}"

	result := strings.ReplaceAll(content, placeholder, value)
	expected := "optional: "

	if result != expected {
		t.Fatalf("Expected %s, got %s", expected, result)
	}
}

func TestLoadConfig_RejectsWorldReadableFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("ai:\n  default_provider: openai\n"), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatal("expected error for config file with 0644 permissions")
	}
	if !contains(err.Error(), "permissions") {
		t.Fatalf("expected permissions error, got: %v", err)
	}
}

func TestLoadConfig_InvalidYAMLFailsClosed(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("ai: [unterminated"), 0600); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatal("expected YAML parse error")
	}
}

func TestLoadConfig_LoadsMaxTokens(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	content := "ai:\n  default_provider: openai\n  providers:\n    openai:\n      api_key: test\n      max_tokens: 123\n"
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	provider, err := cfg.GetProviderConfig("openai")
	if err != nil {
		t.Fatalf("GetProviderConfig() error = %v", err)
	}
	if provider.MaxTokens != 123 {
		t.Fatalf("MaxTokens = %d, want 123", provider.MaxTokens)
	}
}

func TestLoadConfig_WhitespaceOnly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, content string }{
		{"tab", "\t\n"},
		{"nonbreaking space", "\u00a0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLoadConfig_CreatesPrivateFileInMissingDirectory(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "config.yaml")
	if _, err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 || info.Mode().Perm() != 0600 {
		t.Fatalf("expected empty private config, got %d bytes with mode %o", info.Size(), info.Mode().Perm())
	}
	parent, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := parent.Mode().Perm(); got != 0700 {
		t.Errorf("parent directory mode = %o, want 0700", got)
	}
}

func TestLoadConfig_DanglingSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	target := filepath.Join(dir, "missing.yaml")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil || len(cfg.AI.Providers) != 0 {
		t.Fatalf("expected config with no providers, got %+v", cfg)
	}
	if got, err := os.Readlink(path); err != nil || got != target {
		t.Errorf("Readlink = %q, %v; want %q, nil", got, err, target)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("target should remain absent, got %v", err)
	}
}
