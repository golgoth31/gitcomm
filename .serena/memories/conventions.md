# Conventions

Constitution: `.specify/memory/constitution.md`. TDD obligatoire pour la logique métier.

- Interfaces + DI constructeurs; pas d'état global métier (Logger global existe).
- Erreurs wrappées `%w`; sentinelles `Err*`; pas de panic lib.
- `context.Context` partout.
- Noms: PascalCase exporté, camelCase privé, booléens `is`/`has`, interfaces `-er`.
- Tests: `_test.go` à côté, table-driven, `t.Parallel()` si isolé; intégration sous `test/integration/`.
- Conventional Commits types: feat fix docs style refactor test chore version.
- Commits git du repo: Conventional Commits (historique récent: `fix(deps):`, `feat(ai):`).
- Config: `${ENV}` substitué après parsing YAML (scalaires seulement); fichier 0600 vérifié; dir 0700 à la création.
- Providers: toujours `newAIHTTPClient` (timeout, body max 1MiB, pas de redirect cross-host ni HTTPS→HTTP) et une base URL explicite.
- Config git: `CLIConfigExtractor` (`git config --get`).
- porcelain `-z`; rename/copy `-z` = `XY DEST NUL ORIG NUL`.
- CreateCommit: message via stdin `-F -`.
