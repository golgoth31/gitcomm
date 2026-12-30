# gitcomm

Automate Conventional Commits messages with interactive prompts or AI assistance.

## Quick start

```bash
git clone https://github.com/golgoth31/gitcomm.git
cd gitcomm
go install ./cmd/gitcomm
gitcomm
```

## Features

- Interactive manual commit messages.
- AI-assisted generation with OpenAI, Anthropic, Mistral, OpenRouter, and local models.
- Conventional Commits validation.
- Automatic staging and staging-state restoration.
- SSH commit signing support.

## AI providers

Use `gitcomm --provider <name>` to select a provider or `gitcomm --skip-ai` for manual input.

## Documentation

- [User guide](user.html) · [Markdown](user.md)
- [Developer guide](developer.html) · [Markdown](developer.md)
