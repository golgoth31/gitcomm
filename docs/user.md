# User guide

## Installation

Requirements: Go 1.27.0 or later and Git 2.34 or later.

```bash
git clone https://github.com/golgoth31/gitcomm.git
cd gitcomm
go install ./cmd/gitcomm
```

## Quick start

Run `gitcomm` inside a Git repository. Modified files are staged automatically. Use `gitcomm -a` to include untracked files.

## Configuration

The configuration file is created at `~/.gitcomm/config.yaml` with `0600` permissions. Add the providers you use and reference API keys with `${ENV_VAR}` placeholders.

```yaml
ai:
  default_provider: openai
  providers:
    openai:
      api_key: ${OPENAI_API_KEY}
      model: gpt-4.1-nano
```

Set the referenced environment variables. For other providers, use `ANTHROPIC_API_KEY`, `MISTRAL_API_KEY`, or `OPENROUTER_API_KEY` as appropriate.

```bash
export OPENAI_API_KEY="your-api-key-here"
```

Custom endpoints must use HTTPS, except loopback addresses.

## AI providers

Supported providers are OpenAI, Anthropic, Mistral, OpenRouter, and local models through an OpenAI-compatible endpoint.

Use `gitcomm --provider <name>` to override the default provider or `gitcomm --skip-ai` for manual input.

## CLI options

- `-a, --add-all`: stage modified and untracked files.
- `-s, --no-signoff`: omit the `Signed-off-by` line.
- `--no-sign`: disable commit signing.
- `--provider <name>`: select an AI provider.
- `--skip-ai`: skip AI generation.
- `--config <path>`: use a custom configuration file.
- `-d, --debug`: enable debug logging.

## Safety and state restoration

Cancelling or rejecting a commit restores the previous staging state. Already staged and partially staged files are preserved.

## Example commit messages

```text
feat(auth): add user authentication

Implement JWT-based authentication with refresh tokens.
```

```text
fix(api): resolve timeout issue in request handler

The handler was not properly handling context cancellation.
```
