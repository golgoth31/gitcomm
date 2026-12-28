# Tech stack

- Go 1.27.0 (`go.mod`)
- CLI: cobra + viper
- UI: charm.land/huh/v2, lipgloss/v2
- Logs: zerolog (`internal/utils.Logger`, debug via `-d`)
- Git: binaire `git` >= 2.34 (SSH signing)
- IA:
  - OpenAI: `github.com/openai/openai-go/v4` Responses API
  - Anthropic: `github.com/anthropics/anthropic-sdk-go/v2`
  - Mistral: HTTP OpenAI-compatible (`internal/ai/chat_completions.go`)
  - OpenRouter: client OpenAI v4 + base URL
  - local: HTTP OpenAI-compatible
- Lint: golangci-lint v2 (`.golangci.yml` version "2")
- Darwin: line endings natifs; pas de particularité shell hors `rtk`
