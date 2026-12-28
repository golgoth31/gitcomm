# Commands

```bash
make build            # go build -o gitcomm ./cmd/gitcomm
make test             # go test -v ./...
go test -v -run TestName ./internal/service/
make test-coverage
make lint             # golangci-lint run (config v2)
make format           # go fmt + goimports
go test ./...
```

Run CLI: `./gitcomm`, `./gitcomm -a`, `./gitcomm --provider openai`, `./gitcomm --skip-ai`, `--no-sign`, `--no-rtk`, `--config`.

Darwin: mêmes commandes Unix. `rtk` peut wrapper git; `make lint` exige golangci-lint v2.
