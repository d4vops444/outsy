# apps/web

Nuxt + TypeScript + Tailwind v4: the same product on mobile and desktop. Built in steps (plan `docs/plans/7-web-mapa-3d.md`):
the skeleton (issue [#41](https://github.com/d4vops444/outsy/issues/41): shell, i18n EN / PT-PT, security headers, test setup) and
the places list from the API (issue [#42](https://github.com/d4vops444/outsy/issues/42): generated API client, `/api` proxy, `usePlacesSearch`,
`PlacesList`). No map yet.
Visuals are deliberately neutral (system fonts, grey tokens in `@theme`); the brand palette and fonts arrive with the map PR.

> Resumo (PT): esqueleto do web com Nuxt, Tailwind v4, i18n (`/` em inglês, `/pt` em português, deteção pelo browser),
> CSP restrita e cabeçalhos de segurança no build de produção, testes unitários (Vitest) e e2e (Playwright + axe).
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
| `check:bundle` | Starts the built server on a free port, reads `/en`, and fails if the initial JS passes 150 KB gzip (the lazy map chunk will not count). Needs a build. **Budget used by the skeleton: about 104 KB of 150 KB**, so the next PRs have little room |
| `test:e2e` | Playwright against `node .output/server/index.mjs`, Chromium at 1440x900 and 390x844 |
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
Main ones: Node 26.13.1, Nuxt 4.7.1, Vue 3.5.47, Tailwind 4.3.5, `@nuxtjs/i18n` 10.8.0, `nuxt-security` 2.7.0,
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

Map, MapLibre, PMTiles, "Search this area", geolocation, fonts and palette from `docs/produto.md` section 9, PWA.
