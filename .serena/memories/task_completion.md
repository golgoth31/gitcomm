# Task completion

Quand une tâche de code est terminée:

1. `gofmt -w` sur les fichiers Go touchés (ou `make format` si goimports dispo)
2. `go test ./...`
3. `make lint` / `golangci-lint run`
4. `go build -o gitcomm ./cmd/gitcomm` si le CLI a changé

Si `golangci-lint` échoue en typecheck `export data version` vs Go 1.27, c'est un mismatch outil/toolchain: relancer avec `GOTOOLCHAIN` = version Go du linter (`golangci-lint --version`).

Ne pas committer `.serena/cache/`, `project.local.yml`, binaires `gitcomm`, `config.yaml`.
