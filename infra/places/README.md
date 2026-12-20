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
