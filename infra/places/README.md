# infra/places

Spike for issue #55: how many places, and of what quality, does the Overture **places** theme give us inside the Braga box (`-8.79,41.28,-8.07,41.80`, the same box as the map data in `infra/tiles`)? It is a **measurement**: nothing from it is used by the app, and the data stays in `data/places/` (git-ignored).

| File | What | In git |
|---|---|---|
| `places_spike.py` | the analysis (maps the source categories to the six UI categories, measures, writes the reports) and the "check names" mode | yes |
| `test_places_spike.py` | tests: category mapping, private-lodging exclusion, 25 m duplicates, confidence buckets, anonymiser, input validation, check mode | yes |
| `requirements.txt` | the official CLI and its whole dependency tree, wheels only, **with hashes** | yes |
| `requirements-lint.txt` | the linter (ruff) only, wheels only, **with hashes** | yes |
| `REPORT.md` | **public**, generated: aggregate numbers only, sources shown as letters | yes |
| `report.local.md` | **local**, generated: the same numbers with dataset names and licences, the source categories that fell into "other", and 20 sample names per category | **no** (`infra/places/*.local*` is git-ignored) |

Generated files are written to `data/places/reports/` (never into the code folder) and copied here in a separate step.

## Privacy rules (why there are two reports)

- Provider and dataset names, licences, samples and the detailed report exist **only** in `report.local.md`, `secrets.local` and `data/` (all git-ignored). The anonymiser is mechanical: the script maps each dataset to a letter by record count (A = most records) and renders `REPORT.md` from the letters only. It checks the text against every provider, dataset and resource word found in the records and **refuses to write** if one slips through.
- That guard only sees `REPORT.md`. The **check names** mode (step 7) covers every other file in this folder (README, comments, tests, script): it reads the words from `secrets.local` and fails, without printing any word, if one is in a file that is not `*.local*`. Run it before every commit.
- Words are whole words, case-insensitive: a common English word that is also a provider name cannot be used anywhere in the code (the check caught a variable of that kind while this was written). Only providers that have records in the box are known to the check.
- Nothing is printed except counts. Phone numbers, websites and addresses are only used as present/absent flags and are never stored in any output. **The raw download still holds them** (names, phones, websites, addresses): delete `data/places/out` when you are done (step 8).
- Names appear only as samples in `report.local.md` (cleaned, in a code block): a business name can look like a person's name and that cannot be detected, so that file never leaves your machine. Open it as text, not in a Markdown preview.
- Source labels ("source label" in the report) are the places taxonomy vocabulary (`park`, `beach`...), not provider names, so the public report may show them. They are validated (`[a-z0-9_]+`) before they reach any Markdown, and so is the release id (`YYYY-MM-DD.N`): the script stops, without printing the value, if they do not match.
- **Private lodging is left out by default.** Holiday homes and private lodging (labels `holiday_rental_home` and `private_lodging`, matched exactly anywhere on the taxonomy path) are homes of private people: the name, phone, website and address are theirs, which is personal data. They are not in any number; both reports show how many were left out, by the category they would have had and by label. `--include-private-lodging` puts them back (for a measurement only; for the real ingestion decide the rule first, see the issue notes).

## Where the release comes from

The release is not guessed. It is read from the official release list, and the run records the release the CLI actually used (`place.parquet.state`, `last_release`):

1. `overturemaps releases list` and `overturemaps releases latest` (the official CLI), cross-checked with the release catalog at `https://stac.overturemaps.org/catalog.json` (field `latest`) and the release calendar at `https://docs.overturemaps.org/release-calendar/`.
2. Stable means: no `-alpha` / `-beta` suffix (the calendar shows those suffixes only on 2023-2024 pre-releases) and a schema version of 1.0 or later (the calendar lists `2026-11-18.0` with schema v2.0.0). The measured release is **`2026-11-18.0`**.

