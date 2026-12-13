# apps/web

Nuxt + TypeScript + Tailwind v4: the same product on mobile and desktop. Built in steps (plan `docs/plans/7-web-mapa-3d.md`):
the skeleton (issue [#41](https://github.com/d4vops444/outsy/issues/41): shell, i18n EN / PT-PT, security headers, test setup),
the places list from the API (issue [#42](https://github.com/d4vops444/outsy/issues/42): generated API client, `/api` proxy, `usePlacesSearch`,
`PlacesList`) the 3D map (issue [#44](https://github.com/d4vops444/outsy/issues/44): dark MapLibre map, brand palette and fonts, see [Map](#map))
and its look (issue [#53](https://github.com/d4vops444/outsy/issues/53): night style, category markers, credits button, collapsible panel, see [The look](#the-look-issue-53)).

> Resumo (PT): esqueleto do web com Nuxt, Tailwind v4, i18n (`/` em inglês, `/pt` em português, deteção pelo browser),
> CSP restrita e cabeçalhos de segurança no build de produção, testes unitários (Vitest) e e2e (Playwright + axe),
> lista de sítios a partir da API e mapa 3D escuro (MapLibre + PMTiles servidos por nós; ver a secção Map: dados, créditos do terreno e o teste e2e dos créditos).
> Corre no host com Node fixo (`.nvmrc`); instala com `npm ci`, verifica tudo com `npm run ci`.

## Run it on the host

Node is pinned (`.nvmrc`, `engines`, `engine-strict=true`): `npm ci` fails on any other version.

```powershell
cd apps/web
node -v                 # v26.13.1
npm ci                  # exact versions from package-lock.json; install scripts are OFF (see below)
npm run prepare:nuxt    # generates .nuxt (types); replaces the usual postinstall
npm run dev             # http://127.0.0.1:3000/en and http://127.0.0.1:3000/pt
npm run ci              # prepare + api types check + lint + typecheck + unit tests (incl. locales) + build + bundle budget
npx playwright install chromium   # once, explicit (browser download, see below)
npm run test:e2e        # needs `npm run build` first: it tests the production build
```

| Script | What it does |
|---|---|
| `gen:api` | Regenerates `app/api/schema.d.ts` (TypeScript types) from `../../api/openapi.yaml` with `openapi-typescript`. The file is committed and never edited by hand |
| `check:api` | Same generation with `--check`: fails if `app/api/schema.d.ts` is not what the contract produces (like `sqlc diff`). Part of `ci` |
| `dev` / `build` / `preview` | Nuxt dev server / production build (`.output/`) / preview of the build |
| `lint` | ESLint (`@nuxt/eslint-config` + `eslint-plugin-vuejs-accessibility`); `no-console` and `vue/no-v-html` are errors, and so is importing `openapi-fetch` outside `app/composables/` (coordinates must go through `roundCoord`) |
| `typecheck` | `nuxt typecheck` (vue-tsc, project references via `tsconfig.json`) |
| `test` | Vitest unit tests (`tests/unit`) |
| `check:locales` | Only the locale tests: same keys in `en` and `pt-PT`, and every `Error.code` of `api/openapi.yaml` is translated |
| `check:bundle` | Starts the built server on a free port, reads `/en`, and fails if the initial JS passes 150 KB gzip (the lazy map chunk does not count). Needs a build. **Budget used with the map: about 112 KB of 150 KB** (the skeleton used 104 KB) |
| `test:e2e` | Playwright against `node .output/server/index.mjs`, Chromium at 1440x900 and 390x844 (with software WebGL flags, see [Map](#map)). `E2E_PORT` changes the port of that server; `E2E_BASE_URL` tests an already running server instead (and starts none) |
| `ci` | prepare + `check:api` + lint + typecheck + unit tests + build + bundle budget (everything except e2e); the CI workflow calls this and `test:e2e` |

## Dev server in Docker (what the maintainer uses)

Smart App Control can block native binaries on the host, so Node runs in Docker, like Go. With the Compose stack up
(`docker compose -f infra/docker-compose.yml up -d --build --wait`, migrations and seed applied), from the repo root in PowerShell:

```powershell
docker run --rm -it --init --name outsy-web-dev --cap-drop ALL --security-opt no-new-privileges --network outsy_default -e API_ORIGIN=http://api:8080 -e WEB_DEV_POLLING=1 -p 127.0.0.1:3000:3000 -v "${PWD}\apps\web:/src" -v outsy-web-node-modules:/src/node_modules -v "${PWD}\api:/api:ro" -w /src node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 sh -c "npm ci && npm run prepare:nuxt && npm run dev -- --host 0.0.0.0"
```

Then open http://127.0.0.1:3000/en (Ctrl+C stops it). The first start takes about a minute (`npm ci`). Why each part:

- **Bind mount of `apps/web` plus a named volume on `/src/node_modules`**: edits made in the editor reach the container, and the Linux `node_modules`
  lives in the volume, so it never mixes with the Windows one (native binaries differ) and installs are fast (no NTFS). Copying the folder in
  instead would be simpler but would lose live reload, which is the point of a dev server.
- **`-v ${PWD}\api:/api:ro`**: `gen:api` and the locales test read `../../api/openapi.yaml`; from `/src` that is `/api/openapi.yaml`.
- **`--host 0.0.0.0`**: inside the container the server must listen on all interfaces. It is published only on `127.0.0.1:3000` of your PC.
- **`WEB_DEV_POLLING=1`**: Docker Desktop does not forward file-change events from Windows into bind mounts (tested: without it, an edit is never
  picked up). With it, `nuxt.config.ts` makes Vite and Nuxt watch by polling every 500 ms. Off by default (polling uses CPU).
- **`--cap-drop ALL`**: the container starts with zero Linux capabilities (root inside, but it cannot chown, change the network, load modules and so on). Tested: `npm ci`, `nuxt prepare`, the dev server, the `/api` proxy and polling live reload all work without any `--cap-add`.
- **`--security-opt no-new-privileges`**: no process in the container can gain privileges later (setuid binaries, file capabilities). The dev server runs third-party code from `node_modules`, so it is worth the line.
- **`--network outsy_default` and `API_ORIGIN=http://api:8080`**: the `/api` proxy reaches the API by its Compose service name.
- The image tag and digest must equal `.nvmrc`, `engines.node` and the CI workflow. `apps/web/.nuxt` is regenerated on every start.

Checked with the real API: `GET /en` answers 200; `POST http://127.0.0.1:3000/api/places/search` answers 200 with JSON; the API log shows
`POST /places/search` (and no coordinates).

## Generated API client

`app/api/schema.d.ts` is generated from the contract (`api/openapi.yaml`), committed, and never edited by hand (its header says so).
`usePlacesSearch` calls it through `openapi-fetch` (a small runtime; measured with `check:bundle`: initial JS went from about 104 KB to 107.3 KB gzip of the 150 KB budget,
counting the new code too). If the contract changes: run `npm run gen:api` and commit the result; `npm run ci` fails until you do.
API errors are translated by `Error.code` (`errors.<code>`); the `message` is never shown. A code missing from `KNOWN_CODES`
(`app/composables/usePlacesSearch.ts`) does not compile, and the locales test fails until it is translated in `en` and `pt-PT`.

## Privacy rules in this code

Every point sent to the API goes through `roundCoord` (3 decimals, about 111 m; `app/utils/roundCoord.ts`), called from `usePlacesSearch` only.
The search is a `POST` with a JSON body, so the URL never carries coordinates. The search runs in the browser (`onMounted`), not during SSR.
Place names are rendered with `{{ }}` (text), never `v-html` (ESLint error). Nothing is stored in cookies, `localStorage` or `sessionStorage`.

## Pinned versions

Every dependency is an exact version (no `^`/`~`), the lockfile is committed, and `.npmrc` sets `save-exact=true`.
Main ones: Node 26.13.1, `maplibre-gl` 6.22.0, `pmtiles` 4.5.0, Nuxt 4.7.1, Vue 3.5.47, Tailwind 4.3.5, `@nuxtjs/i18n` 10.8.0, `nuxt-security` 2.7.0,
`openapi-fetch` 0.17.0, `openapi-typescript` 7.13.0, Vitest 5.1.2, `@playwright/test` 1.66.0 (CI installs Chromium from the lockfile version, on the pinned `node` image), ESLint 10.17.0.
`overrides.tar` is the range `>=8.1.7 <9`: the `tar` 7.x that `@mapbox/node-pre-gyp` (via `@vercel/nft`, part of Nuxt's build tooling)
pulls in has a high-severity advisory. A range, not an exact pin, so Dependabot can still see newer `tar` fixes. Remove the override when Nuxt stops depending on the vulnerable range.

## Why `ignore-scripts=true`

npm lifecycle scripts (`postinstall` and friends) are how most npm worms run. They are off for every dependency.
Consequences, all explicit commands instead of hidden hooks:

- `.nuxt` is generated with `npm run prepare:nuxt` (and `npm run ci` does it first).
- Playwright does not download browsers on install: run `npx playwright install chromium` yourself.
- esbuild, rollup, oxc and friends ship their native binary as an optional platform package, so they work without their install script.
  Tested on Windows 11 with Smart App Control on: nothing was blocked.

## Security headers (production build only)

`nuxt-security` is used only for headers and CSP (rate limiter, XSS validator, CORS handler, etc. are off). The CSP follows plan 7.1 and
ADR 0007: `default-src 'none'`, `connect-src 'self'`, `style-src 'self'` (no `unsafe-inline`: `features.inlineStyles` is off),
`worker-src 'self' blob:`, scripts `'self'` plus a per-request nonce (no `'strict-dynamic'`: it would make browsers ignore `'self'` and allow nonce'd scripts to load JS from anywhere). Also `Permissions-Policy` with `geolocation=() camera=() microphone=()`
(plus the module defaults `display-capture` and `fullscreen`), `Referrer-Policy: no-referrer`, `nosniff`, COOP `same-origin`, `X-Frame-Options: DENY`. No COEP: nothing here needs cross-origin isolation, and it could stop the map worker from starting later.
No HSTS: that belongs to the HTTPS proxy (#30). In `dev` the CSP is off (Vite HMR needs inline scripts); the e2e tests check the real one and fail on any
`securitypolicyviolation` event, console error or warning, or request that leaves the origin.

The `nuxt-security` module worked with Nuxt 4.7.1, so plan B (hashes per script) was not needed.

## Map

A dark 3D map (MapLibre GL JS): extruded buildings with lighter roofs than walls, relief (`raster-dem` terrain and hillshade), a sky and fog at the horizon,
pitch 60 degrees, opening on the Se of Braga. The style is ours, written in `app/map/style.ts` as a pure function (validated against the MapLibre style
specification by a unit test). Palette and fonts follow `docs/produto.md` section 9: Atkinson Hyperlegible (text) and Newsreader (titles) from the
`@fontsource` packages (SIL OFL, latin subset, `font-display: swap`, served by us), tokens in `@theme` of `app/assets/css/main.css`.

### Where the data is, and why nothing leaves our origin

The browser only talks to our origin (ADR 0007, CSP `connect-src 'self'`). The map reads two PMTiles files with HTTP `Range` requests, through the
`pmtiles://` protocol of the `pmtiles` library:

| URL | What |
|---|---|
| `/tiles/basemap.pmtiles` | vector tiles (MVT, z0-15; layers `earth`, `landuse`, `water`, `roads`, `buildings`, `places`...) |
| `/tiles/terrain.pmtiles` | raster-dem (WebP, 512 px, `terrarium` encoding) |
| `/tiles/attribution.json` | the terrain credits, local and **not versioned** (see below) |
| `/map/glyphs/<font>/<range>.pbf` | label fonts, versioned in `public/map/glyphs` |

The files are not in git (`*.pmtiles` and `data/` are ignored). In dev, mount `data/tiles` read-only on `public/tiles`: it is the dev-server command
above plus one line, `-v "${PWD}\data\tiles:/src/public/tiles:ro"`:

```powershell
docker run --rm -it --init --name outsy-web-dev --cap-drop ALL --security-opt no-new-privileges --network outsy_default -e API_ORIGIN=http://api:8080 -e WEB_DEV_POLLING=1 -p 127.0.0.1:3000:3000 -v "${PWD}\apps\web:/src" -v outsy-web-node-modules:/src/node_modules -v "${PWD}\api:/api:ro" -v "${PWD}\data\tiles:/src/public/tiles:ro" -w /src node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 sh -c "npm ci && npm run prepare:nuxt && npm run dev -- --host 0.0.0.0"
```

Checked: the dev server answers `206 Partial Content` to `Range` requests on the `.pmtiles` files (without that PMTiles cannot work). In production the same
`/tiles` must come from the reverse proxy with `Range` support (issue #30), and its access log must not record the `Range` header (it tells which area is viewed).

**Without the files** (CI, a fresh clone) the app does not break: it asks for the first 7 bytes of `/tiles/basemap.pmtiles`, and if they are not the PMTiles magic
the map is a Charcoal background with our places on top plus a quiet line "Map data not installed" linking to this section. **Without WebGL** the map is replaced by a
text message and the places list keeps working.

### Terrain credits: no credits, no terrain

The elevation data comes with licences that require credit. So the relief (`raster-dem` source, `terrain`, `hillshade`) is switched on **only if**
`/tiles/attribution.json` loaded and is valid (a non-empty array of `{ "text": string, "href"?: string }`; any bad item invalidates the file) **and** the terrain file exists.
`buildStyle` enforces it again (its `terrain` option is the list of credits). Only the unit test checks that, without credits, the style has no terrain at all; the e2e tests check that no terrain tile is requested with invalid credits, but they need map data, so they skip themselves in CI (run them with `E2E_BASE_URL`).
The credits are read at runtime (the providers are not named in this repository), shown by `MapAttribution.vue` as text (a link only if `https`, with
`rel="noopener noreferrer"`, never `innerHTML`), next to "© OpenStreetMap contributors", MapLibre and a note that the terrain was cropped and adapted. They are always behind a compact "i" button
(44 px), opened only by a click and closed by a second click, Esc (the focus goes back to the button), a click outside, or Tab leaving them; see [The look](#the-look-issue-53).

Generate the file from the local sources table (a markdown file with a `## Terrain ...` section and a pipe table `id | name | producer (verbatim) | licence | resolution (m) | access year`;
the 3rd column is the credit text) and, optionally, the terrain PMTiles (its metadata `attribution` adds the credit of whoever produced the tiles):

```powershell
node apps/web/scripts/attribution-from-table.mjs <table.md> data/tiles/terrain.pmtiles > data/tiles/attribution.json
# or, with Node in Docker (the script has no dependencies; it reads the first KB and the metadata of the PMTiles file only):
docker run --rm -v "${PWD}:/repo:ro" node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 node /repo/apps/web/scripts/attribution-from-table.mjs /repo/<table.md> /repo/data/tiles/terrain.pmtiles > data/tiles/attribution.json
```

(With the Docker form, give the table a path inside the repository, or add one more `-v` for its folder.) The table is a snapshot of the terrain manifest version in use: redo
the file whenever the terrain data is updated. **Never write real provider names or credit texts in versioned files** (code, tests, docs, fixtures): the unit tests use invented ones.

**The e2e test that guards the credits** (`tests/e2e/attribution.spec.ts`): with `ATTRIBUTION_TABLE` pointing to that markdown file and `E2E_BASE_URL` to a server that serves `/tiles`
(the dev server above), it opens the map, opens the credits and **fails** unless the visible text has "OpenStreetMap" and **every** credit of the table (3rd column):

```powershell
$env:ATTRIBUTION_TABLE = "<table.md>"; $env:E2E_BASE_URL = "http://127.0.0.1:3000"; npx playwright test attribution
```

Without `ATTRIBUTION_TABLE` it is skipped with the reason printed, **unless `REQUIRE_ATTRIBUTION=1`**, which makes the missing table a failure. Why: the table cannot be in the repository
(public, providers not named yet), so CI cannot run this check, but it must never pass silently on the machine that prepares a public release. Set `REQUIRE_ATTRIBUTION=1` in the release checklist (issue #30).

### Heights are visual, not data

Buildings are extruded with `height` when OpenStreetMap has it (about 30% of the buildings in the Braga extract do: 4745 of 15647 in a 7x7 tile sample at z15). Otherwise the height is a guess
**inside a range** (by type when `kind_detail` says it: house 5 to 8 m, apartments 14 to 24 m and so on; 6 to 14 m by default), where the position in the range comes from a hash of the
feature id, so the city is not flat and not uniform, and a building keeps its height between tiles, zooms and reloads. It is never below `min_height + 2`.
**It is for looks only: it says nothing about any real building.** Only `kind = building` is drawn: the schema also has `building_part`, which shares the footprint and would z-fight with it.
See `buildingHeightExpression` and `stableFractionExpression` in `app/map/style.ts` (a pure MapLibre expression, no code runs per building).

What the tiles really contain (measured on `data/tiles/basemap.pmtiles`, see the tests): every feature has a **numeric id** (large, below 2^53, evenly spread modulo a prime), so `['id']` is a stable property;
`kind = building` features have **no `kind_detail`** (only `building_part` does), so in practice the default range is what runs and the per-type ranges wait for data that carries the type;
without a numeric id the guess falls back to the middle of the range.

### Behaviour

- **Lazy**: `MapView.client.vue` loads `app/map/mapView.ts` (MapLibre, PMTiles, their CSS) with `import()` after hydration, so they live in their own chunks (`check:bundle` stays green).
- **MapLibre 6**: it has no separate CSP build any more; the same rule is met by serving our own worker file (`setWorkerUrl` with the Vite `?url` import of `maplibre-gl-worker.mjs`), a same-origin module worker, so `worker-src 'self'` is enough (the CSP still allows `blob:` as a safety net, nothing uses it).
- **Privacy**: `hash: false` (the position never reaches the URL), `antialias: false`, `pixelRatio` capped at 2, `maxPitch: 70`. MapLibre errors are not logged (they can carry tile URLs).
- **Search this area**: the button appears after the user moves the map (mouse, touch, keyboard or the zoom buttons; not after code moves it), hides while a search runs, and searches 5 km around the map centre through `usePlacesSearch` (so `roundCoord` always applies).
  The places are a GeoJSON source drawn as discs coloured by category with a glyph and a label (see [The look](#the-look-issue-53)). Clicking a list card centres the map (`jumpTo` with `prefers-reduced-motion`, `flyTo` otherwise) and highlights the marker; clicking a marker selects its card and scrolls it into view.
- **Accessibility**: the places list comes first in the DOM (and in the Tab order) on purpose: it is the text alternative of the map, so keyboard and screen-reader users reach it before the map. The map region has an `aria-label`; MapLibre's controls are translated (`locale`), at least 44 px, with a visible focus (`app/map/map.css`); the list is the text alternative of the map.
- **Labels (glyphs)**: `public/map/glyphs/<font>/<range>.pbf`, Noto Sans Regular and Medium, ranges 0-255, 256-511 and 8192-8447 (Latin and punctuation), SIL Open Font License 1.1, licence in `public/map/glyphs/LICENSE-OFL.txt`. Labels in other scripts do not render.
- **e2e and WebGL**: headless Chromium has no GPU, so `playwright.config.ts` starts it with `--use-gl=angle --use-angle=swiftshader --enable-unsafe-swiftshader --ignore-gpu-blocklist` (software WebGL). The tests that need real map data skip themselves when the server has no `/tiles`; run them with `E2E_BASE_URL` against the dev server above.

## The look (issue #53)

Style and interface only: same data sources, same CSP, same credits (the credits e2e still guards them).

- **Night base** (`app/map/style.ts`, `MAP` palette): slate land, dark blue water (`#0D2238`), dark green parks, grey streets, navy buildings with a vertical gradient (walls darken towards the ground), a neutral warm hillshade so the terrain never merges with the cool buildings.
  Sky and fog: dark night sky, a faint glow and fog at the horizon.
- **Roads**: minor streets and paths are discreet grey; `highway` and `major_road` are amber (tertiary roads and `medium_road` are a lighter grey: in a town they are most of the streets), with a wide blurred amber line under the amber ones (`roads-glow`, drawn before every road line).
- **Towers**: buildings with a real OSM `height` above 40 m (`TOWER_HEIGHT`) are a second layer, lighter, cooler and 88% opaque so they read as glass. A guessed height never reaches 40 m, so towers are always real data.
  MapLibre has no specular reflection; "glassy" is colour, roof colour and opacity only.
- **Layers used**: only `earth`, `landuse`, `water`, `roads`, `buildings` and `places`, which exist in the tiles (a unit test lists them). `pois`, `landcover` and `boundaries` exist too and are not used.
- **Markers**: a bigger disc (22 to 34 px) with a Charcoal outline and a soft glow in its category colour, a Charcoal glyph on top, and a label with a dark halo. Labels are placed around the markers (top, bottom, right or left, nearest place wins a collision), so they do not overlap.
  The glyphs are drawn in code: SVG path data in `app/map/categories.ts` is painted on a canvas with `Path2D` and registered with `map.addImage` (`mapView.ts`); the list cards draw the same path in an inline `<svg>`. No sprite file, no download, nothing for the CSP to allow.
  The selected place has a bigger disc with a Snow ring.

### Categories: the API does not have them yet

**The API `Place` has no category field** (`api/openapi.yaml`, and the `places` table has none either), and the web does not touch the contract. So the whole machinery exists and runs with one value:

| Piece | Where |
|---|---|
| `Category` (`food`, `nature`, `lodging`, `other`), colour and icon of each | `app/map/categories.ts` (`CATEGORY_LOOK`) |
| **`categoryOf(place)`**: the only place that decides a category. **Returns `'other'` for every place today** | `app/map/categories.ts` |
| The GeoJSON `category` property that the marker layers read (colour and glyph) | `placesToGeoJSON` in `app/map/places.ts` |
| The card icon and label | `app/components/PlacesList.vue` (the label is shown when the category is not `other`) |
| Labels in both languages | `places.category.*` in `i18n/locales` |

**Nothing is guessed from the name** (a "Restaurante" is not food until the data says so). When the API exposes a category, only `categoryOf` changes (plus `npm run gen:api`); a unit test reads the contract and fails the day `Place` gains a category, as a reminder.
Colours: food orange, nature green, lodging purple, other neutral; every pair (Charcoal glyph on the colour, and the colour on the map) is tested for at least 3:1.

### Credits button

`MapAttribution.vue`: an "i" button (44 px, `aria-expanded`, `aria-controls`) at the bottom left of the map on every screen size. Closed at first; one click opens ALL the credits (OpenStreetMap, MapLibre and the terrain credits with the adaptation note) and moves the focus to them.
Esc closes and returns the focus to the button; a click or tap outside (the map included) closes; Tab leaving the box closes.

### Places panel

One state (`panelOpen`, `pages/index.vue`) for both layouts. On a PC it is a 360 px side panel with a tab on the edge of the map (`Hide places` / `Show places`); on a phone it is a bottom sheet under the map with a handle button (44 px), so the map is never covered.
Collapsed means `display: none`: out of the Tab order and the accessibility tree, and the map takes the room (MapLibre follows the container size). The panel is dark like the map (Charcoal, Snow text, `snow-muted` for secondary text).
The list rows are cards: category icon, name, distance, category label. Selection already existed (`selectedId`, `aria-current`, `focusRequest`) and is reused: a card click selects and centres the map on it, a marker click selects the card and scrolls it into view (also when the panel is opened later).
Not done: dragging the sheet with a finger (it opens and closes with the handle).

## i18n

`@nuxtjs/i18n` with the `prefix` strategy: English at `/en`, European Portuguese at `/pt` (`<html lang="pt-PT">`). `/` redirects by `Accept-Language`
(`pt-*` to `/pt`, anything else to `/en`). **No cookie**: the language links point at `/en` and `/pt`, which are never redirected, so a choice sticks by URL alone.
Texts live in `i18n/locales/`; API errors are translated by `errors.<code>`, never by the server `message`.

## Dev proxy (`/api`)

`nuxt.config.ts` proxies `/api/*` to `API_ORIGIN` (default `http://127.0.0.1:8080`; use `http://api:8080` when Node runs in Docker on `outsy_default`).
**Verified: the `/api` prefix is stripped.** With a stub server as `API_ORIGIN`, `POST /api/places/search` arrived at the stub as `POST /places/search`
(Nitro mounts the proxy with h3 `app.use('/api', ...)`, which removes the prefix). Verified again in #42 against the real API: the API log shows
`POST /places/search` for a browser `POST /api/places/search`. The proxy exists only in `dev`; the production build has none, so the e2e tests mock the API
with `page.route`. Production uses Caddy (`handle_path /api/*`, issue #30).
Never put a secret in `NUXT_PUBLIC_*` or in `API_ORIGIN`: they are public by design.

## Not yet

Geolocation, PWA / offline, the light map theme, the final pins of `docs/design.md`, real categories (they need the API), dragging the bottom sheet.
