# backend

Go module `github.com/d4vops444/outsy/backend`. It uses the standard library plus a few modules: [pgx](https://github.com/jackc/pgx) (PostgreSQL driver and pool), [goose](https://github.com/pressly/goose) (migrations), [sqlc](https://sqlc.dev) (generated query code, run from its own Docker image, not a Go dependency) and `golang.org/x/text` (Unicode NFC for place names; the standard library has no normaliser). `testcontainers-go` is used by the integration tests only. The module `golang.org/x/vuln` in `go.mod` belongs to the `govulncheck` tool and is not linked into the binaries.

Two binaries today:

- `cmd/api`: an HTTP API with `GET /healthz` (liveness), `GET /readyz` (readiness: pings the database) and `POST /places/search` (places around a point), structured logs with `log/slog` and graceful shutdown on Ctrl+C or SIGTERM. The contract is [`api/openapi.yaml`](../api/openapi.yaml). `api -healthcheck` is a second mode of the same binary, used as the container healthcheck (see "Container image").
- `cmd/migrate`: applies the SQL migrations of [`db/migrations/`](../db/migrations/) (`up`, `down`, `status`).

`internal/db` holds the queries (`query.sql`, the generated Go next to it, and `places.go` with `PlacesNear`, the only way to run the radius query). `UpsertPlace` writes one place from a source (keyed by `source_key` + `source_record_id`, `ST_Point(lon, lat)`); the importer that calls it validates the input first (coordinates included), and the CHECKs of migration 00003 are the last line: six categories (no `other`), a complete source, `sources` as an array of 1 to 8 entries where every entry has exactly the keys `dataset`, `id` and `license`, each a text of 1 to 128 characters from `A-Za-z0-9._:/+-` (no space, brace, quote or comma, so a serialised record does not fit), and no `guest_house`, `holiday_rental_home` or `private_lodging` in `source_label` (ADR 0008). **Older data never wins:** an existing row is overwritten only when the new `external_updated_at` is NULL, the stored one is NULL, or new >= stored. When that guard blocks the update, `RETURNING` gives no row and `UpsertPlace` returns `pgx.ErrNoRows`: it means "ignored, the stored row is newer", the row is untouched, and the importer must treat it as a normal outcome (count it), not as a failure. A new NULL date still updates the other fields but keeps the stored date (`COALESCE`), so a date is never erased. A refused write (SQLSTATE 23514) also leaves the existing row as it was. `internal/dbtest` is the test helper that starts PostGIS. `cmd/worker` (River) arrives with a later issue.

## Configuration

An empty value counts as unset. Invalid values stop the API before it opens a port, with every error listed, and exit code 1. The messages never repeat the value of `DATABASE_URL`, because it holds the password.

| Variable | Default | Valid values |
|---|---|---|
| `DATABASE_URL` | none, **required** (API and `migrate`) | PostgreSQL URL, `postgres://user:password@host:5432/db?sslmode=disable`. `sslmode=disable` is for local development only |
| `API_ADDR` | `127.0.0.1:8080` | `host:port`, port 0-65535 (`:8080` listens on all interfaces) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (any case) |
| `LOG_FORMAT` | `text` | `text`, `json` |
| `MIGRATIONS_DIR` | `../db/migrations` | folder with the migrations (`migrate` only; relative to `backend/`) |

`DATABASE_URL` lives in `infra/.env` (copy of [`infra/.env.example`](../infra/.env.example)), next to `POSTGRES_PASSWORD`, with the same password (letters and digits only, because it goes inside a URL, and no quotes). Always pass it with `--env-file infra/.env` and never with `-e DATABASE_URL=...`: the PowerShell history is plain text.

The API does not connect at startup: the pool opens connections when needed, so the API starts with Postgres down and `/readyz` answers 503 until it is back.

**`statement_timeout`:** the API pool sets `statement_timeout=5s` on every connection, so no query of the API runs for more than 5 seconds, even one that forgets its context. To use another value, put `statement_timeout=<milliseconds>` in `DATABASE_URL` (for example `...?sslmode=disable&statement_timeout=2000`); a value in the URL wins over the default. It is set in `cmd/api` only: `migrate` has none, because a migration may take long. `/places/search` also gives each search a 2 second deadline, which fires first.

## Commands

Run from the repository root:

```sh
go -C backend run ./cmd/api          # start the API on 127.0.0.1:8080 (needs DATABASE_URL)
go -C backend test ./...             # tests
go -C backend vet ./...              # static checks
gofmt -l backend                     # must print nothing
go -C backend tool govulncheck ./...  # vulnerability check (version pinned in go.mod)
go -C backend build -o bin/api ./cmd/api   # compiled binary (bin/ is git-ignored; add .exe on Windows)
```

CI ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) runs formatting, `go vet -tags integration` and `go test -race -tags integration` in the same Go image, so it also runs the integration tests (below), with the Docker socket of the runner. It also runs `govulncheck` and scans the git history with gitleaks.

