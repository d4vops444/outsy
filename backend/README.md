# backend

Go module `github.com/d4vops444/outsy/backend`. It uses the standard library plus a few modules: [pgx](https://github.com/jackc/pgx) (PostgreSQL driver and pool), [goose](https://github.com/pressly/goose) (migrations), [sqlc](https://sqlc.dev) (generated query code, run from its own Docker image, not a Go dependency) and `golang.org/x/text` (Unicode NFC for place names; the standard library has no normaliser). `testcontainers-go` is used by the integration tests only. The module `golang.org/x/vuln` in `go.mod` belongs to the `govulncheck` tool and is not linked into the binaries.

Three binaries today:

- `cmd/api`: an HTTP API with `GET /healthz` (liveness), `GET /readyz` (readiness: pings the database), `POST /places/search` (places around a point) and `POST /reachable` (areas reachable in 15, 30 and 60 minutes, needs the optional Valhalla), structured logs with `log/slog` and graceful shutdown on Ctrl+C or SIGTERM. The contract is [`api/openapi.yaml`](../api/openapi.yaml). `api -healthcheck` is a second mode of the same binary, used as the container healthcheck (see "Container image").
- `cmd/migrate`: applies the SQL migrations of [`db/migrations/`](../db/migrations/) (`up`, `down`, `status`).
- `cmd/places-import`: loads a file of place records (NDJSON) into `places`, idempotently: see "Importing places".

`internal/db` holds the queries (`query.sql`, the generated Go next to it, and `places.go` with `PlacesNear`, the only way to run the radius query). `UpsertPlace` writes one place from a source (keyed by `source_key` + `source_record_id`, `ST_Point(lon, lat)`); the importer that calls it validates the input first (coordinates included), and the CHECKs of migration 00003 are the last line: six categories (no `other`), a complete source, `sources` as an array of 1 to 8 entries where every entry has exactly the keys `dataset`, `id` and `license`, each a text of 1 to 128 characters from `A-Za-z0-9._:/+-` (no space, brace, quote or comma, so a serialised record does not fit), and no `guest_house`, `holiday_rental_home` or `private_lodging` in `source_label` (ADR 0008). **Older data never wins:** an existing row is overwritten only when the new `external_updated_at` is NULL, the stored one is NULL, or new >= stored. When that guard blocks the update, `RETURNING` gives no row and `UpsertPlace` returns `pgx.ErrNoRows`: it means "ignored, the stored row is newer", the row is untouched, and the importer must treat it as a normal outcome (count it), not as a failure. A new NULL date still updates the other fields but keeps the stored date (`COALESCE`), so a date is never erased. A refused write (SQLSTATE 23514) also leaves the existing row as it was. `UpsertPlace` returns `{ID, Inserted}` (`Inserted` is `xmax = 0`: a figure for the import report, never used to decide anything). `UpsertPlaces` (`places_batch.go`) runs many of them in one `pgx.Batch`: a batch on the pool is one implicit transaction, so one refused row rolls the whole batch back and the importer retries that batch one row at a time. `internal/dbtest` is the test helper that starts PostGIS. `cmd/worker` (River) arrives with a later issue.

## Configuration

An empty value counts as unset. Invalid values stop the API before it opens a port, with every error listed, and exit code 1. The messages never repeat the value of `DATABASE_URL`, because it holds the password.

| Variable | Default | Valid values |
|---|---|---|
| `DATABASE_URL` | none, **required** (API and `migrate`) | PostgreSQL URL, `postgres://user:password@host:5432/db?sslmode=disable`. `sslmode=disable` is for local development only |
| `API_ADDR` | `127.0.0.1:8080` | `host:port`, port 0-65535 (`:8080` listens on all interfaces) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (any case) |
| `LOG_FORMAT` | `text` | `text`, `json` |
| `VALHALLA_URL` | none, **optional** | `http(s)://host[:port]` of Valhalla on the internal network (Compose sets `http://valhalla:8002`). No credentials, path or query. Without it `POST /reachable` answers 503 and the rest of the API works |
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

**Places inside a reachable area (`within`).** Add `"within": {"mode": "car" | "walk", "minutes": 15 | 30 | 60}` to keep only the places inside the area reachable from the point in that time (ADR 0009). The server computes the area (the same as `POST /reachable`, sharing its 4 slots); there is no field for a polygon. Without `within` nothing changes.

```json
{ "lat": 41.5503, "lon": -8.4270, "limit": 20, "within": { "mode": "walk", "minutes": 15 } }
```

- **The point** is the start of the area: it is rounded once to 4 decimals and must be in the north of Portugal and near a road or path (`invalid_coordinates`, `no_road_nearby`). Distances are measured from the rounded point. Without `within` the point is used as sent.
- **`radius_m`** becomes optional. If given, a place must be inside the area **and** within that radius. Without `within` it is still required.
- **Order:** nearest first **in a straight line** from the point, and `distance_m` is that distance. It is not travel time: a place can be close in a straight line and far by road.
- **Errors:** `invalid_minutes` (422, not 15, 30 or 60) and the ones of `/reachable` (`invalid_mode`, `no_road_nearby`, and `routing_unavailable` 503 with `Retry-After`). A search without `within` never needs Valhalla.
- **Cost:** about 0.7 s by car and 0.04 s on foot, almost all of it Valhalla; the query takes 10 to 40 ms and uses the index (`geom::geography &&` as the prefilter, `ST_Covers` on `geometry` as the exact test: 250 times faster than `ST_Covers` on `geography`, and the same places; see the ADR).

Try it with the API running (see "API with the database") and the seed loaded (see "Development data"). The JSON goes through a pipe because the quotes of an inline JSON are mangled by PowerShell when it calls a program; `'@-'` is quoted because a bare `@` is splatting in PowerShell.

```powershell
$U = "http://127.0.0.1:8080/places/search"
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 200, "[dev] Braga 1 km N" first, distance_m about 1000
'{"lat":91,"lon":-8.4270,"radius_m":5000}'      | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 422 invalid_coordinates
'{"lat":41.5503,"lon":-8.4270}'                 | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 400 invalid_body (radius_m missing)
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: text/plain" --data-binary '@-' $U            # 415
```

**Privacy.** The point may be where the user is, so it is in no URL, log line, error or metric. The only log line of a request is the access line (`method`, `route`, `status`, `duration`: never the URL, the body or the address). A database failure adds one ERROR line with the `route` and a `kind` (the SQLSTATE, `timeout` or `other`) and nothing else: no error text, because a driver message could hold the query parameters. pgx has no tracer here and none that logs arguments may be added. After any change, check it: send a search and look for the coordinates in the log (`docker logs outsy-api 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427"` must print nothing).

## Reachable areas

`POST /reachable` returns the areas that can be reached from a point in **15, 30 and 60 minutes**, by car or on foot, as GeoJSON MultiPolygons. Contract: [`api/openapi.yaml`](../api/openapi.yaml); decisions: [ADR 0009](../docs/adr/0009-rotas-e-isocronas-com-valhalla.md). It needs Valhalla and its tiles (optional, see [`infra/routing/README.md`](../infra/routing/README.md)).

```json
{ "lat": 41.5503, "lon": -8.4270, "mode": "walk" }
```

`lat`, `lon` and `mode` (`car` or `walk`) are required, unknown fields are rejected (the client cannot choose the minutes) and the body can have 1 KiB at most. The point is **rounded once to 4 decimals** and only that value is used; it has to be in the north of Portugal (a default box, to be confirmed in #75). The answer is `{"areas":[{"minutes":15,"geometry":{"type":"MultiPolygon","coordinates":[...]}}, ...]}`, ordered by minutes, with coordinates `[lon, lat]` rounded to 5 decimals. It never repeats the point.

| Status | `code` | When |
|---|---|---|
| 400, 413, 415 | `invalid_body`, `body_too_large`, `unsupported_media_type` | as in `/places/search`; also a missing `mode` or an unknown field such as `minutes` |
| 422 | `invalid_coordinates` | outside the box (checked after rounding) |
| 422 | `invalid_mode` | not `car` or `walk` |
| 422 | `no_road_nearby` | Valhalla's `/locate` finds no road (car) or path (walk) within 500 m (car) or 200 m (walk) of the point, for example at sea |
| 503 | `routing_unavailable` | `VALHALLA_URL` not set, Valhalla down, slow (10 s limit), answering something unexpected or too large (2 MiB), or 4 requests already running. Comes with `Retry-After` |

How it talks to Valhalla: two fixed paths (`/locate`, `/isochrone`), always a `POST` whose body the API builds from numbers, no redirects and no proxy from the environment. Valhalla's answer is checked strictly (exactly the contours 15, 30 and 60, valid coordinates, at most 100 000 points) and anything else is a 503. At most **4 requests run at once** and the fifth gets a 503 straight away (no queue): Valhalla does not stop a computation when the client leaves, so the limit has to be here.

**Privacy.** As in `/places/search`: no coordinate in a URL, log line or error. A failure logs one WARN line with the `route` and a `kind` (for example `busy`, `timeout`, `unreachable`, `status_<code>`, `bad_response`, `too_large`; `not_configured` is only logged at debug level) and nothing else, and the point where Valhalla snaps the start to is used and dropped. The tests send coordinates that cannot be mistaken and look for them in every response and log (`reachable_test.go`); they need no tiles because they use a fake Valhalla (`httptest`).

To try it for real, with the tiles built: `docker compose -f infra/docker-compose.yml --profile routing up -d --build --wait`, then (PowerShell, same quoting as above):

```powershell
$U = "http://127.0.0.1:8080/reachable"
'{"lat":41.5503,"lon":-8.4270,"mode":"car"}'  | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 200, 3 areas
'{"lat":41.5,"lon":-8.9,"mode":"car"}'        | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 422 no_road_nearby (sea)
'{"lat":41.5503,"lon":-8.4270,"mode":"bike"}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U      # 422 invalid_mode
```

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
- **`places.Validate(candidate, options)`** returns a normalised `Place` (the fields of `db.UpsertPlaceParams`) or a `Reason`, the first rule that failed. A `Reason` is an enum with a stable name (`Reason.String()`, `places.Rejections()`), made for counters; it never holds a value of the record. The rules, in order: labels, private lodging (whole path), category (unmapped, or a `lodging` label that is not on the stay allowlist, see below), operating status (only `open`), confidence (missing is rejected; 0.7, or 0.5 for nature, from the #55 spike, in `category.go`), coordinates and bounding box (Braga, lon then lat; `places.DefaultBox()` returns a copy of the default box), name (a raw limit of 800 bytes first; then NFC, trimmed, spaces collapsed, control characters AND format characters (Unicode category Cf, which includes zero-width characters, the joiner and bidi overrides) removed, the Hangul fillers and the blank braille pattern treated as spaces; at least one letter or number must remain, so a name of only marks, punctuation, symbols or invisible characters is `empty_name`; at most 200 characters), `source_key` and `source_record_id` (`^[A-Za-z0-9._:-]{1,128}$`), `sources` (1 to 8 entries of `dataset`, `id`, `license`; the first `dataset` must equal `source_key`, decision T5), external updated time (from 1900-01-01 UTC to 5 minutes ahead of the clock, both inclusive; a date in the future would freeze the row, because an older date never replaces a newer one). A bad website never rejects a record: it is dropped (the last host label must start with a letter, which refuses IP addresses in any notation; this is not an SSRF filter) (`WebsiteDropped`), and the URL is not stored today (decision D6 of plan 56).
- **Private lodging** is off by default. `Options.AllowPrivateLodging` only lifts this validator's check. The database CHECK looks at the PRIMARY label (`source_label`) only: with the opt-in, a record that has one of the three labels only in its hierarchy passes both Go and the database, and one with it as primary label is still refused by the database. A real opt-in needs a new migration and an update of ADR 0008 with the legal basis. A private-lodging record accepted this way never carries a website (`WebsiteDropped`).

- **Stay allowlist (decision T1 of review 0057).** `lodging` no longer maps to `stay` as a whole. Only `hotel`, `hostel`, `motel`, `resort` and `campground` map to `stay` (business lodging). Any other label under `lodging` (`bed_and_breakfast`, `cottage`, `cabin`, `lodge`, `inn`, and everything not listed) maps to the internal value `unlisted_stay`: `Validate` rejects the record with `ReasonUnlistedStayLabel` (`unlisted_stay_label`) and the importer counts it by its primary label, so the allowlist can be decided from real numbers. The labels that plan 56 (question 12) says may be private homes are left out on purpose, and `guest_house`, `holiday_rental_home` and `private_lodging` stay out at any position of the path. `TestStayAllowlist` pins the exact list: adding a label means changing that test in the same diff. Under the (dormant) private-lodging opt-in, a private label counts as `stay`.
- **One `source_key` per dataset (decision T5).** `Validate` rejects a record whose `source_key` differs from `sources[0].dataset` (`source_key_mismatch`). The key is what separates two origins in the table (the unique index is on `(source_key, source_record_id)`), so the first attribution entry must name the same dataset; further entries are extra attributions. No migration: the importer is the only writer, and this check is cheap, exact and tested; a database CHECK would only guard hand-written SQL, and the `sources` CHECK of 00003 already limits what a hand-written row can hold. The database side of B3 (charset of `source_key` and `source_record_id`) is still only in Go.

```powershell
# unit tests (the "Windows with Smart App Control" command above runs them with the rest)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go test -count=1 -v ./internal/places

# a few seconds of fuzzing on the two normalisers (optional)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go test -run XXX -fuzz FuzzNormalizeURL -fuzztime 20s ./internal/places
```

`TestSQLConstraintsMatchGo` (build tag `integration`) reads `db/migrations/00003_places_provenance.sql` and fails if the categories, the private-lodging labels, the label pattern or the `sources` limits in Go differ from the CHECKs. It needs no database but needs the migrations folder, which only the integration command mounts, so the plain unit command does not run it.

## Importing places

`cmd/places-import` reads a **local, already filtered** file of place records and writes them with `UpsertPlace`. The code is in `internal/places/importer`. The data file is never in git: the command refuses a file that sits inside a git working tree (a `.git` in its folder or in any parent), is not a regular file, or is larger than `-max-file-mib`. The check needs the `.git` folder to be visible, so it cannot see a repository from inside the Docker command below (the file is mounted at `/in`): there the protection is the `.gitignore` of `data/`. Do not put the file anywhere git tracks.

### Input format (the contract with the filtering script, issue #59)

NDJSON in UTF-8: one JSON object per line, LF or CRLF, blank lines ignored. The struct `importer.Record` is the schema, and decoding **rejects any key that is not in it** (also inside `sources`), so a raw record with a phone, an address or a website cannot slip in: there is no field for them (decision D6 of plan 56).

| Key | Type | Rule |
|---|---|---|
| `source_key` | string | `^[A-Za-z0-9._:-]{1,128}$`. One per dataset and version, **equal to `sources[0].dataset`** (T5) |
| `source_record_id` | string | same pattern. With `source_key` it is the identity of the row: importing it again updates the row |
| `name` | string | at most 800 raw bytes; normalised (NFC, trimmed, spaces collapsed, control and invisible characters removed); 1 to 200 characters with a letter or a number; must not start with `[dev] ` after that |
| `lon`, `lat` | number | WGS84 degrees, **longitude first**. Missing, NaN or outside the box (Braga: lon -8.79 to -8.07, lat 41.28 to 41.80) is rejected |
| `label` | string | the source's primary taxonomy label, `^[a-z0-9_]+$`, at most 64 bytes. Stored as `source_label` |
| `hierarchy` | array of string | the full taxonomy path, **general to specific** (the primary label may repeat at the end), at most 16 labels, same pattern. The category is the first mapped label walking from `label` up the hierarchy, so an unmapped primary label takes the category of its nearest mapped parent (an unmapped `label` under `geographic_entities` is `nature`) |
| `confidence` | number | 0 to 1, **required**. At least 0.7 (0.5 for nature) |
| `operating_status` | string | `open` is imported; `permanently_closed` and `temporarily_closed` are rejected and counted; anything else is `unknown_status` |
| `sources` | array of `{dataset, id, license}` | 1 to 8 entries, each value 1 to 128 characters of `A-Za-z0-9._:/+-` (license: an SPDX id). The first `dataset` equals `source_key`. Stored as given: **replaced**, not merged, on every import |
| `external_updated_at` | string, optional | RFC 3339, from 1900-01-01 UTC to 5 minutes ahead of the clock. Drives "older data never wins" |

```json
{"source_key":"dataset_a","source_record_id":"rec_1","name":"Cafe Central","lon":-8.42,"lat":41.55,"label":"coffee_shop","hierarchy":["food_and_drink","cafe","coffee_shop"],"confidence":0.9,"operating_status":"open","sources":[{"dataset":"dataset_a","id":"rec_1","license":"CC0-1.0"}],"external_updated_at":"2026-11-01T10:00:00Z"}
```

The filtering script (#59, `infra/places/build_places_file.py`, see `infra/places/README.md`) may already drop what it knows is excluded, but the importer repeats every check: a record it rejects is counted, never written.

### Running it

`-dry-run` validates and prints the report without a database (and without `DATABASE_URL`). A real run needs the stack up and the migrations applied; `DATABASE_URL` comes from the environment (`--env-file infra/.env`, as for `migrate`) and is never printed. `$GO` and `@M` are the variables defined in "Windows with Smart App Control" above; `$DATA` is the folder that holds your file.

```powershell
$DATA = "${PWD}\data\places"     # example: the folder with the filtered file, outside what git tracks

# 1. dry run: what would happen, nothing is written
docker run --rm --init -v "${DATA}:/in:ro" @M $GO sh -c "go build -o /tmp/pi ./cmd/places-import && exec /tmp/pi -file /in/places.ndjson -dry-run"

# 2. the real import (stack up, migrations applied); Ctrl+C stops it cleanly (build, then exec: the signal reaches the importer, as in the API command)
docker run --rm -it --init --network outsy_default --env-file infra/.env -v "${DATA}:/in:ro" @M $GO sh -c "go build -o /tmp/pi ./cmd/places-import && exec /tmp/pi -file /in/places.ndjson"
```

| Flag | Default | Meaning |
|---|---|---|
| `-file` | required | the NDJSON file |
| `-dry-run` | off | validate and report, write nothing |
| `-max-records` | 500000 | more non-blank lines than this stops the run (exit 1); the valid ones read before are written |
| `-max-file-mib` | 256 | a larger file is refused before reading |
| `-timeout` | 30m | limit for the whole run |
| `-batch-timeout` | 30s | limit for one batch (and for one row of a retried batch); also the server-side `statement_timeout` unless the URL sets one |

Fixed limits: 500 records per batch, 16 KiB per line (a longer line is skipped without reading it into memory and counted as `line_too_long`), 100 rows refused by the database before the run stops. The pool has 2 connections. The file is read as a stream: memory does not grow with the file.

Keep the file under `data/` (ignored by git): inside Docker the "inside a git tree" check cannot see the repository, so `.gitignore` is the only protection. `accepted` counts records that passed validation; after a Ctrl+C or a read error (exit 1) the pending batch (up to 499 records) was not written. For a remote database put `sslmode=require` (or stricter) in `DATABASE_URL`: the driver default is `prefer`, which falls back to plain text.

**Exit codes:** `0` the run finished (validation rejections alone still exit 0; read the report); `1` the run failed or was interrupted (limit hit, database down, Ctrl+C, bad file), with the report of what was done; `2` bad command line; `3` the run finished but the database refused some rows.

### The report

Counts only, printed to stdout also when the run fails: `lines`, `accepted`, `rejected`, `inserted`, `updated`, `ignored_older`, `db_error`; rejected by reason (with the first three line numbers of each reason, to find them in the file); accepted by category; the labels rejected under `lodging` because they are not on the stay allowlist (the numbers for the decision on `bed_and_breakfast`, `cottage`, ...; only the labels named in `countedUnlistedStay` are printed, any other goes to `_other_labels`, because the validator checks the shape of a label, not that it exists); the private-lodging labels rejected (ADR 0008); the database refusals by `<SQLSTATE> <constraint name>`. Rejection reasons: the `places.Reason` names (`invalid_label`, `private_lodging`, `unmapped_category`, `unlisted_stay_label`, `permanently_closed`, `temporarily_closed`, `unknown_status`, `missing_confidence`, `invalid_confidence`, `low_confidence`, `invalid_coordinates`, `outside_bbox`, `invalid_name`, `empty_name`, `name_too_long`, `invalid_source_key`, `invalid_source_record_id`, `invalid_sources`, `source_key_mismatch`, `invalid_updated_at`) plus the importer's own: `malformed_json`, `unknown_field`, `line_too_long`, `dev_name`.

**Nothing of a record is ever printed or put in an error:** no name, coordinate, id, line or driver message. Postgres writes the whole failing row into the `Detail` of a refused-row error; the importer reads only the SQLSTATE and the constraint name (both checked against a fixed pattern), and the tests use a sentinel name and coordinates to prove it. Before production the database should also run with `log_error_verbosity = terse` (M2 of review 0056), because the server log still gets the `DETAIL`.

### How it works, and its limits

- **Idempotent:** the key is `(source_key, source_record_id)`. A second run of the same file gives the same rows (same ids and values) and reports `inserted 0`, `updated N`. `ingested_at` is rewritten each time (it means "last time it came in"). The same key twice in one file: the second wins (counted as an update).
- **Batches:** each batch of 500 is one `pgx.Batch` on the pool, which Postgres runs as one implicit transaction. When the database refuses a row (SQLSTATE class 22 or 23: a CHECK, a bad value), the whole batch is rolled back and the importer **retries that batch one row at a time**: the good rows are written, each bad row is counted by SQLSTATE and constraint, and the run goes on. Any other error (connection lost, timeout, missing table, SQLSTATE of another class) is not about a row: the run stops with a fixed message and exit 1. A refused row costs 500 single statements, which is fine because refusals are rare (validation catches almost everything first).
- **Older data never wins:** `pgx.ErrNoRows` from `UpsertPlace` (the stored row is newer) is counted as `ignored_older`, not as an error. A record with no date updates the fields and keeps the stored date.
- **The `[dev]` rows are never touched:** a row is written only by its `(source_key, source_record_id)`, and the `[dev]` rows have no `source_key`; on top of that a record whose name starts with `[dev] ` is rejected as `dev_name`. The importer never deletes anything.
- **Known limit (M3 of review 0056):** a record that used to be imported and whose label is excluded now (for example it became `bed_and_breakfast`) is rejected, but the old row stays in the table; the importer deletes nothing. Clean-up is a separate, deliberate step.
- **`sources` is replaced, not merged:** the file is the truth about the attribution of a record. The first entry must name the `source_key`, so one dataset's import cannot take over another dataset's rows.
- **Needs migration 00003** and the six categories of the database; there is no migration for the importer.

```powershell
# the database after a real run (stack up). By category (only imported rows, not the [dev] ones):
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "SELECT category_slug, count(*) FROM places WHERE source_key IS NOT NULL GROUP BY 1 ORDER BY 1"

# the [dev] rows are untouched: the count (2607 if the seed is loaded) and a fingerprint; run it before and after, both lines must be equal
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*), md5(string_agg(id::text || name || ST_AsText(geom) || coalesce(category_slug, ''), '|' ORDER BY id)) FROM places WHERE name LIKE '[dev] %'"

# idempotent: run the import twice; the second report says inserted 0, and this fingerprint of the imported rows is the same before and after
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*), md5(string_agg(id::text || source_record_id || name || ST_AsText(geom) || category_slug || coalesce(external_updated_at::text, '') || sources::text, '|' ORDER BY id)) FROM places WHERE source_key IS NOT NULL"
```

`internal/places/importer` has unit tests with a fake `Store` (the logic runs without a database), a fuzz test on the whole reader and decoder (`go test -run XXX -fuzz FuzzRun -fuzztime 20s ./internal/places/importer`), and integration tests on a real PostGIS (build tag `integration`, the same command as above): the round trip of every field, idempotence, the age guard, the `[dev]` rows, values exactly on every limit (128-character keys, 8 sources, 200-character name, box corners), a refused row in a batch of 1201, and the command end to end (`cmd/places-import`).

## Updating Go

Dependabot does not update these, so change them by hand, in one PR:

1. The `go` line in `go.mod`.
2. The image tag and digest in `.github/workflows/ci.yml` (two jobs: `go` and `govulncheck`), in this README, in `CLAUDE.md` and in the `FROM golang` line of `backend/Dockerfile` (the build there fails if its Go is not the `go` line of `go.mod`; the distroless line of that file is not Go: refresh its digest with `docker buildx imagetools inspect gcr.io/distroless/static-debian13:nonroot`). Get the digest with `docker buildx imagetools inspect golang:<version>` and use the top `Digest:` line (the multi-arch index, not a per-platform one).
3. Not Go, but also manual: the gitleaks version and digest in `.github/workflows/ci.yml` and `CLAUDE.md`, and the sqlc version and digest in this README (`$SQLC`) and in `CLAUDE.md`. Get the sqlc digest the same way: `docker buildx imagetools inspect sqlc/sqlc:<version>`. After a sqlc update run `generate` again and commit the result.
4. Check the `govulncheck` version, even with no Go update: `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`. Dependabot is configured to propose it, but that is not proven yet.

A red `govulncheck` job caused by a standard library vulnerability is the signal to do this. If the vulnerability comes from a module, update the module instead.

CI runs the workflow file of the PR itself, so a PR can weaken its own checks. Review by hand anything that touches `.github/`, `.gitleaks.toml`, `.gitleaksignore` or the `tool` and `replace` lines of `go.mod` (and any `gitleaks:allow` comment).
