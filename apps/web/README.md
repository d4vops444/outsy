# apps/web

Nuxt + TypeScript + Tailwind v4: the same product on mobile and desktop. This is the skeleton (issue
[#41](https://github.com/d4vops444/outsy/issues/41), PR 1 of plan `docs/plans/7-web-mapa-3d.md`): the
first-screen shell, i18n (EN / PT-PT), security headers and the test setup. No map, no API calls yet.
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
npm run ci              # prepare + lint + typecheck + unit tests (incl. locales) + build + bundle budget
npx playwright install chromium   # once, explicit (browser download, see below)
npm run test:e2e        # needs `npm run build` first: it tests the production build
```

| Script | What it does |
|---|---|
| `dev` / `build` / `preview` | Nuxt dev server / production build (`.output/`) / preview of the build |
| `lint` | ESLint (`@nuxt/eslint-config` + `eslint-plugin-vuejs-accessibility`); `no-console` and `vue/no-v-html` are errors |
| `typecheck` | `nuxt typecheck` (vue-tsc, project references via `tsconfig.json`) |
| `test` | Vitest unit tests (`tests/unit`) |
| `check:locales` | Only the locale tests: same keys in `en` and `pt-PT`, and every `Error.code` of `api/openapi.yaml` is translated |
| `check:bundle` | Starts the built server on a free port, reads `/en`, and fails if the initial JS passes 150 KB gzip (the lazy map chunk will not count). Needs a build. **Budget used by the skeleton: about 104 KB of 150 KB**, so the next PRs have little room |
| `test:e2e` | Playwright against `node .output/server/index.mjs`, Chromium at 1440x900 and 390x844 |
| `ci` | Everything above except e2e; the CI workflow calls this and `test:e2e` |

## Pinned versions

Every dependency is an exact version (no `^`/`~`), the lockfile is committed, and `.npmrc` sets `save-exact=true`.
Main ones: Node 26.13.1, Nuxt 4.7.1, Vue 3.5.47, Tailwind 4.3.5, `@nuxtjs/i18n` 10.8.0, `nuxt-security` 2.7.0,
Vitest 5.1.2, `@playwright/test` 1.66.0 (CI installs Chromium from the lockfile version, on the pinned `node` image), ESLint 10.17.0.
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
(Nitro mounts the proxy with h3 `app.use('/api', ...)`, which removes the prefix). Nothing calls the API yet. Production uses Caddy (`handle_path /api/*`, issue #30).
Never put a secret in `NUXT_PUBLIC_*` or in `API_ORIGIN`: they are public by design.

## Not in this PR

Map, MapLibre, PMTiles, API client and generated types, fonts and palette from `docs/produto.md` section 9, PWA.
