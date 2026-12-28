# Conventions

Constitution: `.specify/memory/constitution.md`. TDD obligatoire pour la logique métier.

- Interfaces + DI constructeurs; pas d'état global métier (Logger global existe).
- Erreurs wrappées `%w`; sentinelles `Err*`; pas de panic lib.
- `context.Context` partout.
- Noms: PascalCase exporté, camelCase privé, booléens `is`/`has`, interfaces `-er`.
- Tests: `_test.go` à côté, table-driven, `t.Parallel()` si isolé; intégration sous `test/integration/`.
- Conventional Commits types: feat fix docs style refactor test chore version.
- Commits git du repo: Conventional Commits (historique récent: `fix(deps):`, `feat(ai):`).
- Config: `${ENV}` quoté YAML; fichier 0600; dir 0700.
- Providers: timeouts HTTP, body max 1MiB, pas de redirect cross-host.
- Git prod: `CLIConfigExtractor` (`git config --get`); tests extracteur fichier restent sur fakes `.git/config`.
- porcelain `-z`; rename/copy `-z` = `XY DEST NUL ORIG NUL`.
- CreateCommit: message via stdin `-F -`.
