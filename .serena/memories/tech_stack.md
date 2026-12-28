# Tech stack

- Go 1.27.0 (`go.mod`); CLAUDE.md dit encore 1.25.0+
- CLI: cobra + viper
- UI: charm.land/huh/v2, lipgloss/v2
- Logs: zerolog (`internal/utils.Logger`, debug via `-d`)
- Git: binaire `git` >= 2.34 (SSH signing)
- IA:
  - OpenAI: `github.com/openai/openai-go/v4` Responses API
  - Anthropic: `github.com/anthropics/anthropic-sdk-go/v2`
  - Mistral: `github.com/gage-technologies/mistral-go`
  - OpenRouter: client OpenAI v4 + base URL
  - local: HTTP OpenAI-compatible
- Config git fichiers: `github.com/go-git/gcfg/v2` (extracteur fichier seulement)
- Lint: golangci-lint v2 (`.golangci.yml` version "2")
- Darwin: line endings natifs; pas de particularité shell hors `rtk`
