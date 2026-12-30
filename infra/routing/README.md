# Routing (Valhalla)

Reachable areas ("where can I get in 15, 30 and 60 minutes") are computed by [Valhalla](https://github.com/valhalla/valhalla), self-hosted, from OpenStreetMap roads. The reasons, the licence notes and the measurements are in [ADR 0009](../../docs/adr/0009-rotas-e-isocronas-com-valhalla.md). The `POST /reachable` endpoint that uses it is in the API (issue #79, [`backend/README.md`](../../backend/README.md)); this folder is only the data and the service.

**It is optional.** `up -d --build --wait` (see [`infra/README.md`](../README.md)) never starts it and never needs the tiles. Valhalla only runs when you ask for the `routing` profile.

| File | What it is |
|---|---|
| `build-tiles.ps1` | Builds the tiles into the Docker volume `valhalla-tiles` (run from PowerShell) |
| `build-in-container.sh` | What runs inside the build container (checksum, config, tiles, final check) |
| `valhalla.json` | The config the service runs with. Written by the build, reviewed in git. Paths and limits only |
| `sources.local.example` | Copy to `sources.local` (git-ignored) and fill in the download URL and the extract's SHA-256. Neither is ever committed |
| `check-logs.ps1`, `check-logs.sh` | Prove the service's log holds no coordinates. Run after every image bump (see "What to know") |

The Valhalla image (version and digest) is written in one place only: the `valhalla` service in [`docker-compose.yml`](../docker-compose.yml). The scripts here read it from there, and Dependabot updates it there.

## 1. Prepare the tiles (once, about 4 minutes)

The extract of Portugal (about 412 MiB) is not in git (`/data/` is ignored). From the repo root, in PowerShell:

```powershell
Copy-Item infra/routing/sources.local.example infra/routing/sources.local
notepad infra/routing/sources.local    # PBF_URL = the real URL of the dated extract
New-Item -ItemType Directory -Force data/routing | Out-Null
$url = (Select-String -Path infra/routing/sources.local -Pattern '^PBF_URL=').Line.Substring(8)
Invoke-WebRequest -Uri $url -OutFile data/routing/portugal-261228.osm.pbf
```

Now pin the file you decided to trust. Compute its SHA-256 and print it:

```powershell
(Get-FileHash data/routing/portugal-261228.osm.pbf -Algorithm SHA256).Hash.ToLower()
```

Before you copy it anywhere, compare the file with the checksum the download site publishes (it may publish a different kind, such as MD5: compute that one too and compare). Then paste the SHA-256 after `PBF_SHA256=` in `infra/routing/sources.local`. **The build refuses to run while it is empty or when the file does not match it**, so a truncated or swapped download is caught. The hash is pinned by you, in a file the script does not write: a hash the script computed from the file itself would prove nothing. Repeat this with every new download. Then build:

```powershell
.\infra\routing\build-tiles.ps1
```

If the extract has another name, pass it: `.\infra\routing\build-tiles.ps1 -PbfName 'other-name.osm.pbf'`. `-Volume` only accepts names that start with `valhalla-tiles` (the build empties the volume it is given, so a typo must not reach another one).

The build container has no network, no capabilities, a read-only root filesystem, 5 GB of memory (`-Memory`) and 4 CPUs (`-Threads`). It ends with a real check: 15, 30 and 60 minutes by car from Braga must come back as three nested areas, or the script fails. **Exit code 137 means the container was killed, most likely out of memory: do not just retry, raise `-Memory` or lower `-Threads`.** It prints `CHECK OK` when it works.

It **replaces everything in the volume**. Stop the service first (below) if it is running.

## 2. Start, check, stop

```powershell
docker compose -f infra/docker-compose.yml --profile routing up -d --wait valhalla   # start, wait until healthy
docker compose -f infra/docker-compose.yml --profile routing ps valhalla              # STATUS must say (healthy)
docker compose -f infra/docker-compose.yml --profile routing stop valhalla            # stop
```

`healthy` means the tiles are loaded and readable (the check asks for the road nearest to a point in Braga), not just that the process is up. Without the tiles the service starts but never becomes healthy.

Try it from inside the service (nothing on Windows can reach it, on purpose):

```powershell
docker compose -f infra/docker-compose.yml --profile routing exec valhalla curl -s http://127.0.0.1:8002/status
```

## What to know

- **Who can reach it.** Only containers on the `routing` network (`outsy_routing`). It is `internal`: Valhalla has no way out to the internet, and no port is published. Only the API (since #79, with `VALHALLA_URL=http://valhalla:8002`) and Valhalla are attached to it. `db` and the web dev container are only on `outsy_default`, so they cannot reach Valhalla.
- **The volume belongs to the build script, not to Compose** (`external: true`). `down` never deletes it, and `down -v` does not either. If it does not exist, Compose only complains when you ask for the `routing` profile.
- **Logs have no coordinates.** Valhalla logs the request line (`POST /isochrone`), the status and the size, never the body. That is why every request to it is a `POST`: a `GET` with the query in the URL would put the coordinates in the log. **There is no log-level setting to pin** (in 3.9.3 a `logging.level` key is silently ignored, even a made-up value), so what it logs can change with the image. **After every image bump, run `.\infra\routing\check-logs.ps1`** (service running): it sends requests with unmistakable coordinates and fails if any shows up in the log, or if it saw fewer than 5 request lines (then it looked in the wrong place and proves nothing).
- **Stopping takes about 3.5 s and ends with exit code 137** (Valhalla ends its own workers with SIGKILL). It is read-only, so nothing is lost. Do not read it as a crash.
- **The extract gets old.** Updating is a new download, a new `PBF_SHA256`, and a new build, by hand for now (#30 automates it).
- **Licence.** Roads: © OpenStreetMap contributors (ODbL). The tiles are a derived database and are never distributed; the credit stays visible in the map's credits.

## Measured (this PC: 8 CPUs, 16 GB RAM, 8 GB for Docker)

| What | Value |
|---|---|
| Extract (Portugal, 28 Dec 2026) | 432 192 094 bytes |
| Build, total | 142 to 185 s over two runs (admin database 16 to 18 s, tiles 119 to 159 s, tar 1 s) |
| Build, peak RAM (biggest process) | 4094 to 4095 MiB, with a 5 GB limit |
| Volume | 560 MiB `tiles.tar` + 8 MiB `admin.sqlite` |
| Service, idle to busy | about 100 MiB at start, 538 MiB after a 60-minute car isochrone, 1125 MiB with four at once (`mem_limit` 1536m) |
| Becomes healthy | 7 s |
| 60-minute car isochrone, 3 contours | median 0.67 s Braga, 0.78 s Porto, 0.17 s Bragança; about 1.0 s each with four at once |
| 60-minute walking isochrone | about 0.02 s |
| Four 60-minute car isochrones at once, by CPU limit | 1 CPU: 4.8 s each; 2 CPUs: 2.1 s; 4 CPUs: 1.1 s. A single request takes 0.75 to 0.81 s whatever the limit. The service is capped at `cpus: 4` |

## Resumo em português

O Valhalla calcula as áreas alcançáveis (15, 30 e 60 min) com as estradas do OpenStreetMap. É **opcional**: o `up -d --build --wait` normal não o arranca nem precisa dos tiles. Para o usar: descarregar o extrato (o URL e o SHA-256 ficam em `sources.local`, fora do git; sem o hash o build não corre), correr `.\infra\routing\build-tiles.ps1` (cerca de 4 minutos, pico de 4 GB de RAM) e ligar com `--profile routing`. Fica `healthy` só se os tiles carregarem. Do Windows não se chega lá: não tem porta publicada e está numa rede interna, a que só a API se vai juntar (#79). Um código de saída 137 no build quer dizer falta de memória: não repitas às cegas.
