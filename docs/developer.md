# Developer guide

## Architecture

The CLI entry point is `cmd/gitcomm/main.go`. Business logic is orchestrated by `internal/service/`, AI providers implement `AIProvider`, and Git operations are wrapped by `GitRepository`.

## Development commands

```bash
make build
make test
make lint
make format
```

Run a single test with `go test -v -run TestFunctionName ./internal/service/`.

## Testing and linting

Tests use table-driven cases, `t.Parallel()`, and mocks for external interfaces. Linting uses `golangci-lint` v2 with `gofmt` and `goimports` formatting.

## Contribution workflow

Follow TDD for core business logic, use interfaces and dependency injection, avoid global state, wrap errors with context, and use Conventional Commits.

## Releases

`release-please` keeps the release PR updated from Conventional Commits on `main`. Do not create tags or changelog versions manually.
