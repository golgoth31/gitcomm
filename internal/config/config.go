package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/spf13/viper"
)

var placeholderRegex = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Config represents the application configuration
type Config struct {
	AI AIConfig
}

// AIConfig represents AI provider configuration
type AIConfig struct {
	DefaultProvider string
	Providers       map[string]model.AIProviderConfig
}

// LoadConfig loads configuration from file or environment variables
func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()

	if configPath == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		configPath = filepath.Join(homeDir, ".gitcomm", "config.yaml")
	}

	if info, err := os.Stat(configPath); err == nil && info.Mode().IsDir() {
		return nil, fmt.Errorf("config path is a directory, not a file: %s", configPath)
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		configDir := filepath.Dir(configPath)
		if err := os.MkdirAll(configDir, 0700); err != nil {
			return nil, fmt.Errorf("failed to create config directory %s: %w", configDir, err)
		}

		file, err := os.OpenFile(configPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			if os.IsExist(err) {
				// File was created by another process, treat as success
			} else {
				return nil, fmt.Errorf("failed to create config file: %w", err)
			}
		} else {
			if cerr := file.Close(); cerr != nil {
				return nil, fmt.Errorf("failed to close config file: %w", cerr)
			}
			utils.Logger.Debug().Str("path", configPath).Msg("Created config file")
		}
	}

	if err := ensurePrivateConfigPermissions(configPath); err != nil {
		return nil, err
	}

	v.SetConfigType("yaml")
	v.SetEnvPrefix("GITCOMM")
	v.AutomaticEnv()

	content, err := os.ReadFile(configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	} else if len(strings.TrimSpace(string(content))) > 0 {
		substituted, err := substitutePlaceholdersInContent(string(content))
		if err != nil {
			return nil, err
		}

		if err := v.ReadConfig(strings.NewReader(substituted)); err != nil {
			return nil, fmt.Errorf("failed to parse config file: %w", err)
		}
	}

	config := &Config{
		AI: AIConfig{
			DefaultProvider: v.GetString("ai.default_provider"),
			Providers:       make(map[string]model.AIProviderConfig),
		},
	}

	providers := v.GetStringMap("ai.providers")
	for name := range providers {
		providerConfig := model.AIProviderConfig{
			Name:      name,
			APIKey:    v.GetString(fmt.Sprintf("ai.providers.%s.api_key", name)),
			Model:     v.GetString(fmt.Sprintf("ai.providers.%s.model", name)),
			Endpoint:  v.GetString(fmt.Sprintf("ai.providers.%s.endpoint", name)),
			Timeout:   30 * time.Second,
			MaxTokens: v.GetInt(fmt.Sprintf("ai.providers.%s.max_tokens", name)),
		}

		if timeoutStr := v.GetString(fmt.Sprintf("ai.providers.%s.timeout", name)); timeoutStr != "" {
			timeout, err := time.ParseDuration(timeoutStr)
			if err != nil {
				return nil, fmt.Errorf("invalid timeout for provider %s: %w", name, err)
			}
			providerConfig.Timeout = timeout
		}

		config.AI.Providers[name] = providerConfig
	}

	return config, nil
}

func ensurePrivateConfigPermissions(configPath string) error {
	info, err := os.Stat(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat config file: %w", err)
	}
	perm := info.Mode().Perm()
	if perm&0077 != 0 {
		return fmt.Errorf("config file %s permissions %o are too open; expected 0600", configPath, perm)
	}
	return nil
}

// GetProviderConfig returns the configuration for a specific provider
func (c *Config) GetProviderConfig(name string) (*model.AIProviderConfig, error) {
	if c == nil {
		return nil, fmt.Errorf("configuration is not loaded")
	}
	if name == "" {
		name = c.AI.DefaultProvider
	}

	provider, ok := c.AI.Providers[name]
	if !ok {
		return nil, fmt.Errorf("provider %s not configured", name)
	}

	return &provider, nil
}

func findPlaceholders(content string) []string {
	matches := placeholderRegex.FindAllStringSubmatch(content, -1)
	var vars []string
	for _, match := range matches {
		if len(match) > 1 {
			vars = append(vars, match[1])
		}
	}
	return vars
}

func validatePlaceholderSyntax(content string) error {
	if strings.Contains(content, "${${") {
		return fmt.Errorf("nested placeholders not allowed")
	}

	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.Contains(line, "${") {
			if strings.Contains(line, "${") && !strings.Contains(line, "}") {
				if i+1 < len(lines) && strings.Contains(lines[i+1], "}") {
					return fmt.Errorf("multiline placeholders not allowed")
				}
			}
		}
	}

	matches := placeholderRegex.FindAllStringSubmatch(content, -1)
	for _, match := range matches {
		if len(match) > 0 {
			placeholder := match[0]
			varName := match[1]
			for _, r := range varName {
				if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
					return fmt.Errorf("invalid placeholder syntax: %s (invalid character in variable name)", placeholder)
				}
			}
			if strings.Contains(placeholder, " ") {
				return fmt.Errorf("invalid placeholder syntax: %s (spaces not allowed)", placeholder)
			}
		}
	}

	return nil
}

func extractEnvVarNames(content string) []string {
	return findPlaceholders(content)
}

func validateEnvVarsExist(varNames []string) error {
	var missing []string
	for _, v := range varNames {
		if _, exists := os.LookupEnv(v); !exists {
			missing = append(missing, v)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

func yamlQuote(value string) string {
	return strconv.Quote(value)
}

func substitutePlaceholders(content string, varNames []string) string {
	result := content
	for _, v := range varNames {
		placeholder := fmt.Sprintf("${%s}", v)
		value := os.Getenv(v)
		quoted := yamlQuote(value)
		result = strings.ReplaceAll(result, `"`+placeholder+`"`, quoted)
		result = strings.ReplaceAll(result, `'`+placeholder+`'`, quoted)
		result = strings.ReplaceAll(result, placeholder, quoted)
	}
	return result
}

func processContentWithComments(content string, processFunc func(string) (string, error)) (string, error) {
	lines := strings.Split(content, "\n")
	var processedLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			processedLines = append(processedLines, line)
		} else {
			processed, err := processFunc(line)
			if err != nil {
				return "", err
			}
			processedLines = append(processedLines, processed)
		}
	}

	return strings.Join(processedLines, "\n"), nil
}

func substitutePlaceholdersInContent(content string) (string, error) {
	if err := validatePlaceholderSyntax(content); err != nil {
		return "", fmt.Errorf("invalid placeholder syntax: %w", err)
	}

	varNames := findPlaceholders(content)
	if len(varNames) == 0 {
		return content, nil
	}

	uniqueVars := make(map[string]bool)
	var deduplicated []string
	for _, v := range varNames {
		if !uniqueVars[v] {
			uniqueVars[v] = true
			deduplicated = append(deduplicated, v)
		}
	}

	if err := validateEnvVarsExist(deduplicated); err != nil {
		return "", err
	}

	result, err := processContentWithComments(content, func(line string) (string, error) {
		return substitutePlaceholders(line, deduplicated), nil
	})
	if err != nil {
		return "", err
	}

	return result, nil
}