The integration job never moves to a self-hosted runner: the Docker socket is root on the host, and the job runs the code of the PR.

### Windows with Smart App Control

Smart App Control blocks the unsigned binaries that `go run` and `go test` build in a temp folder, and it has no per-folder exceptions. Run the same commands in the official Go image instead (PowerShell, repository root). The two named volumes keep the module and build caches between runs.

```powershell
# tests, formatting and static checks (no Docker socket, no database)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# vulnerability check
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go tool govulncheck ./...
```

The commands below need the migrations folder next to the module, so they mount the repository layout (`/src/backend` and `/src/db/migrations`). To keep them short, define two variables in the PowerShell window first (they live only in that window). `@M` passes each array element as one argument.

```powershell
$GO = "golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb"
$M  = @("-v", "${PWD}\backend:/src/backend", "-v", "${PWD}\db\migrations:/src/db/migrations:ro",
        "-v", "outsy-gomod:/go/pkg/mod", "-v", "outsy-gocache:/root/.cache/go-build", "-w", "/src/backend")
```

#### Integration tests

They start a real PostGIS container with testcontainers, from the image and digest in `infra/docker-compose.yml`, and apply the migrations. They have the build tag `integration`, so the plain `go test ./...` never runs them.

This command does not use `@M`: it mounts `backend/` read-only (`:ro`), because the tests only need to read the code. Go writes only to the two cache volumes (and to `/tmp` inside the container).

```powershell
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_RYUK_DISABLED=true -v "${PWD}\backend:/src/backend:ro" -v "${PWD}\api:/src/api:ro" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v "${PWD}\db\seeds:/src/db/seeds:ro" -v "${PWD}\infra\docker-compose.yml:/src/infra/docker-compose.yml:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend $GO sh -c 'go vet -tags integration ./... && go test -count=1 -timeout 5m -tags integration ./... -v'

docker ps -a --filter label=org.testcontainers=true      # must be empty afterwards
```

After any failure (or Ctrl+C) run that `docker ps -a` line: a container that is left behind keeps running and holds memory until you remove it.

- Without Docker the tests **fail**, they are not skipped: a setup that silently skips them would look green.
- `-count=1` turns the test cache off: a cached "ok" would not have talked to Docker at all.
- `-timeout 5m` makes a hung container pull or start fail instead of waiting for the default 10 minutes.
- `-v /var/run/docker.sock:...` gives the test code full control of your Docker (it can read and write your disk, `infra/.env` included). It appears in this command only. The repository is not mounted as a whole, only `backend/` (read-only), `db/migrations/`, `db/seeds/` (the seed test reads `dev_places.sql`; without this mount that test fails with a message that says so) and the compose file, and `--env-file` is not used here: the tests use their own database with a random password, never yours.
- `TESTCONTAINERS_RYUK_DISABLED=true`: Ryuk is a helper container that would remove the test containers if the test process dies. It is an image without a digest that receives the Docker socket, so it is off. The price: a test killed halfway (Ctrl+C, timeout) leaves its container behind. Remove them by hand:

  ```powershell
  docker ps -aq --filter label=org.testcontainers=true | ForEach-Object { docker rm -f $_ }
  ```
- If the tests cannot reach the container (the port is published on the Docker host, not inside the Go container), add `-e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal`.

#### Migrations

Start the database first (`docker compose -f infra/docker-compose.yml up -d --wait`). The migrations are applied in a step of their own, never by the API.

```powershell
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate up       # apply all pending
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate status   # applied / pending
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate down     # roll back ONE migration
```

