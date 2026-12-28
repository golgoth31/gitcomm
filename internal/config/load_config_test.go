package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
)

func loadConfigText(t *testing.T, content string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return LoadConfig(path)
}

func providerYAML(field string) string {
	return "ai:\n  providers:\n    openai:\n      " + field + "\n"
}

func TestLoadConfig_SubstitutesPlaceholders(t *testing.T) {
	const special = "a\"b: #c\\d\nx: ${GITCOMM_T_HOST}"
	t.Setenv("GITCOMM_T_HOST", "gw.example.com")
	t.Setenv("GITCOMM_T_SPECIAL", special)
	t.Setenv("GITCOMM_T_BOOL", "true")
	t.Setenv("GITCOMM_T_NUM", "0123")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"bare", "${GITCOMM_T_HOST}", "gw.example.com"},
		{"double quoted", `"${GITCOMM_T_HOST}"`, "gw.example.com"},
		{"single quoted", `'${GITCOMM_T_HOST}'`, "gw.example.com"},
		{"embedded", "https://${GITCOMM_T_HOST}/v1", "https://gw.example.com/v1"},
		{"embedded in quotes", `"https://${GITCOMM_T_HOST}/v1"`, "https://gw.example.com/v1"},
		{"trailing comment", "${GITCOMM_T_HOST} # ${GITCOMM_T_UNSET}", "gw.example.com"},
		{"special characters are not YAML and not re-expanded", "${GITCOMM_T_SPECIAL}", special},
		{"boolean stays a string", "${GITCOMM_T_BOOL}", "true"},
		{"number stays a string", "${GITCOMM_T_NUM}", "0123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := loadConfigText(t, providerYAML("endpoint: "+tt.value))
			if err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}
			if got := cfg.AI.Providers["openai"].Endpoint; got != tt.want {
				t.Errorf("Endpoint = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadConfig_IgnoresPlaceholdersInComments(t *testing.T) {
	if _, err := loadConfigText(t, "# old: ${GITCOMM_T_UNSET}\nai:\n  default_provider: openai\n"); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
}

func TestLoadConfig_FailsClosed(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"invalid placeholder name", providerYAML("api_key: ${MY-KEY}"), "invalid placeholder"},
		{"nested placeholder", providerYAML("api_key: ${${X}}"), "invalid placeholder"},
		{"multiline placeholder", providerYAML("api_key: ${FOO\n        BAR}"), "invalid placeholder"},
		{"invalid yaml", "ai: [unterminated", "failed to parse config file"},
		{"yaml list root", "- a\n", "failed to parse config file"},
		{"invalid timeout", providerYAML("timeout: soon"), "invalid timeout"},
		{"negative timeout", providerYAML("timeout: -5s"), "invalid timeout"},
		{"negative max_tokens", providerYAML("max_tokens: -3"), "invalid max_tokens"},
		{"non-numeric max_tokens", providerYAML("max_tokens: lots"), "invalid max_tokens"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadConfigText(t, tt.content)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadConfig() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfig_ChecksPermissions(t *testing.T) {
	tests := []struct {
		mode    os.FileMode
		wantErr bool
	}{
		{0600, false}, {0400, false},
		{0640, true}, {0620, true}, {0610, true}, {0604, true}, {0644, true},
	}

	for _, tt := range tests {
		t.Run(tt.mode.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("ai:\n  default_provider: openai\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tt.mode); err != nil {
				t.Fatal(err)
			}
			_, err := LoadConfig(path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("LoadConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !strings.Contains(err.Error(), "chmod 600") {
				t.Errorf("error %q does not say how to fix the permissions", err)
			}
		})
	}
}

func TestLoadConfig_ExampleLoadsWithOnlyDefaultProviderKey(t *testing.T) {
	for _, name := range []string{"ANTHROPIC_API_KEY", "MISTRAL_API_KEY", "OPENROUTER_API_KEY"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OPENAI_API_KEY", "key")

	content, err := os.ReadFile("../../configs/config.yaml.example")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigText(t, string(content))
	if err != nil {
		t.Fatalf("example config does not load: %v", err)
	}
	want := model.AIProviderConfig{Name: "openai", APIKey: "key", Model: "gpt-4.1-nano", Timeout: 30 * time.Second}
	if got := cfg.AI.Providers["openai"]; got != want {
		t.Errorf("openai provider = %+v, want %+v", got, want)
	}
}
