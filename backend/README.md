# backend

Go module `github.com/d4vops444/outsy/backend`. The code uses the standard library only; the modules in `go.mod` belong to the `govulncheck` tool and are not linked into the API.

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
go -C backend tool govulncheck ./...  # vulnerability check (version pinned in go.mod)
go -C backend build -o bin/api ./cmd/api   # compiled binary (bin/ is git-ignored; add .exe on Windows)
```

CI ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) runs the same formatting, vet, test and `govulncheck` checks in the same Go image. It also runs the tests with `-race` and scans the git history with gitleaks.

### Windows with Smart App Control

Smart App Control blocks the unsigned binaries that `go run` and `go test` build in a temp folder, and it has no per-folder exceptions. Run the same commands in the official Go image instead (PowerShell, repository root). The two named volumes keep the module and build caches between runs.

```powershell
# tests, formatting and static checks
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# vulnerability check
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 go tool govulncheck ./...

# start the API on 127.0.0.1:8080 (Ctrl+C to stop)
docker run --rm -it --init -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"
```

- `API_ADDR=0.0.0.0:8080`: inside a container `127.0.0.1` is the container's own loopback; `-p 127.0.0.1:8080:8080` keeps the port closed to the network.
- `--init`: a process running as PID 1 ignores signals it has no handler for, so a second Ctrl+C would be lost. `--init` makes a tiny init (tini) PID 1 and forwards signals to the API.
- The image tag matches the `go` line in `go.mod`, and the digest pins the exact image: the official image sets `GOTOOLCHAIN=local`, so an older image fails instead of downloading the right Go.

```sh
curl -i http://127.0.0.1:8080/healthz   # 200 {"status":"ok"}
```

On Windows PowerShell use `curl.exe`, not `curl`.

## Updating Go

Dependabot does not update these, so change them by hand, in one PR:

1. The `go` line in `go.mod`.
2. The image tag and digest in `.github/workflows/ci.yml` (two jobs: `go` and `govulncheck`), in this README and in `CLAUDE.md`. Get the digest with `docker buildx imagetools inspect golang:<version>` and use the top `Digest:` line (the multi-arch index, not a per-platform one).
3. Not Go, but also manual: the gitleaks version and digest in `.github/workflows/ci.yml` and `CLAUDE.md`.
4. Check the `govulncheck` version, even with no Go update: `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`. Dependabot is configured to propose it, but that is not proven yet.

A red `govulncheck` job caused by a standard library vulnerability is the signal to do this. If the vulnerability comes from a module, update the module instead.

CI runs the workflow file of the PR itself, so a PR can weaken its own checks. Review by hand anything that touches `.github/`, `.gitleaks.toml`, `.gitleaksignore` or the `tool` and `replace` lines of `go.mod` (and any `gitleaks:allow` comment).