Licences are not guessed either: each record carries the `license` of every dataset it comes from (`sources[].license`), and that is what `report.local.md` shows (`unknown` when empty). It was cross-checked with the "Attribution and Licensing" page of the Overture documentation and the places guide. Two things to know before any real use: the places theme carries **no OpenStreetMap data** (per the guide), and the other themes used for the nature complement (below) are **ODbL (share-alike)**, a different licence regime.

## Run it

Requirements: Docker Desktop (Linux containers) and PowerShell. Nothing else on the host (the Smart App Control blocks unsigned binaries, so Python also runs in Docker, like the #43 spike). From the repo root:

```powershell
$py = 'python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7'
New-Item -ItemType Directory -Force data/places/venv, data/places/out, data/places/reports | Out-Null

# 1. install the CLI into data/places/venv (network on; --require-hashes refuses any file whose hash is not in requirements.txt)
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --tmpfs /tmp:size=500m -e PIP_DISABLE_PIP_VERSION_CHECK=1 -v "${PWD}\infra\places:/spike:ro" -v "${PWD}\data\places\venv:/venv" $py sh -c 'python -m venv /venv && /venv/bin/python -m pip install --require-hashes --only-binary=:all: -r /spike/requirements.txt'

# 2. see the release list (network on) and pick the newest one WITHOUT an -alpha/-beta suffix
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --tmpfs /tmp -v "${PWD}\data\places\venv:/venv:ro" $py /venv/bin/overturemaps releases list
$release = '2026-11-18.0'

# 3. download for the bbox (network on; only this step). 'place' is what the spike measures; the other four are the optional
#    nature complement (ODbL data, measured only): drop them from the list to skip them. Caps: the download is written to a
#    200 MB tmpfs, so a response that is too big stops the download ("No space left on device") and nothing is copied to
#    data/places/out; 10 min timeout; 3 GB memory with no swap (the tmpfs counts against it).
foreach ($t in 'place', 'land', 'land_use', 'infrastructure', 'water') {
  docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --tmpfs /tmp:size=100m --tmpfs /dl:size=200m --memory 3g --memory-swap 3g --pids-limit 256 -v "${PWD}\data\places\venv:/venv:ro" -v "${PWD}\data\places\out:/out" $py sh -c "timeout 600 /venv/bin/overturemaps download '--bbox=-8.79,41.28,-8.07,41.80' -f geoparquet -t $t -r $release --connect_timeout 20 --request_timeout 120 -o /dl/$t.parquet && cp /dl/$t.parquet /dl/$t.parquet.state /out/"
  if ($LASTEXITCODE -ne 0) { throw "download of $t failed or hit the 200 MB cap: stop and look" }
}

# 4. tests (no network). With the venv python, so the tests that build a tiny Parquet file run too (without it they are skipped)
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp -v "${PWD}\data\places\venv:/venv:ro" -v "${PWD}\infra\places:/spike:ro" $py /venv/bin/python -m unittest discover -s /spike -v

# 5. analyse (no network, 15 min timeout). The code folder is read-only; the reports go to data/places/reports
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp --memory 2g --memory-swap 2g --pids-limit 64 -v "${PWD}\data\places\venv:/venv:ro" -v "${PWD}\data\places\out:/data:ro" -v "${PWD}\infra\places:/spike:ro" -v "${PWD}\data\places\reports:/reports" $py timeout 900 /venv/bin/python -I /spike/places_spike.py --data /data --out /reports

# 6. copy the two reports next to the code (a host command: the container never writes into infra/places)
Copy-Item data/places/reports/REPORT.md, data/places/reports/report.local.md infra/places/

# 7. BEFORE EVERY COMMIT: no provider word in any versioned file of this folder (REPORT.md included). Exit code 0 = clean;
#    on failure it names the files, never the words.
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp -v "${PWD}\infra\places:/spike:ro" -v "${PWD}\data\places\reports:/reports:ro" $py python -I /spike/places_spike.py --check-names /reports/secrets.local --root /spike
if ($LASTEXITCODE -ne 0) { throw 'provider words in a versioned file: fix it before committing' }

# 8. WHEN YOU ARE DONE: delete the raw download (it holds names, phones, websites and addresses) and the generated copies.
#    The two reports in infra/places stay; do this after step 7 (it needs secrets.local).
Remove-Item -Recurse -Force data/places/out, data/places/reports
```

Step 5 prints one line with counts and writes `REPORT.md`, `report.local.md` and `secrets.local` in `data/places/reports/`. Read `report.local.md` (section 6 lists the biggest source categories that fell into "other"; section 7 has the samples to eyeball), then check that nothing local is visible to git:

```powershell
git check-ignore -v infra/places/report.local.md data/places/out/place.parquet data/places/reports/secrets.local
git status --short -uall
```

(`git status` must list only the files of the table above that you mean to commit, never `report.local.md` or anything in `data/`.)

**The code folder is read-only in every container.** To see it: `docker run --rm --tmpfs /tmp -v "${PWD}\infra\places:/spike:ro" $py touch /spike/x` must fail with `Read-only file system`.

To include private lodging in a measurement, add `--include-private-lodging` at the end of the python command in step 5.

## Method

- A record is a place point that the CLI returns for the box (bbox filter on the Parquet files, so the planet is never downloaded). The analysis itself runs with `--network none`.
- **Category mapping:** the dict `CATEGORY_MAP` in `places_spike.py`. A record carries its taxonomy hierarchy (broad to specific); the script walks it from the most specific label up and the first label found in the dict wins; no match means "other". Judgement calls to review: bakeries are `cafe`; bars, pubs, cocktail bars, beer gardens and lounges (the whole alcoholic-beverage branch) are `cafe`; wineries and breweries are `do`; gyms and spas are `do`; tapas bars and gastropubs stay `eat` (they are restaurants in the taxonomy).
- **Completeness:** address (a non-empty free-form address), website and phone, as present/absent.
- **Confidence:** cumulative buckets (>=0.5, >=0.7, >=0.9). The documentation says confidence is only an existence score and is not comparable across sources. `net` drops the records marked permanently closed (the documentation says closed records get confidence 0; check the "closed, conf >=0.7" column for what the data does).
- **Probable duplicates:** same normalised name (lower case, no accents, letters and digits only; names under 2 characters are ignored) within 25 m (flat approximation, good to a few centimetres at this scale). Records with the same name are bucketed in 25 m grid cells and compared only with the 3x3 cells around them, so a chain with thousands of branches is not quadratic; a neighbourhood above 1000 records is cut, and the number of cut neighbourhoods is in the report. "dup. records" counts every record in a group; "dup. extra" counts all but one of each group (what a de-duplication would remove).
- **Provenance:** each record lists the datasets it comes from. The entry that records the aggregator's own confidence calculation (it has no record id) is not a data source and is left out. A record counts once for each dataset it carries; "overlap" is the number of records with more than one.
- **Nature:** by source label, plus (a) Portuguese nature words as whole words in names of any category and (b) counts of features of the base, land-use, infrastructure and water themes (peaks, beaches, parks, viewpoints, rivers...). The places theme is points only, with no polygons or trails.

## Lint and scans

```powershell
# lint: install ruff from requirements-lint.txt (network on, hashes required), then run it with NO network
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --tmpfs /tmp:size=300m -e PIP_DISABLE_PIP_VERSION_CHECK=1 -v "${PWD}\infra\places:/spike:ro" -v "${PWD}\data\places\lintvenv:/lint" $py sh -c 'python -m venv /lint && /lint/bin/python -m pip install --require-hashes --only-binary=:all: -r /spike/requirements-lint.txt'
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp -v "${PWD}\data\places\lintvenv:/lint:ro" -v "${PWD}\infra\places:/spike:ro" $py /lint/bin/ruff check --no-cache --isolated --select E,F,W,B --line-length 160 /spike
# secrets in the history and in this folder (pinned command from CLAUDE.md; the second one scans the working files)
docker run --rm --network none -v "${PWD}:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f git /repo --redact --no-banner
docker run --rm --network none -v "${PWD}\infra\places:/p:ro" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f dir /p --redact --no-banner
```

(`data/places/lintvenv` is git-ignored like the rest of `data/`. The vulnerability scan of the pinned versions (`osv-scanner` or `pip-audit`) was not run: do it once before relying on this spike for more than a measurement.)

## Why not DuckDB

The official CLI already filters by bbox, and the analysis is 47 thousand rows: `pyarrow` (already part of the CLI tree) is enough. DuckDB would add a binary dependency to pin and no better answer. Revisit it if a spike ever needs the whole planet or SQL joins across themes.

## Update the pins

`requirements.txt` was generated with `pip-compile --generate-hashes` (pip-tools; the version was not recorded) from the single line `overturemaps==2.1.2`, in a throwaway container like step 1. `requirements-lint.txt` the same way (pip-tools 7.7.0, `ruff==0.17.7`). Dependabot does not watch this folder: update by hand, and update the image digest together with `infra/tiles/README.md`.

## Resumo em português

Spike da issue #55: mede a cobertura e a qualidade dos sítios do tema `places` da Overture na caixa de Braga. Tudo corre em Docker (instalação com rede e hashes, descarga só da caixa com teto de 200 MB, análise sem rede, pasta do código sempre só de leitura). O script escreve dois relatórios em `data/places/reports/`: `REPORT.md` (público, só números agregados, fontes como letras A, B, C...) e `report.local.md` (git ignora: nomes dos datasets, licenças, amostras de nomes, as categorias de origem que ficaram em "outros"); depois copias os dois para `infra/places/`. Alojamentos de pessoas singulares (arrendamento de férias e alojamento privado) ficam de fora por defeito e os relatórios dizem quantos. Antes de cada commit corre o passo 7 (verifica que nenhum nome de fornecedor está em ficheiros versionados) e no fim apaga os dados em bruto (passo 8), porque têm telefones, sites e moradas.

---

## Issue #59: the file of real places (`build_places_file.py`)

Turns the same download (`data/places/out/place.parquet`, steps 1 and 3 above, **only `-t place`**) into the NDJSON file that `backend/cmd/places-import` (#58) loads. The data stays in `data/places/` (git-ignored). Plan: `docs/plans/59-places-dedupe.md`.

| File | What | In git |
|---|---|---|
| `build_places_file.py` | filters, counts what the importer would refuse, joins duplicates, writes the file | yes |
| `test_build_places_file.py` | tests with made-up data (the same venv command as the spike tests) | yes |
| `data/places/places.real.ndjson` | the output | **no** |
| `data/places/build/merges.local.txt` | a sample of the joins **with names**, to eyeball them | **no** |

**Rules** (all enforced by tests): confidence at least 0.7 (0.5 for nature); the category comes from `backend/internal/places/category_map.txt`, the single source (#57), and only the six categories are written; private lodging is left out (ADR 0008); no phone, website or address is read or written (the importer has no field for them); the same input gives the same bytes (rows sorted by id, fixed key order, no dates), so a second import reports `inserted: 0`.

**Status:** the data almost never says `open` (it is absent in about 99% of the records; only the closed ones are marked). Closed records are left out and **an absent status is written as `open`**, because the importer accepts nothing else. The report shows how many written places have no status (`written_status_absent_as_open`).

**Duplicates** (same category only; when in doubt it does not join): the same normalised name within 50 m, or an almost equal name (similarity at least 0.92) within 25 m with the same primary label, at least 8 characters and the same numbers. No chaining: places are ordered by confidence, then number of sources, then id; each free place becomes a survivor and takes only the places that satisfy the rule **against it**, never against a place it already took. The sources of the group are united (survivor first, at most 8; the cut ones are counted). The same name within 50 m in **different** categories is not joined, only counted (`cross_category_pairs`, `cross_category_places`).

**Invalid values:** nothing is dropped silently. A value the importer would refuse (a source `dataset`, `id` or `license`, or the id of the place) is counted by field and reason (`empty`, `too_long`, or the code points of the offending characters, never the value). A place with no valid source is not written and is counted (`left_out:no_valid_source`). If more than 1% of the candidates are affected the script stops with exit code 3 and writes no file.

```powershell
$py = 'python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7'
New-Item -ItemType Directory -Force data/places/build | Out-Null

# 1. build the file (no network, code and data read-only, only data/places/build is writable)
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp --memory 2g --memory-swap 2g --pids-limit 64 -v "${PWD}\data\places\venv:/venv:ro" -v "${PWD}\data\places\out:/data:ro" -v "${PWD}\infra\places:/spike:ro" -v "${PWD}\backend\internal\places\category_map.txt:/map/category_map.txt:ro" -v "${PWD}\data\places\build:/build" $py timeout 900 /venv/bin/python -I /spike/build_places_file.py --data /data --category-map /map/category_map.txt --out /build/places.real.ndjson --merges-out /build/merges.local.txt
if ($LASTEXITCODE -ne 0) { throw "the script stopped or failed: no file was written, read the counts above" }
Copy-Item data/places/build/places.real.ndjson data/places/places.real.ndjson

# 2. it must be outside git (this prints the rule that ignores it)
git check-ignore -v data/places/places.real.ndjson

# 3. tests of the script (the whole repo is mounted read-only: the tests read the Go files to compare the contract)
docker run --rm --init --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 --network none --tmpfs /tmp -v "${PWD}\data\places\venv:/venv:ro" -v "${PWD}:/repo:ro" $py /venv/bin/python -B -m unittest discover -s /repo/infra/places

# 4. dry run of the importer on the file (nothing is written); $GO and @M are defined in backend/README.md, "Windows with Smart App Control"
docker run --rm --init -v "${PWD}\data\places:/in:ro" @M $GO sh -c "go build -o /tmp/pi ./cmd/places-import && exec /tmp/pi -file /in/places.real.ndjson -dry-run"
```

The real import and the removal of the `[dev]` rows are in `backend/README.md` ("Importing places"); use `-file /in/places.real.ndjson`.

**Not counted by the script** (only the importer dry-run shows them): a name over 200 characters, a hierarchy over 16 labels and a name that starts with `[dev] `. `cross_category_pairs` counts pairs of places, so three places of one category next to one of another make 3 pairs; `cross_category_places` is the number of places involved. `source_key` is the first valid source of the place that survives: if a later release reorders the sources, the key can change and the place would be imported as a new row.

**Known risk, accepted:** the name of a business can be the name of a person (a sole trader). That cannot be detected automatically. Private lodging, where the host is always a person, is left out (ADR 0008); for the rest the name is public business information. Re-check this if the catalogue ever shows more than name and point.

### Resumo em português

O `build_places_file.py` transforma a descarga do spike (só o tema `place`) no ficheiro NDJSON que o importador da #58 lê. Fica em `data/places/` (fora do git). Filtra por confiança (0,7; 0,5 em Natureza), usa só as seis categorias do `category_map.txt` e deixa de fora o alojamento de particulares. Junta duplicados da mesma categoria (mesmo nome a 50 m ou nome quase igual a 25 m, sem encadeamento, na dúvida não junta) e conta os pares de categorias diferentes sem os juntar. Os valores que o importador recusaria são contados (nunca se mostram), e acima de 1 % o script pára. O mesmo input dá o mesmo ficheiro, por isso a segunda importação dá `inserted: 0`. Um estado ausente na fonte é escrito como `open` (o importador só aceita esse valor) e o relatório conta quantos são. Risco aceite: o nome de uma empresa pode ser o nome de uma pessoa.
