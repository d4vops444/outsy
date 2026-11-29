# infra

Local stack with Docker Compose. Today it starts one service:

- `db`: PostgreSQL 18 + PostGIS 3.6 (`postgis/postgis`, pinned by digest), on `127.0.0.1:15432`, with data in the named volume `outsy_pgdata`. The image is published for `linux/amd64` only: on Apple Silicon or ARM servers it runs under emulation (slower).

Caddy, Valhalla (routing) and map tiles come in later issues.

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
docker compose -f infra/docker-compose.yml up -d --wait     # start and wait until healthy
docker compose -f infra/docker-compose.yml ps               # status
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy   # SQL shell
docker compose -f infra/docker-compose.yml down             # stop; data is kept
docker compose -f infra/docker-compose.yml down -v          # stop AND DELETE ALL DATA
```

> **Warning:** `down -v` deletes the `outsy_pgdata` volume, so the whole database is lost. Use plain `down` to stop.

If port 15432 is taken, set `POSTGRES_HOST_PORT` in `infra/.env`.

Decisions behind this setup: [docs/plans/2-docker-compose-postgis.md](../docs/plans/2-docker-compose-postgis.md).
