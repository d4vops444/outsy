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
go -C backend build -o bin/api ./cmd/api   # compiled binary (bin/ is git-ignored; add .exe on Windows)
```

### Windows with Smart App Control

Smart App Control blocks the unsigned binaries that `go run` and `go test` build in a temp folder, and it has no per-folder exceptions. Run the same commands in the official Go image instead (PowerShell, repository root). The two named volumes keep the module and build caches between runs.

```powershell
# tests, formatting and static checks
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4 sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# vulnerability check
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4 go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# start the API on 127.0.0.1:8080 (Ctrl+C to stop)
docker run --rm -it --init -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4 sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"
```

- `API_ADDR=0.0.0.0:8080`: inside a container `127.0.0.1` is the container's own loopback; `-p 127.0.0.1:8080:8080` keeps the port closed to the network.
- `--init`: a process running as PID 1 ignores signals it has no handler for, so a second Ctrl+C would be lost. `--init` makes a tiny init (tini) PID 1 and forwards signals to the API.
- The image tag matches the `go` line in `go.mod`: the official image sets `GOTOOLCHAIN=local`, so an older image fails instead of downloading the right Go.

```sh
curl -i http://127.0.0.1:8080/healthz   # 200 {"status":"ok"}
```

On Windows PowerShell use `curl.exe`, not `curl`.