`--network outsy_default` is the Compose network, where the database is reachable as host `db` (the host in the `.env.example` URL).

`migrate` has no timeout of its own: with the database down or unreachable it can hang for a long time instead of failing. Add `connect_timeout` to the URL (for example `...?sslmode=disable&connect_timeout=5`) to make it fail after 5 seconds.

#### sqlc

sqlc generates the Go code in `internal/db` from the migrations (the schema) and `internal/db/query.sql` (the queries). It runs from its official image, pinned by digest, and the generated files are committed. Never edit them by hand.

```powershell
$SQLC = "sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537"
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend $SQLC generate
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend $SQLC diff   # no output: generated code is up to date
```

#### API with the database

```powershell
# terminal 1 (Ctrl+C to stop)
docker run --rm -it --init --name outsy-api --network outsy_default --env-file infra/.env -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 @M $GO sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"
```

- `API_ADDR=0.0.0.0:8080`: inside a container `127.0.0.1` is the container's own loopback; `-p 127.0.0.1:8080:8080` keeps the port closed to the network.
- `--init`: a process running as PID 1 ignores signals it has no handler for, so a second Ctrl+C would be lost. `--init` makes a tiny init (tini) PID 1 and forwards signals to the API.
- The image tag matches the `go` line in `go.mod`, and the digest pins the exact image: the official image sets `GOTOOLCHAIN=local`, so an older image fails instead of downloading the right Go.

```powershell
# terminal 2
curl.exe -i http://127.0.0.1:8080/healthz   # 200 {"status":"ok"}, even with the database down
curl.exe -i http://127.0.0.1:8080/readyz    # 200 {"status":"ok"}; 503 {"status":"unavailable"} within 2 s if the database is down
```

On Windows PowerShell use `curl.exe`, not `curl`. A `/readyz` failure writes its reason (for example a wrong password) to the API log, never to the response. The ping result is reused for 1 second, so repeated calls cost one ping and one WARN line per second at most, and the answer can lag the database by that second. `/readyz` is not a public endpoint: the reverse proxy must not expose it to the internet.

## Container image

[`Dockerfile`](Dockerfile) builds the API only (`cmd/api`; the `migrate` tool and the migrations are not in the image, see ADR 0006). The build context is `backend/`, so nothing outside this folder, `infra/.env` included, can reach the build, and [`.dockerignore`](.dockerignore) is an allowlist: `go.mod`, `go.sum`, `cmd/api/` and `internal/` without the tests. A new file in `backend/` stays out of the image unless you list it there.

```powershell
docker build -t outsy-api backend

# by hand, like the other docker run commands (the stack must be up, see "API with the database")
docker run --rm -it --init --name outsy-api --network outsy_default --env-file infra/.env -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 --read-only --cap-drop ALL --security-opt no-new-privileges outsy-api
```

The command above hands the **whole** `infra/.env` to the container, `POSTGRES_PASSWORD` included. The guarantee that the API does not receive `POSTGRES_PASSWORD` holds only for the `api` service of the compose file.

- **Two stages.** The build stage is the `golang` image with the same tag and digest as the CI; a step fails the build if its Go version is not the `go` line of `go.mod` (an image that is newer or older than the module). The final stage is `gcr.io/distroless/static-debian13:nonroot`, pinned by digest: no shell, no package manager, only the CA certificates, `/etc/passwd` and the binary. It runs as `USER 65532:65532` and the `ENTRYPOINT` is `["/api"]`, in exec form.
- **Flags.** `CGO_ENABLED=0` (static binary), `-trimpath` (no build paths in the binary), `-ldflags="-s -w"` (no symbol table or DWARF; panic stack traces and the module list that scanners read stay). No `# syntax` line: the BuildKit frontend that ships with Docker already supports `--mount=type=cache`, and that line would pull a frontend by tag from the internet at every build. The cache mounts are not layers.
- **No secrets, no `HEALTHCHECK`.** The image has no `ARG` or `ENV` of its own: `DATABASE_URL` and the rest arrive at run time. The healthcheck lives in the compose file, where its timings are tuned.
- **Reproducible build.** The flags above (static binary, no build paths, pinned builder and base images) are what make the binary depend only on the source and the pinned toolchain, not on the machine that builds it. The image has no shell.

