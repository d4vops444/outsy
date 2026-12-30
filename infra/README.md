# infra

Local stack with Docker Compose. Today it starts two services:

- `db`: PostgreSQL 18 + PostGIS 3.6 (`postgis/postgis`, pinned by digest), on `127.0.0.1:15432`, with data in the named volume `outsy_pgdata`. The image is published for `linux/amd64` only: on Apple Silicon or ARM servers it runs under emulation (slower).
- `api`: the Go API, built from [`backend/Dockerfile`](../backend/Dockerfile) (image `outsy-api`, never pulled from a registry), on `127.0.0.1:8080`. It starts only after `db` is healthy. It runs as a non-root user with a read-only filesystem, no capabilities and no shell, limited to 256 MB and 256 processes (dev limits, not measured for production). Its healthcheck is the binary itself (`/api -healthcheck`, which calls `/healthz`), so `up --wait` means "the API is alive"; it does not prove the database connection (use `/readyz`, below). Decisions: [ADR 0006](../docs/adr/0006-imagem-e-healthcheck-dos-servicos-go.md).

Valhalla (routing) is a third, **optional** service: it only starts with `--profile routing` and needs tiles you build once. Everything about it is in [`routing/README.md`](routing/README.md). The API joins its internal `routing` network and calls it for `POST /reachable`; without Valhalla only that endpoint answers 503. Caddy and map tiles come in later issues.

## First time

Requires Docker Desktop (WSL2 engine, Linux containers). From the repo root, in PowerShell:

```powershell
Copy-Item infra/.env.example infra/.env
notepad infra/.env        # set POSTGRES_PASSWORD (a throwaway one, not a password you use elsewhere)
```

`infra/.env` is git-ignored. Use `Copy-Item`, not `echo ... > infra/.env`: Windows PowerShell 5.1 writes UTF-16 and Compose cannot read it. Without `POSTGRES_PASSWORD`, Compose refuses to start and tells you why.

`POSTGRES_USER`, `POSTGRES_DB` and `POSTGRES_PASSWORD` only apply when the volume is created. Changed them later? Run `down -v` and start again. `POSTGRES_HOST_PORT` is read by Compose only: a plain `up -d` picks it up.

## Commands

All from the repo root:

```powershell
docker compose -f infra/docker-compose.yml up -d --build --wait   # build the API, start, wait until healthy
docker compose -f infra/docker-compose.yml ps               # status
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy   # SQL shell
docker compose -f infra/docker-compose.yml down             # stop; data is kept
docker compose -f infra/docker-compose.yml down -v          # stop AND DELETE ALL DATA
```

> **Warning:** `down -v` deletes the `outsy_pgdata` volume, so the whole database is lost. Use plain `down` to stop.

If port 15432 is taken, set `POSTGRES_HOST_PORT` in `infra/.env`.

### Order: stack, migrations, seed, check

```powershell
# 1. stack (the first up compiles the API: allow a minute or two and an internet connection for the Go modules; later builds reuse the cache)
docker compose -f infra/docker-compose.yml up -d --build --wait

# 2. migrations (a step of its own; the API never migrates). Command in backend/README.md, "Migrations"

# 3. development data (optional, local only). Command in backend/README.md, "Development data"

# 4. check
curl.exe -i http://127.0.0.1:8080/healthz    # 200 {"status":"ok"}, even with the database down
curl.exe -i http://127.0.0.1:8080/readyz     # 200 if the database answers, 503 if not
```

- **Always `--build`.** Without it Compose reuses the image that already exists, and the API keeps running the old code with no warning. With the build cache a rebuild after a small change takes seconds.
- Until the migrations are applied, `/healthz` and `/readyz` answer 200 but `POST /places/search` fails (the table does not exist).
- On Windows PowerShell use `curl.exe`, not `curl`.

### API logs

```powershell
docker compose -f infra/docker-compose.yml logs -f api      # follow (Ctrl+C leaves the API running)
docker compose -f infra/docker-compose.yml logs --tail 50 api
```

Logs are JSON, one object per line. The `GET /healthz` lines are written at `debug`, so the healthcheck does not fill the log; add `LOG_LEVEL: debug` to the `environment` of the `api` service (and `up -d` again) to see them. `docker compose logs` never shows the database password, but never paste the output of `docker compose config` anywhere: it prints the passwords it interpolates. The same password also shows up in `docker inspect` of the `api` container, in its environment variables (`DATABASE_URL`). This is accepted in dev (whoever can reach Docker is effectively root already) and moves to files in production (#30).

### Port 8080

The `api` service and the `docker run` commands of [`backend/README.md`](../backend/README.md) publish the same `127.0.0.1:8080`: only one can run. Before using a `docker run` command, free the port with `docker compose -f infra/docker-compose.yml stop api` (and `docker rm -f outsy-api` if the container of the README is the one in the way). Otherwise Docker fails with "port is already allocated".

### Stop

```powershell
docker compose -f infra/docker-compose.yml stop api    # only the API
docker compose -f infra/docker-compose.yml down        # everything; data is kept
```

The API finishes its graceful shutdown before Docker's 10 s deadline.

Decisions behind this setup: [docs/plans/2-docker-compose-postgis.md](../docs/plans/2-docker-compose-postgis.md).
