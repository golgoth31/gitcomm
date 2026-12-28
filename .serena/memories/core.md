# gitcomm

CLI Go qui génère des messages Conventional Commits (manuel ou IA).
Module: `github.com/golgoth31/gitcomm`. Binaire: `gitcomm`.

## Source map

- `cmd/gitcomm/main.go` → `internal/cmd` (Cobra)
- `internal/cmd/root.go` — flags, SIGINT/SIGTERM, restore staging, exit 130
- `internal/service/commit_service.go` — workflow CreateCommit
- `internal/ai/` — `AIProvider` + openai/anthropic/mistral/openrouter/local
- `internal/repository/` — `GitRepository` via git CLI (pas go-git)
- `internal/config/` — YAML `~/.gitcomm/config.yaml`, `${ENV}` 
- `internal/ui/` — prompts Huh
- `pkg/ai/prompt/` — prompt unifié + redaction secrets
- `pkg/conventional/` — validation Conventional Commits
- `pkg/git/config/` — CLIConfigExtractor
- `pkg/tokenization/` — estimation tokens
- `test/integration/` — tests git réels

## Invariants

- Git via CLI externe, jamais go-git pour les ops repo.
- Index restauré (copie du fichier index) si commit annulé/erreur; pas de restore si commit OK.
- Config fail-closed: YAML invalide ou perms trop ouvertes → erreur.
- Endpoints IA: HTTPS, HTTP seulement loopback.
- Diffs IA = données non fiables; secrets redacted.
- Signature SSH: si activée et échec → fail-closed (pas de fallback unsigned).
- `--no-sign` passe `--no-gpg-sign`.
- rtk: proxy git seulement si `rtk git --version` répond; `--no-rtk` désactive.

Voir aussi: `mem:tech_stack`, `mem:suggested_commands`, `mem:conventions`, `mem:task_completion`.
Workflow commit: `internal/service/commit_service.go`.