### Healthcheck mode

`api -healthcheck` asks the server of the same container for `GET /healthz`, exits 0 on a direct `200` and 1 on anything else (other status, connection refused, 2 s timeout, invalid config), with one line on stderr. It exists because the image has no shell, `curl` or `wget`.

- It reads the same environment as the server (`API_ADDR`, and the `DATABASE_URL` that `loadConfig` always requires), so it must run in the container of the API: `docker exec outsy-api /api -healthcheck`. A wildcard `API_ADDR` (`0.0.0.0`, `::` or no host) is dialled as `127.0.0.1`.
- The address and the path are fixed: no URL argument, redirects are not followed, no proxy. It never touches the database, and the error line never repeats `DATABASE_URL`.
- Any other argument is a usage error: exit code 2, and the server does not start.
- It uses `/healthz` (liveness), not `/readyz`: with the database down the API must stay "healthy" and not be restarted.

```powershell
docker exec outsy-api /api -healthcheck; $LASTEXITCODE   # 0
docker run --rm outsy-api -nope; $LASTEXITCODE           # 2, and no "api listening"
```

### Log level of `/healthz`

The access line of `GET /healthz` (and `HEAD`) that answers `200` is written at `debug`, so a healthcheck every few seconds does not fill the log. Everything else stays at `info`: `/readyz`, errors, a `/healthz` that is not `200` and a panic. Set `LOG_LEVEL=debug` to see the healthcheck again. The line has the same fields as always (`method`, `route`, `status`, `duration`).

### Port 8080

The `docker run` commands above and the `api` service of the compose file all publish `127.0.0.1:8080`: only one can run. Stop one before starting the other (`docker rm -f outsy-api`, or `docker compose -f infra/docker-compose.yml stop api`), or Docker fails with "port is already allocated".

## Searching places

`POST /places/search` returns the places within `radius_m` metres of a point, nearest first. The contract (fields, limits and errors) is in [`api/openapi.yaml`](../api/openapi.yaml); the decisions are ADR 0004 (the location goes in the body of a POST, never in the URL) and ADR 0005 (the error format).

```json
{ "lat": 41.5503, "lon": -8.4270, "radius_m": 5000, "limit": 20 }
```

`lat`, `lon` and `radius_m` (an integer, in **metres**, 1 to 100000) are required; `limit` (1 to 50, 20 by default) is optional (`null` counts as omitted), and an explicit `0` is an error. Unknown fields are rejected and the body can have 1 KiB at most. The answer is `{"places":[{"id","name","lat","lon","distance_m"}]}` (`[]` when there is nothing) and it never repeats the point you sent.

Errors are `{"code":"...","message":"..."}` with one fixed message per code, and never carry a value from the request:

| Status | `code` | When |
|---|---|---|
| 400 | `invalid_body` | not JSON, empty, trailing data, unknown field, wrong type (`"41.5"` as text, `5000.5`), `lat`, `lon` or `radius_m` missing or `null` |
| 413 | `body_too_large` | more than 1 KiB |
| 415 | `unsupported_media_type` | `Content-Type` is not `application/json` |
| 422 | `invalid_coordinates`, `invalid_radius`, `invalid_limit` | well formed, but out of the limits |
| 500 | `internal` | database error, timeout or panic |

Try it with the API running (see "API with the database") and the seed loaded (see "Development data"). The JSON goes through a pipe because the quotes of an inline JSON are mangled by PowerShell when it calls a program; `'@-'` is quoted because a bare `@` is splatting in PowerShell.

```powershell
$U = "http://127.0.0.1:8080/places/search"
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 200, "[dev] Braga 1 km N" first, distance_m about 1000
'{"lat":91,"lon":-8.4270,"radius_m":5000}'      | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 422 invalid_coordinates
'{"lat":41.5503,"lon":-8.4270}'                 | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 400 invalid_body (radius_m missing)
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: text/plain" --data-binary '@-' $U            # 415
```

