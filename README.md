# Outsy

Plan your free time: weekends, bridges and trips.

**Status:** Phase 0, foundations. Not usable yet. In pull request (issue #4): SQL migrations, the `places` table with a spatial index, the pgx connection pool, `/readyz` (checks the database) and the first radius query. Next: places data and the map.

## What it is

Other apps ask *"where are you going?"*. Outsy asks *"when are you free, how far will you go and how much do you want to spend?"* and returns concrete plans, from a Saturday afternoon 30 minutes from home to a week off somewhere between January and May.

One engine, three zoom levels:

| Zoom | Question | Example |
|---|---|---|
| **Weekend** (MVP) | "What do I do this Saturday near me?" | "3 plans under 40 min from Braga, sunny morning, rain in the afternoon" |
| **Bridges** | "How do I make the most of public holidays?" | "4 long weekends until May; take 3 days off and get 11 days in a row" |
| **Trips** | "When and where is best for me?" | "January to May, under €600, warm: the best window is 14–18 April" |

Built for Portugal first: PT-PT, municipal holidays, river beaches, PR/GR hiking trails.

## Roadmap

| Phase | Scope | Exit criteria |
|---|---|---|
| **0: Foundations** | Repo, Docker Compose, CI with security, threat model, visual direction, OSM import for the North | `docker compose up` runs everything; green CI; map with real places |
| **1: Weekend MVP** | Taste profile, places and events, weather, plans with a rainy-day plan B, route map, sharing, offline "pocket mode" | Used on 6 of 8 weekends; a plan in < 5 s; no open high-severity audit findings |
| **2: Bridges and groups** | Holiday bridges, group voting | A real bridge planned with friends through the app |
| **3: Trips by window** | Best time and place for a trip | A real trip planned and taken with the app |

## Architecture

```mermaid
flowchart LR
    W["Nuxt PWA<br/>desktop + mobile"] -->|"HTTPS + OpenAPI"| API["Go API"]
    W --> T["PMTiles<br/>map of Portugal"]
    API --> DB[("PostgreSQL + PostGIS")]
    API --> V["Valhalla<br/>routes and isochrones"]
    API -->|"internal network"| AI["Python AI<br/>FastAPI"]
    AI --> LLM["Claude API"]
    WK["Go workers<br/>River"] --> DB
    WK --> SRC["Open data<br/>OSM, Open-Meteo, event listings"]
```

| Part | Technology |
|---|---|
| Web (desktop + mobile) | Nuxt, TypeScript, Tailwind v4, PWA, MapLibre GL JS + PMTiles |
| API and workers | Go, pgx + sqlc, River |
| Database | PostgreSQL + PostGIS |
| AI | Python, FastAPI, Pydantic, Claude API (no database access) |
| Routing | Valhalla |
| Local / CI | Docker Compose / GitHub Actions |

## Repository layout

```
apps/web/        Nuxt PWA
backend/         Go module (cmd/api, cmd/worker, internal/)
services/ai/     Python AI service
db/migrations/   versioned SQL
api/             openapi.yaml, the web ↔ API contract
infra/           Docker Compose, Caddy, Valhalla, tiles
docs/            product, guide, ADRs, security (in Portuguese)
```

## Getting started

Requires Docker (Docker Desktop on Windows/macOS). From the repo root:

```powershell
Copy-Item infra/.env.example infra/.env   # macOS/Linux: cp infra/.env.example infra/.env
# then in infra/.env set POSTGRES_PASSWORD and use the same password in DATABASE_URL
# (letters and digits only, no quotes: it goes inside a URL)
docker compose -f infra/docker-compose.yml up -d --wait
```

This starts PostgreSQL + PostGIS on `127.0.0.1:15432`. More commands in [`infra/README.md`](infra/README.md).

Apply the database migrations (a step of its own: the API never migrates on startup), then run the API (Go, version in [`backend/go.mod`](backend/go.mod)). The API needs `DATABASE_URL`; `/healthz` answers 200 even with the database down, and `/readyz` also checks the database. The exact commands (Go in Docker, which is also what Windows with Smart App Control needs) are in [`backend/README.md`](backend/README.md#migrations) and [API with the database](backend/README.md#api-with-the-database).

## How it's built

Outsy is built with [Claude Code](https://claude.com/claude-code) subagents, one per area (architect, backend, web, AI, infra/CI, code review, security review). Each agent only reads and writes what it needs: a Node hook ([`.claude/hooks/scope_guard.mjs`](.claude/hooks/scope_guard.mjs), rules in [`scopes.json`](.claude/hooks/scopes.json)) blocks everything else and fails closed. Agents are defined in [`.claude/agents/`](.claude/agents/) and the working rules in [`CLAUDE.md`](CLAUDE.md).

It's a guardrail, not a vault: it covers file tools and restricts shell commands, but shell access has known gaps (tracked in [#10](https://github.com/d4vops444/outsy/issues/10)). Every change still goes through plan → implementation → review, and a human pushes.

## Security

See [SECURITY.md](SECURITY.md). Please report vulnerabilities privately, never in a public issue.

## Contributing

Issues are welcome. Code contributions are not being accepted yet.

## License

[Functional Source License 1.1, Apache 2.0 future license](LICENSE) (FSL-1.1-ALv2): source-available. You can read, run and modify the code for any purpose except offering it to others as a competing commercial product or service; each version becomes Apache-2.0 two years after it is published. Why: [ADR 0001](docs/adr/0001-licenca-do-codigo.md).

---

## Resumo em português

O Outsy começa pelo teu tempo livre (quando estás livre, até onde vais e quanto queres gastar) e devolve planos concretos para o fim de semana, para as pontes e para as viagens, a começar por Portugal. Está na Fase 0 (fundações). A documentação de produto, o guia e as decisões (ADR) estão em português, em [`docs/`](docs/).
