import AxeBuilder from '@axe-core/playwright'
import type { APIRequestContext, Page } from '@playwright/test'
import { expect, PLACES, test } from './fixtures'

const SEARCH = '**/api/places/search'
const MAP_NAME = { en: 'Map of places near Braga', pt: 'Mapa de sítios perto de Braga' }
const canvas = (page: Page) => page.locator('canvas.maplibregl-canvas')
// Software WebGL on a busy machine is slow: the map gets a generous wait.
const canvasReady = (page: Page) => expect(canvas(page)).toBeVisible({ timeout: 20_000 })
// mapView.ts sets these on the map container: idle = camera stopped and drawn; placesRendered = our places on screen.
const mapHost = (page: Page) => page.locator('[data-map-idle]')
const idle = (page: Page) => expect(mapHost(page)).toHaveAttribute('data-map-idle', 'true', { timeout: 20_000 })
const items = (page: Page) => page.getByRole('list', { name: /^(Places|Sítios)$/ }).getByRole('listitem')

// With map data installed (E2E_BASE_URL pointing at a server that serves /tiles) the "no data" tests do not apply,
// and the terrain tests do. In CI the folder is empty, so the app must fall back.
async function tilesInstalled(request: APIRequestContext) {
  const res = await request.fetch('/tiles/basemap.pmtiles', { headers: { range: 'bytes=0-6' } })
  return res.status() < 400 && (await res.text()).startsWith('PMTiles')
}

async function dragMap(page: Page) {
  const box = (await canvas(page).boundingBox())!
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x - 120, y + 40, { steps: 8 })
  await page.mouse.up()
}

