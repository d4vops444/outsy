# infra/tiles

Local map data for the 3D map (issue #43, plan `docs/plans/7-web-mapa-3d.md`): two PMTiles files for the Braga area, built by one PowerShell script that runs everything in Docker.

| File | What | Source key |
|---|---|---|
| `data/tiles/basemap.pmtiles` | Vector basemap (roads, water, land use, places, POIs, buildings layer; how many buildings carry a height is measured by the spike below), z0-15 | `T1` |
| `data/tiles/terrain.pmtiles` | Terrain elevation tiles (raster), z0-15: main file z0-12 merged with one regional file z13-15 | `E1` |

`data/` and `*.pmtiles` are git-ignored: the files are rebuilt locally, never committed.

## Requirements

- Docker Desktop (Linux containers) and Windows PowerShell 5.1 or later. Nothing else is installed on the host.
- About 0.7 GB for the two files, plus about 1.4 GB of temporary space while the terrain pieces are merged (`data/tiles/tmp/`, deleted at the end).

## Configure the sources

The source addresses and the tool image are **not in git, on purpose** (project choice). They live in `infra/tiles/sources.local`, which is git-ignored (so are `sources.local.*` copies, except the `.example`). Copy the example and fill in the real values:

```powershell
Copy-Item infra/tiles/sources.local.example infra/tiles/sources.local
notepad infra/tiles/sources.local
```

```
T1_URL=https://example.invalid/basemap/YYYYMMDD.pmtiles
E1_URL=https://example.invalid/terrain/main.pmtiles
E1_BASE_URL=https://example.invalid/terrain
E1_MANIFEST_URL=https://example.invalid/terrain/manifest.json
E1_REGIONAL_NAME=regional-file-name
PMTILES_IMAGE=<registry>/<name>:<tag>@sha256:<digest>
```

- `T1_URL`: one dated build of the basemap (the date is in the file name).
- `E1_URL`: the main terrain file (z0-12). `E1_BASE_URL`: the folder that holds the regional files (z13+).
- `E1_MANIFEST_URL`: the manifest that lists the regional files (it is only read, to check the zoom range and the coverage; it never decides what is downloaded). It must be on the same host as `E1_BASE_URL`, and redirects are refused.
- `E1_REGIONAL_NAME`: the plain file name (no folder, no `.pmtiles`) of the one regional file that covers the bbox.
- `PMTILES_IMAGE`: the tool image, pinned by digest.
- Plain `KEY=value` lines, no quotes. Every value is validated before Docker is called (six keys are required): `https://` addresses without spaces, quotes, query or fragment (so signed URLs are refused on purpose), and an image pinned by `@sha256:` in lowercase.
- Every output line and every error message is masked: a value, the host names and the image name derived from it are shown as `T1_URL`, `<host>`, `<image>`... Even so, read what you paste into a chat or an issue.

> Before any public deploy the tile supplier must be decided and named (plan, section 2.5). Until then these files are for local development only.

## Build the tiles

From the repo root, in PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File infra/tiles/fetch-tiles.ps1
```

What it does, in order:

1. Validates `sources.local` and checks that `docker` is there.
2. Basemap: `extract` with `--dry-run` first (refused above `-MaxDownloadMB`, default 2048), then the real `extract` for the bbox, z0-15, into `data/tiles/tmp/`.
3. Terrain: reads the manifest (version and the regional file's zoom range; it only checks, it never decides what is downloaded), then dry-run and `extract` of the main file (z0-12) and of one regional file (z13-15) for the same bbox, then `merge`. The two pieces are disjoint (z0-12 and z13-15), which `merge` requires; the script refuses a regional file whose zoom range overlaps.
4. Each new file is checked **before** it is moved into `data/tiles`: tile type (`mvt` / `webp`), zoom 0-15, bounds equal to the bbox (tolerance 0.02 degrees) and a plausible size. A file that fails is never put in place.
5. Records the SHA-256 in `data/tiles/SHA256SUMS`, prints a header summary, and deletes `data/tiles/tmp/` (also leftovers of a dead run).

Every container is throwaway: read-only root filesystem, no capabilities, `no-new-privileges`, user `nobody`, 2 GB memory, 256 processes, `--init`, a 30-minute timeout, and only the folder it needs mounted. `show` and `merge` run with **no network**; only `extract` has network.

- **Idempotent.** A file that already exists is not rebuilt: its SHA-256 is compared with `SHA256SUMS`. If it does not match, or is not listed, the script stops with an error and overwrites nothing. That path checks the checksum only, **not the bbox or the zoom range**: after changing them, run with `-Force` (rebuilds both). A forced rebuild builds in `tmp/` and only replaces the old file when the new one passed the checks.
- **Time.** 1 to 5 minutes, mostly the 0.65 GB terrain download (it depends on the connection); a run that only skips takes about 3 s.
- **Download size.** About 46 MB (basemap), 15 MB (terrain main) and 0.65 GB (terrain regional).
- `-SourcesFile`, `-MaxDownloadMB`, `-TimeoutMinutes` and `-OutDir` are optional parameters (the last is for tests).

## Current extract

| Item | Value |
|---|---|
| bbox (minLon,minLat,maxLon,maxLat) | `-8.79,41.28,-8.07,41.80`: about 30 km around the Se de Braga. The north edge is 41.80 so that the box stays inside Portugal (tiles are kept whole at the edge): in the basemap data the border comes down to about 41.81 in the Geres area, at the north-east corner of the box (lon about -8.13 to -8.09), and no border line crosses the box at 41.80 |
| basemap zoom | 0-15, build date 2026-12-13, header `osmosisreplicationtime` 2026-12-13T04:00:00Z |
| terrain zoom | 0-15 (main file z0-12, regional z13-15), manifest `version` 0.0.13 |
| basemap tiles | 5811 addressed, 5749 entries |
| terrain tiles | 5720 addressed, 5681 entries |

Checksums of **our** files (the upstream builds are replaced regularly, so this is what identifies the data). A rebuild from the same upstream builds gave exactly the same checksums:

| File | Size (bytes) | SHA-256 |
|---|---|---|
| `data/tiles/basemap.pmtiles` | 46 387 523 (44.2 MiB) | `d770eafed24797b5e8b19993c39fcc6cbd0e6b16779c8799ee6861bf35bed841` |
| `data/tiles/terrain.pmtiles` | 667 515 385 (636.6 MiB) | `2a39c5d5fe71f26db6cd310bd3cf307c595486a97b96a5699811131b6b3d5728` |

Verify (from the repo root):

```powershell
Get-FileHash -Algorithm SHA256 data/tiles/basemap.pmtiles, data/tiles/terrain.pmtiles | Format-Table Hash, Path
```

or, in Git Bash / Linux / macOS: `cd data/tiles && sha256sum -c SHA256SUMS`.

## Header facts (checked on the results)

- `basemap.pmtiles`: vector tiles, clustered, layers `boundaries`, `buildings` (z11-15), `earth`, `landcover`, `landuse`, `places`, `pois`, `roads`, `water`. The `attribution` field is kept by the extract and credits the OpenStreetMap contributors.
- `terrain.pmtiles`: WebP tiles, clustered. The `attribution` field survives the merge, but it credits only the company that produces the tiles, **not the elevation data sources**.

## Data attributions

- Basemap: **OpenStreetMap contributors (ODbL).**
- Terrain: the terrain is made of several national and European elevation datasets, whose licences require credit. The `attribution` field of the file only credits the tile producer, so the app must show the full list itself. The complete table (source, producer text, licence) is in the **local** file `infra/tiles/attribution.local.md` (git-ignored, not versioned). **That whole table has to appear in the public map before the public deploy (#30).**

## Change or widen the area

1. Edit the bbox, the plausible size ranges and the zoom limits at the top of `fetch-tiles.ps1`, and `E1_REGIONAL_NAME` in `sources.local` if another regional file is needed. For another area, look in the manifest for the regional files (z13+) that intersect the new bbox: more than one regional file means more `extract` calls and a longer `merge`.
2. Check the size first (the script's dry-run prints it, and refuses above the limit) and the free disk space. Terrain z16-17 is much larger (about 4x per zoom level).
3. Run the script with `-Force`, then update the tables above with the new checksums, and re-check the terrain source list in `attribution.local.md`.
4. Basemap builds stay online only about a week, so `T1_URL` expires: update it in `sources.local` before a rebuild. That is why the checksum of our own file is what the README records.

## Building heights spike

Question: how many buildings have a `height` in the basemap at z15 (it decides whether extruded 3D buildings look right, or need another source)? `infra/tiles/spike/buildings.mjs` reads the local `basemap.pmtiles` (read-only) and prints the numbers, and writes one SVG to `data/spike/` (git-ignored). Dependencies are pinned in `infra/tiles/spike/package.json` and `package-lock.json` (3 direct and 4 transitive packages, with integrity hashes; Dependabot does not watch this folder, so update it by hand).

Two steps, from the repo root, in PowerShell: first the install (network on, install scripts off, into `data/spike/app`), then the run with **no network**:

```powershell
$node = 'node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5'
New-Item -ItemType Directory -Force data/spike/app | Out-Null
docker run --rm --init --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges --user node -e HOME=/tmp -e npm_config_cache=/tmp/.npm -v "${PWD}\infra\tiles\spike:/spike:ro" -v "${PWD}\data\spike\app:/app" $node sh -c 'cd /app && cp /spike/package.json /spike/package-lock.json /spike/buildings.mjs . && npm ci --ignore-scripts --no-audit --no-fund'
docker run --rm --init --network none --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges --user node -v "${PWD}\data\tiles\basemap.pmtiles:/data/basemap.pmtiles:ro" -v "${PWD}\data\spike\app:/app:ro" -v "${PWD}\data\spike:/out" -w /app $node node buildings.mjs
```

Method: features split by tile edges appear in several tiles, so counts are per unique feature id (the tiles carry stable ids; the script stops if one has none). A feature counts as inside the box when the middle of the bounding box of the union of its pieces is inside. Only `building` and `building_part` are counted (the `address` points in the same layer are skipped). The "units" lines are a sanity check, not a proof.

### Overture buildings, measurement only

To compare the basemap heights with another building source, `spike/overture-compare.py` measures the Overture `building` and `building_part` layers for the same box. It is a measurement: nothing from it is used by the app, and the files stay in `data/spike/overture/` (git-ignored). The official CLI runs in a throwaway container from the official Python image pinned by digest; its exact dependency tree is in `spike/requirements-overture.txt` (wheels only, so no build scripts run).

```powershell
$py = 'python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7'
New-Item -ItemType Directory -Force data/spike/overture/venv, data/spike/overture/out | Out-Null
# 1. install (network on)
docker run --rm --init --read-only --tmpfs /tmp:size=500m --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PIP_DISABLE_PIP_VERSION_CHECK=1 -v "${PWD}\infra\tiles\spike:/spike:ro" -v "${PWD}\data\spike\overture\venv:/venv" $py sh -c 'python -m venv /venv && /venv/bin/python -m pip install --only-binary=:all: -r /spike/requirements-overture.txt'
# 2. download the two layers for the bbox, release 2026-11-18.0 (about 100 MB; network on)
foreach ($t in 'building', 'building_part') {
  docker run --rm --init --read-only --tmpfs /tmp:size=1g --cap-drop ALL --security-opt no-new-privileges --memory 3g --pids-limit 256 --user 65534:65534 -e HOME=/tmp -v "${PWD}\data\spike\overture\venv:/venv:ro" -v "${PWD}\data\spike\overture\out:/out" $py /venv/bin/overturemaps download --bbox=-8.79,41.28,-8.07,41.80 -f geoparquet -t $t -r 2026-11-18.0 -o /out/$t.parquet
}
# 3. export the basemap pieces: the second command of the heights spike, with  -e EXPORT_DIR=/out/overture  added
# 4. compare (no network)
docker run --rm --init --network none --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges --memory 6g --pids-limit 256 --user 65534:65534 -e HOME=/tmp -v "${PWD}\data\spike\overture\venv:/venv:ro" -v "${PWD}\data\spike\overture\out:/ov:ro" -v "${PWD}\data\spike\overture:/t1:ro" -v "${PWD}\infra\tiles\spike:/spike:ro" $py /venv/bin/python -I /spike/overture-compare.py
```

Steps 1 and 4 were run from PowerShell; steps 2 and 3 were run with the same flags from Git Bash. The comparison method (footprints match when the overlap is at least 50% of the smaller one; floors times 3 m is only an estimate) is printed at the top of its output. The measured numbers are in the issue #43 notes, not here.

## Resumo em português

Esta pasta constrói os dois ficheiros de mapa locais (mapa base e terreno) para a zona de Braga (cerca de 30 km à volta da Sé, sempre dentro de Portugal) com um único script PowerShell que corre tudo em Docker. Os endereços das fontes e a imagem da ferramenta ficam em `infra/tiles/sources.local`, que o git ignora de propósito (copia o `.example`); o script valida esses valores e mascara qualquer erro ou saída que os mencione. Corre `powershell -ExecutionPolicy Bypass -File infra/tiles/fetch-tiles.ps1` na raiz: antes de sacar faz um dry-run com limite de tamanho, confere o cabeçalho de cada ficheiro novo, e é idempotente (salta o que já existe e bate certo com o `SHA256SUMS`; `-Force` refaz). Saídas em `data/tiles/` (cerca de 0,7 GB, ignoradas pelo git); os SHA-256 do nosso ficheiro estão acima e verificam-se com `Get-FileHash`. O terreno só credita o produtor dos tiles: a tabela completa de créditos está no ficheiro local `infra/tiles/attribution.local.md` (não versionado) e tem de entrar no mapa público antes do deploy (#30). Antes do deploy público o fornecedor tem de estar decidido e nomeado (plano, secção 2.5). O spike das alturas dos edifícios está em `infra/tiles/spike/` (instalação com rede, execução sem rede).
