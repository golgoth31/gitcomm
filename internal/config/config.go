package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"
)

var (
	placeholderRegex = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	// placeholderLikeRegex also matches malformed placeholders so they can be rejected
	placeholderLikeRegex = regexp.MustCompile(`\$\{[^}]*\}?`)
)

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
		values, err := parseConfig(content)
		if err != nil {
			return nil, err
		}
		if err := v.MergeConfigMap(values); err != nil {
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
		maxTokens, err := parseMaxTokens(v.GetString(fmt.Sprintf("ai.providers.%s.max_tokens", name)))
		if err != nil {
			return nil, fmt.Errorf("invalid max_tokens for provider %s: %w", name, err)
		}
		providerConfig := model.AIProviderConfig{
			Name:      name,
			APIKey:    v.GetString(fmt.Sprintf("ai.providers.%s.api_key", name)),
			Model:     v.GetString(fmt.Sprintf("ai.providers.%s.model", name)),
			Endpoint:  v.GetString(fmt.Sprintf("ai.providers.%s.endpoint", name)),
			Timeout:   30 * time.Second,
			MaxTokens: maxTokens,
		}

		if timeoutStr := v.GetString(fmt.Sprintf("ai.providers.%s.timeout", name)); timeoutStr != "" {
			timeout, err := time.ParseDuration(timeoutStr)
			if err != nil {
				return nil, fmt.Errorf("invalid timeout for provider %s: %w", name, err)
			}
			if timeout <= 0 {
				return nil, fmt.Errorf("invalid timeout for provider %s: %s is not positive", name, timeoutStr)
			}
			providerConfig.Timeout = timeout
		}

		config.AI.Providers[name] = providerConfig
	}

	return config, nil
}

// parseMaxTokens returns 0, meaning the provider default, when value is empty.
func parseMaxTokens(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	maxTokens, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%q is not an integer", value)
	}
	if maxTokens < 0 {
		return 0, fmt.Errorf("%d is negative", maxTokens)
	}
	return maxTokens, nil
}

// ensurePrivateConfigPermissions returns an error if group or others can access the
// config file. It never changes the permissions itself.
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
		return fmt.Errorf("config file %s permissions %o are too open; run: chmod 600 %q", configPath, perm, configPath)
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

// parseConfig parses the YAML content, then substitutes environment variables in its
// scalar values. Substituting after parsing means a value can never alter the YAML
// structure, and placeholders in comments are ignored.
func parseConfig(content []byte) (map[string]any, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	var missing []string
	if err := substitutePlaceholders(&document, &missing); err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}

	values := map[string]any{}
	if document.IsZero() { // only comments
		return values, nil
	}
	if err := document.Decode(&values); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	return values, nil
}

// substitutePlaceholders replaces ${NAME} in every scalar below node and collects
// the names that are not set in the environment.
func substitutePlaceholders(node *yaml.Node, missing *[]string) error {
	for _, child := range node.Content {
		if err := substitutePlaceholders(child, missing); err != nil {
			return err
		}
	}
	if node.Kind != yaml.ScalarNode || !strings.Contains(node.Value, "${") {
		return nil
	}

	for _, placeholder := range placeholderLikeRegex.FindAllString(node.Value, -1) {
		if placeholderRegex.FindString(placeholder) != placeholder {
			return fmt.Errorf("invalid placeholder syntax %q on line %d: expected ${ENV_VAR_NAME}", placeholder, node.Line)
		}
	}
	node.Value = placeholderRegex.ReplaceAllStringFunc(node.Value, func(placeholder string) string {
		name := placeholderRegex.FindStringSubmatch(placeholder)[1]
		value, exists := os.LookupEnv(name)
		if !exists && !slices.Contains(*missing, name) {
			*missing = append(*missing, name)
		}
		return value
	})
	node.Tag = "!!str" // keep values such as "true" or "0123" as strings
	return nil
}
