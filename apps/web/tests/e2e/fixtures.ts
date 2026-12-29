import { expect, test as base } from '@playwright/test'

// The API is simulated: the e2e job does not start the Go API (the contract is guarded by the
// generated types). Three fixed places, nearest first, as the real API would return them.
export const PLACES = [
  { id: 1, name: 'Miradouro do Sameiro', category: 'nature', lat: 41.5593, lon: -8.4271, distance_m: 850 },
  // A name with markup: it must be shown as text, never as HTML (plan 4.3).
  { id: 2, name: 'Jardim <b>da</b> Sé', category: 'cafe', lat: 41.5511, lon: -8.4262, distance_m: 1234 },
  { id: 3, name: 'Bom Jesus', category: 'culture', lat: 41.5547, lon: -8.3772, distance_m: 4800 },
]

type Options = {
  // Console/page messages a single test accepts on purpose (e.g. the browser logs every HTTP 500).
  allowedProblems: RegExp | null
}

// Every test fails on: a console error or warning, a page error, a securitypolicyviolation
// event, a failed request, or any request that leaves our own origin (ADR 0007).
export const test = base.extend<Options & { guard: undefined; searchApi: undefined }>({
  allowedProblems: [null, { option: true }],

  searchApi: [
    async ({ page }, use) => {
      await page.route('**/api/places/search', (route) => route.fulfill({ status: 200, json: { places: PLACES } }))
      await use(undefined)
    },
    { auto: true },
  ],

  guard: [
    async ({ page, baseURL, allowedProblems }, use) => {
      const problems: string[] = []
      page.on('console', (m) => {
        if (m.type() !== 'error' && m.type() !== 'warning') return
        // Not problems: (1) the browser's own line for the 404 of a map data file that is not installed (the app probes
        // for it on purpose and falls back); (2) performance notes of the software WebGL used by headless Chromium.
        if (m.type() === 'error' && /status of 404/.test(m.text()) && m.location().url.includes('/tiles/')) return
        if (m.type() === 'warning' && m.text().includes('GL Driver Message')) return
        problems.push(`console.${m.type()}: ${m.text()}`)
      })
      page.on('pageerror', (e) => problems.push(`pageerror: ${e.message}`))
      page.on('requestfailed', (r) => {
        // Only these: a JS chunk or worker, a PMTiles file or a glyph file still loading when the test navigates away is
        // aborted by the browser. Any other failed request still fails the test.
        const abortedByNavigation = /\/_nuxt\/[^/?]+\.m?js$|\/tiles\/[^/?]+\.pmtiles$|\/map\/glyphs\//
        if (r.failure()?.errorText === 'net::ERR_ABORTED' && abortedByNavigation.test(r.url())) return
        problems.push(`requestfailed: ${r.url()}`)
      })
      page.on('request', (r) => {
        if (!r.url().startsWith(baseURL!)) problems.push(`off-origin request: ${r.url()}`)
      })
      await page.addInitScript(() => {
        const w = window as unknown as { __cspViolations: string[] }
        w.__cspViolations = []
        document.addEventListener('securitypolicyviolation', (e) => {
          w.__cspViolations.push(`${e.violatedDirective}: ${e.blockedURI}`)
        })
      })

      await use(undefined)

      const violations = await page
        .evaluate(() => (window as unknown as { __cspViolations?: string[] }).__cspViolations ?? [])
        .catch(() => [])
      expect(violations, 'securitypolicyviolation events').toEqual([])
      expect(
        problems.filter((p) => !allowedProblems?.test(p)),
        'console, page and network problems',
      ).toEqual([])
    },
    { auto: true },
  ],
})

export { expect }
