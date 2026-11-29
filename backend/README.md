# backend

Go module `github.com/d4vops444/outsy/backend`, standard library only.

Today it has one binary, `cmd/api`: an HTTP API with `GET /healthz` (liveness), structured logs with `log/slog` and graceful shutdown on Ctrl+C or SIGTERM. The contract is [`api/openapi.yaml`](../api/openapi.yaml). `cmd/worker` (River) and `internal/` arrive with later issues.

## Configuration

All variables are optional. An empty value counts as unset. Invalid values stop the API before it opens a port, with every error listed, and exit code 1.

| Variable | Default | Valid values |
|---|---|---|
| `API_ADDR` | `127.0.0.1:8080` | `host:port`, port 0-65535 (`:8080` listens on all interfaces) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (any case) |
| `LOG_FORMAT` | `text` | `text`, `json` |

## Commands

Run from the repository root:

```sh
go -C backend run ./cmd/api          # start the API on 127.0.0.1:8080
go -C backend test ./...             # tests
go -C backend vet ./...              # static checks
gofmt -l backend                     # must print nothing
go -C backend run golang.org/x/vuln/cmd/govulncheck@latest ./...
go -C backend build -o bin/api.exe ./cmd/api   # compiled binary (bin/ is git-ignored)
```

```sh
curl -i http://127.0.0.1:8080/healthz   # 200 {"status":"ok"}
```

On Windows PowerShell use `curl.exe`, not `curl`.