test.describe('map', () => {
  test('MapLibre and PMTiles are a lazy chunk: not in the initial scripts, loaded after hydration', async ({ page, request }) => {
    const MARKER = 'maplibre_preloaded_worker_pool' // a string literal only the MapLibre bundle contains
    const html = await (await request.get('/en')).text()
    // What the page loads at once: <script src> and modulepreload (a prefetch hint for the lazy chunk does not count).
    const initial = [...html.matchAll(/<(script|link)\b[^>]*>/g)]
      .filter(([tag, name]) => (name === 'script' ? /\bsrc=/.test(tag!) : /rel="modulepreload"/.test(tag!)))
      .map(([tag]) => /(?:src|href)="(\/_nuxt\/[^"]+)"/.exec(tag!)?.[1])
      .filter((url): url is string => !!url)
    expect(initial.length).toBeGreaterThan(0)
    for (const url of initial) expect(await (await request.get(url)).text(), url).not.toContain(MARKER)

    const lateScripts: string[] = []
    page.on('response', (r) => r.url().endsWith('.js') && lateScripts.push(r.url()))
    await page.goto('/en')
    await canvasReady(page)
    const bodies = await Promise.all(lateScripts.map(async (url) => (await request.get(url)).text()))
    expect(bodies.some((text) => text.includes(MARKER))).toBe(true)
  })

  test('the map region has its label, the canvas is a labelled map, and the zoom buttons are translated 44 px targets', async ({ page }) => {
    await page.goto('/en')
    await expect(page.getByRole('region', { name: MAP_NAME.en })).toBeVisible()
    await canvasReady(page)
    await expect(canvas(page)).toHaveAttribute('aria-label', 'Map')
    // Zoom buttons and compass: 44 px targets, translated.
    for (const name of ['Zoom in', 'Zoom out']) {
      const box = (await page.getByRole('button', { name }).boundingBox())!
      expect(box.width).toBeGreaterThanOrEqual(44)
      expect(box.height).toBeGreaterThanOrEqual(44)
    }
  })

  test('the MapLibre controls follow the language', async ({ page }) => {
    await page.goto('/pt')
    await expect(page.getByRole('region', { name: MAP_NAME.pt })).toBeVisible()
    await expect(canvas(page)).toHaveAttribute('aria-label', 'Mapa')
    await expect(page.getByRole('button', { name: 'Aumentar' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Diminuir' })).toBeVisible()
  })

  test('without map data: a line "Map data not installed" with a link, the map and the list still work', async ({ page, request }) => {
    test.skip(await tilesInstalled(request), 'map data is installed on this server: the fallback does not apply')
    await page.goto('/en')
    await expect(page.getByText('Map data not installed.')).toBeVisible()
    const link = page.getByRole('link', { name: 'How to install it' })
    await expect(link).toHaveAttribute('href', /^https:\/\/github\.com\/.+\/apps\/web\/README\.md#map$/)
    await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    await canvasReady(page) // Charcoal background with our places on top
    await expect(items(page)).toHaveCount(3)
    await page.goto('/pt')
    await expect(page.getByText('Dados do mapa não instalados.')).toBeVisible()
  })

  test('without WebGL: a text message, no canvas, and the list keeps working', async ({ page }) => {
    await page.addInitScript(() => {
      const original = HTMLCanvasElement.prototype.getContext
      HTMLCanvasElement.prototype.getContext = function (this: HTMLCanvasElement, type: string, ...rest: unknown[]) {
        return /webgl/.test(type) ? null : (original as (...a: unknown[]) => unknown).call(this, type, ...rest)
      } as typeof original
    })
    await page.goto('/en')
    await expect(page.getByText("This browser can't draw the map")).toBeVisible()
    await expect(canvas(page)).toHaveCount(0)
    await expect(items(page)).toHaveCount(3)
    const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
    expect(results.violations).toEqual([])
  })
})

test.describe('search this area', () => {
  test('appears only after the user moves the map; hides while searching; sends at most 3 decimals', async ({ page }) => {
    let release!: () => void
    const gate = new Promise<void>((r) => (release = r))
    const bodies: Record<string, number>[] = []
    await page.route(SEARCH, async (route) => {
      bodies.push(route.request().postDataJSON() as Record<string, number>)
      if (bodies.length > 1) await gate // the first (initial) search answers at once, the second waits
      await route.fulfill({ status: 200, json: { places: PLACES } })
    })

    await page.goto('/en')
    await expect(items(page)).toHaveCount(3)
    await canvasReady(page)
    const button = page.getByRole('button', { name: 'Search this area' })
    await expect(button).toHaveCount(0) // nothing moved yet: the initial search, then silence

    await dragMap(page)
    await expect(button).toBeVisible()
    expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)

    await button.click()
    await expect(button).toHaveCount(0) // hidden while the search runs
    await expect.poll(() => bodies.length).toBe(2)
    const body = bodies[1]!
    expect(Object.keys(body).sort()).toEqual(['lat', 'limit', 'lon', 'radius_m'])
    for (const n of [body.lat!, body.lon!]) expect(String(n)).toMatch(/^-?\d+(\.\d{1,3})?$/)
    expect(body).not.toEqual(bodies[0]) // it is the new centre, not the old one
    expect(body.radius_m).toBe(5000)
    expect(body.limit).toBe(50)

    release()
    await expect(items(page)).toHaveCount(3)
    await expect(button).toHaveCount(0) // no new movement: no button
    await expect(canvas(page)).toBeFocused() // focus stays in the map, not on <body>
  })

  test('the URL never gets a hash, a query or coordinates, and nothing is stored', async ({ page, context }) => {
    await page.goto('/en')
    await canvasReady(page)
    await dragMap(page)
    await page.getByRole('button', { name: 'Zoom in' }).click()
    await idle(page) // the zoom animation has ended
    const url = new URL(page.url())
    expect(url.search + url.hash).toBe('')
    expect(url.pathname).toBe('/en')
    expect(await context.cookies()).toEqual([])
    const stored = await page.evaluate(() => [
      ...Object.keys(localStorage).map((k) => `local:${k}`),
      ...Object.keys(sessionStorage).map((k) => `session:${k}`),
    ])
    expect(stored).toEqual(['session:vue-router:scroll'])
  })

  test('in Portuguese the button says "Pesquisar esta zona"', async ({ page }) => {
    await page.goto('/pt')
    await canvasReady(page)
    await dragMap(page)
    await expect(page.getByRole('button', { name: 'Pesquisar esta zona' })).toBeVisible()
  })
})

test.describe('list and map', () => {
  test('the places are drawn on the map, and a list item centres the map on its place', async ({ page }) => {
    await page.goto('/en')
    await canvasReady(page)
    await idle(page)
    // queryRenderedFeatures: the place 2 (the Se, about 100 m from the centre) is on screen; Bom Jesus (4.8 km away) is not.
    await expect(mapHost(page)).toHaveAttribute('data-places-rendered', /(^|,)2(,|$)/)
    expect(await mapHost(page).getAttribute('data-places-rendered')).not.toMatch(/(^|,)3(,|$)/)
    await items(page).getByRole('button').nth(2).click() // Bom Jesus
    await expect(mapHost(page)).toHaveAttribute('data-places-rendered', /(^|,)3(,|$)/, { timeout: 20_000 })
  })

  test('a list item selects the place (aria-current), another one moves the selection', async ({ page }) => {
    await page.goto('/en')
    await canvasReady(page)
    const rows = items(page).getByRole('button')
    await expect(rows).toHaveCount(3)
    for (const row of await rows.all()) expect(await row.getAttribute('aria-current')).toBeNull()
    await rows.nth(0).click()
    await expect(rows.nth(0)).toHaveAttribute('aria-current', 'true')
    expect((await rows.nth(0).boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await rows.nth(2).click()
    await expect(rows.nth(2)).toHaveAttribute('aria-current', 'true')
    await expect(rows.nth(0)).not.toHaveAttribute('aria-current', 'true')
  })

  test('the keyboard reaches the map, with a visible focus', async ({ page }) => {
    await page.goto('/en')
    await canvasReady(page)
    for (let i = 0; i < 30; i++) {
      await page.keyboard.press('Tab')
      if (await canvas(page).evaluate((el) => el === document.activeElement)) break
    }
    await expect(canvas(page)).toBeFocused()
    const outline = await canvas(page).evaluate((el) => getComputedStyle(el).outlineStyle)
    expect(outline).not.toBe('none')
  })
})

test.describe('map accessibility', () => {
  for (const path of ['/en', '/pt']) {
    test(`axe finds no violations on ${path} with the map loaded and the credits open`, async ({ page }) => {
      await page.goto(path)
      await canvasReady(page)
      await expect(items(page)).toHaveCount(3)
      const toggle = page.getByRole('button', { name: /^(Map credits and licences|Créditos e licenças do mapa)$/ })
      if (await toggle.isVisible()) {
        expect((await toggle.boundingBox())!.width).toBeGreaterThanOrEqual(44)
        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-expanded', 'true')
      }
      await expect(page.getByRole('link', { name: '© OpenStreetMap contributors' })).toBeVisible()
      const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
      expect(results.violations).toEqual([]) // none at all, so none serious or critical either
    })
  }

  test('the credits are a compact "i" button at every size: closed at first, all credits inside after one click', async ({ page }) => {
    await page.goto('/en')
    await canvasReady(page)
    const osm = page.getByRole('link', { name: '© OpenStreetMap contributors' })
    const toggle = page.getByRole('button', { name: 'Map credits and licences' })
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    const box = (await toggle.boundingBox())!
    expect(box.width).toBeGreaterThanOrEqual(44)
    expect(box.height).toBeGreaterThanOrEqual(44)
    await expect(osm).toBeHidden()
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
    await expect(osm).toBeVisible()
    await expect(osm).toHaveAttribute('href', 'https://www.openstreetmap.org/copyright')
    await expect(osm).toHaveAttribute('rel', 'noopener noreferrer')
    await expect(page.getByRole('link', { name: 'MapLibre' })).toBeVisible()
    await expect(page.locator('#map-credits')).toBeFocused() // focus moves to the credits
    await toggle.click()
    await expect(osm).toBeHidden()
  })

  test('the credits close with Esc (focus goes back to the button) and with a click outside', async ({ page }) => {
    await page.goto('/en')
    await canvasReady(page)
    const osm = page.getByRole('link', { name: '© OpenStreetMap contributors' })
    const toggle = page.getByRole('button', { name: 'Map credits and licences' })
    await toggle.click()
    await expect(osm).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(osm).toBeHidden()
    await expect(toggle).toBeFocused()
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')

    await toggle.click()
    await expect(osm).toBeVisible()
    await page.getByRole('heading', { name: 'Places', level: 2 }).click() // outside the map
    await expect(osm).toBeHidden()
    await toggle.click()
    await expect(osm).toBeVisible()
    await canvas(page).click({ position: { x: 100, y: 10 } }) // the map itself (top edge: the open credits cover the middle on a phone)
    await expect(osm).toBeHidden()
  })
})

test.describe('places panel', () => {
  test('hides and shows the places (side panel on a PC, bottom sheet on a phone), keeping the toggle reachable', async ({ page, viewport }) => {
    await page.goto('/en')
    await canvasReady(page)
    const wide = viewport!.width >= 768
    const toggle = page.getByRole('button', { name: /^(Hide|Show) places$/ }).locator('visible=true')
    await expect(toggle).toHaveCount(1) // the PC tab or the phone handle, never both
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
    const box = (await toggle.boundingBox())!
    expect(box.width).toBeGreaterThanOrEqual(44)
    expect(box.height).toBeGreaterThanOrEqual(44)
    await expect(items(page)).toHaveCount(3)
    const mapBefore = (await page.getByRole('region', { name: MAP_NAME.en }).boundingBox())!

    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await expect(toggle).toHaveAccessibleName('Show places')
    await expect(page.getByRole('heading', { name: 'Places', level: 2 })).toBeHidden() // out of the page, so out of the Tab order too
    const mapAfter = (await page.getByRole('region', { name: MAP_NAME.en }).boundingBox())!
    if (wide) expect(mapAfter.width).toBeGreaterThan(mapBefore.width)
    else expect(mapAfter.height).toBeGreaterThan(mapBefore.height)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0)

    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
    await expect(items(page)).toHaveCount(3)
    await expect(items(page).first()).toBeVisible()
  })

  test('the cards show the category icon, the name and the distance; a card selects its place', async ({ page }) => {
    await page.goto('/en')
    const first = items(page).first()
    await expect(first.locator('svg[aria-hidden="true"]')).toHaveCount(1)
    await expect(first).toContainText('Miradouro do Sameiro')
    await expect(first).toContainText('850 m')
    // Category "other" has an icon but no label: the contract has no category yet (see README).
    await expect(first).not.toContainText('Other')
    await first.getByRole('button').click()
    await expect(first.getByRole('button')).toHaveAttribute('aria-current', 'true')
  })
})

test.describe('terrain needs credits', () => {
  const FAKE_CREDITS = [{ text: 'Example Source A' }, { text: 'Example Source B', href: 'https://example.org/credit' }]

  test('with valid credits the terrain is requested and the credits are shown', async ({ page, request }) => {
    test.skip(!(await tilesInstalled(request)), 'needs map data: run against a server that serves /tiles (E2E_BASE_URL)')
    await page.route('**/tiles/attribution.json', (route) => route.fulfill({ status: 200, json: FAKE_CREDITS }))
    const terrain: string[] = []
    page.on('request', (r) => r.url().includes('/tiles/terrain.pmtiles') && terrain.push(r.url()))
    await page.goto('/en')
    await canvasReady(page)
    await expect.poll(() => terrain.length).toBeGreaterThan(1) // the probe, then the tiles
    const toggle = page.getByRole('button', { name: 'Map credits and licences' })
    if (await toggle.isVisible()) await toggle.click()
    await expect(page.getByText('Example Source A')).toBeVisible()
  })

  for (const [name, body] of [
    ['an empty list', '[]'],
    ['a wrong shape', '{"text":"x"}'],
    ['a credit without text', '[{"href":"https://example.org"}]'],
    ['not JSON', 'not json'],
  ] as const) {
    test(`with ${name} there is no terrain at all: only the probe touches the file`, async ({ page, request }) => {
      test.skip(!(await tilesInstalled(request)), 'needs map data: run against a server that serves /tiles (E2E_BASE_URL)')
      await page.route('**/tiles/attribution.json', (route) => route.fulfill({ status: 200, body, contentType: 'application/json' }))
      const terrain: string[] = []
      const basemap: string[] = []
      page.on('request', (r) => {
        if (r.url().includes('/tiles/terrain.pmtiles')) terrain.push(r.url())
        if (r.url().includes('/tiles/basemap.pmtiles')) basemap.push(r.url())
      })
      await page.goto('/en')
      await canvasReady(page)
      // First wait until the map really asks for basemap tiles (more than the probe): only then is "no terrain request" meaningful.
      await expect.poll(() => basemap.length).toBeGreaterThan(1)
      expect(terrain.length).toBeLessThanOrEqual(1) // the "is it installed?" probe, never a tile request
    })
  }
})