**Privacy.** The point may be where the user is, so it is in no URL, log line, error or metric. The only log line of a request is the access line (`method`, `route`, `status`, `duration`: never the URL, the body or the address). A database failure adds one ERROR line with the `route` and a `kind` (the SQLSTATE, `timeout` or `other`) and nothing else: no error text, because a driver message could hold the query parameters. pgx has no tracer here and none that logs arguments may be added. After any change, check it: send a search and look for the coordinates in the log (`docker logs outsy-api 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427"` must print nothing).

## Development data

[`db/seeds/dev_places.sql`](../db/seeds/dev_places.sql) fills `places` with synthetic data, so the radius query, the endpoint and the map have something to show before the OSM import (issue #6) exists. It is for local development only, never for production.

- **2607 rows**, all named `[dev] ...`: 6 named places (`[dev] Braga 1 km N`, `[dev] Braga 4.5 km E`, `[dev] Braga 6 km N`, `[dev] Guimaraes`, `[dev] Porto`, `[dev] Lisboa`, at the same points as the integration tests) and a deterministic 51 x 51 grid (`[dev] grid 0000` to `[dev] grid 2600`, every 0.02 degrees, lon -8.90 to -7.90 and lat 41.00 to 42.00). No `random()`, no data copied from OpenStreetMap or from any real dataset.
- **Synthetic categories:** every row has a `category_slug`, so the map can show the six kinds. The six named places have one each, written by hand (`eat`, `cafe`, `nature`, `culture`, `stay`, `do`, in that order); the grid cycles with `k % 6` (`k` is the number in the name). The result is `eat` 435, `cafe` 435, `nature` 435, `culture` 434, `stay` 434, `do` 434. The other provenance columns (`source_key`, `sources`, `source_label`, ...) stay `NULL`: the `[dev]` rows come from no source.
- **Needs migration 00003** (the `category_slug` column). On an older schema the seed fails with `column "category_slug" of relation "places" does not exist` and changes nothing (it is one transaction). Order: `migrate up`, then the seed.
- **Not a migration:** goose and sqlc never read `db/seeds/`, and nothing runs it against a real database by itself (not the API, not `migrate`). The only automatic run is the `seedtest` integration test, which applies it to a throwaway PostGIS container (so CI runs it there too). Against your local database, only you, with the command below.
- **One transaction:** all of it happens or none of it.
- **Guard:** if `places` has any row whose name does not start with `[dev] ` or that has a `source_key` (a row with a source is never a `[dev]` row), the seed stops with `refusing to seed: places has rows that are not [dev] rows` and changes nothing. With `-v ON_ERROR_STOP=1` `psql` also exits with an error.
- **Idempotent:** it deletes the `[dev] ` rows and inserts them again, so running it twice gives the same 2607 rows (the ids change).
- **New migrations:** the new columns are nullable, so `migrate up` works with the seed loaded and the `[dev]` rows stay. After it, run the seed again to give them their categories (it deletes and re-inserts them). There is no need to delete the seed first.

With the stack up (`docker compose -f infra/docker-compose.yml up -d --wait`) and the migrations applied:

```powershell
# run (or run again)
Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1

# count: 2607
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*) FROM places WHERE name LIKE '[dev] %'"

# count by category: cafe 435, culture 434, do 434, eat 435, nature 435, stay 434 (no empty category)
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "SELECT category_slug, count(*) FROM places WHERE name LIKE '[dev] %' GROUP BY category_slug ORDER BY category_slug"

# delete only the [dev] rows (real rows stay)
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "DELETE FROM places WHERE name LIKE '[dev] %'"
```

`internal/seedtest` tests the file on a real PostGIS container: the count, the count by category, idempotence, the guard, the delete command and the radius query over the seed. That is why the integration command mounts `db/seeds/` too (the `-v ...\db\seeds:/src/db/seeds:ro` part above).

## Places taxonomy and validator

`internal/places` is pure Go (no database, no I/O, no logging). It is what the importer (#58) calls before `UpsertPlace`.

- **Six categories:** `eat`, `cafe`, `nature`, `culture`, `stay`, `do` (`places.Categories()`), the same slugs as the CHECK of migration 00003. `other` exists only as "not mapped" and is never importable.
- **Mapping as data:** [`internal/places/category_map.txt`](internal/places/category_map.txt), one `<label> <category>` per line, embedded in the binary. The path of a record (primary label, then its hierarchy) is walked from the most specific label to the most general; the first label found wins, nothing found is `other`. An explicit `other` entry stops the walk. Labels are `^[a-z0-9_]+$`. The three private-lodging labels (ADR 0008) can never be listed: the parser refuses them.
- **`places.Validate(candidate, options)`** returns a normalised `Place` (the fields of `db.UpsertPlaceParams`) or a `Reason`, the first rule that failed. A `Reason` is an enum with a stable name (`Reason.String()`, `places.Rejections()`), made for counters; it never holds a value of the record. The rules, in order: labels, private lodging (whole path), category, operating status (only `open`), confidence (missing is rejected; 0.7, or 0.5 for nature, from the #55 spike, in `category.go`), coordinates and bounding box (Braga, lon then lat; `places.DefaultBox()` returns a copy of the default box), name (a raw limit of 800 bytes first; then NFC, trimmed, spaces collapsed, control characters AND format characters (Unicode category Cf, which includes zero-width characters, the joiner and bidi overrides) removed, the Hangul fillers and the blank braille pattern treated as spaces; at least one letter or number must remain, so a name of only marks, punctuation, symbols or invisible characters is `empty_name`; at most 200 characters), `source_key` and `source_record_id` (`^[A-Za-z0-9._:-]{1,128}$`), `sources` (1 to 8 entries of `dataset`, `id`, `license`), external updated time (from 1900-01-01 UTC to 5 minutes ahead of the clock, both inclusive; a date in the future would freeze the row, because an older date never replaces a newer one). A bad website never rejects a record: it is dropped (the last host label must start with a letter, which refuses IP addresses in any notation; this is not an SSRF filter) (`WebsiteDropped`), and the URL is not stored today (decision D6 of plan 56).
- **Private lodging** is off by default. `Options.AllowPrivateLodging` only lifts this validator's check. The database CHECK looks at the PRIMARY label (`source_label`) only: with the opt-in, a record that has one of the three labels only in its hierarchy passes both Go and the database, and one with it as primary label is still refused by the database. A real opt-in needs a new migration and an update of ADR 0008 with the legal basis. A private-lodging record accepted this way never carries a website (`WebsiteDropped`).

```powershell
# unit tests (the "Windows with Smart App Control" command above runs them with the rest)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go test -count=1 -v ./internal/places

# a few seconds of fuzzing on the two normalisers (optional)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go test -run XXX -fuzz FuzzNormalizeURL -fuzztime 20s ./internal/places
```

`TestSQLConstraintsMatchGo` (build tag `integration`) reads `db/migrations/00003_places_provenance.sql` and fails if the categories, the private-lodging labels, the label pattern or the `sources` limits in Go differ from the CHECKs. It needs no database but needs the migrations folder, which only the integration command mounts, so the plain unit command does not run it.

## Updating Go

Dependabot does not update these, so change them by hand, in one PR:

1. The `go` line in `go.mod`.
2. The image tag and digest in `.github/workflows/ci.yml` (two jobs: `go` and `govulncheck`), in this README, in `CLAUDE.md` and in the `FROM golang` line of `backend/Dockerfile` (the build there fails if its Go is not the `go` line of `go.mod`; the distroless line of that file is not Go: refresh its digest with `docker buildx imagetools inspect gcr.io/distroless/static-debian13:nonroot`). Get the digest with `docker buildx imagetools inspect golang:<version>` and use the top `Digest:` line (the multi-arch index, not a per-platform one).
3. Not Go, but also manual: the gitleaks version and digest in `.github/workflows/ci.yml` and `CLAUDE.md`, and the sqlc version and digest in this README (`$SQLC`) and in `CLAUDE.md`. Get the sqlc digest the same way: `docker buildx imagetools inspect sqlc/sqlc:<version>`. After a sqlc update run `generate` again and commit the result.
4. Check the `govulncheck` version, even with no Go update: `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`. Dependabot is configured to propose it, but that is not proven yet.

A red `govulncheck` job caused by a standard library vulnerability is the signal to do this. If the vulnerability comes from a module, update the module instead.

CI runs the workflow file of the PR itself, so a PR can weaken its own checks. Review by hand anything that touches `.github/`, `.gitleaks.toml`, `.gitleaksignore` or the `tool` and `replace` lines of `go.mod` (and any `gitleaks:allow` comment).
