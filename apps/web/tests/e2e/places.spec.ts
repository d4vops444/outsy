import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { expect, PLACES, test } from './fixtures'

const SEARCH = '**/api/places/search'
// Only the places list: the language switcher is a list too.
const items = (page: Page) => page.getByRole('list', { name: /^(Places|Sítios)$/ }).getByRole('listitem')

test.describe('places list', () => {
  test('/en shows the three places nearest first, with the count and the distances', async ({ page }) => {
    await page.goto('/en')
    const rows = items(page)
    await expect(rows).toHaveCount(3)
    await expect(rows.nth(0)).toContainText('Miradouro do Sameiro')
    await expect(rows.nth(0)).toContainText('850 m')
    await expect(rows.nth(1)).toContainText('1.2 km')
    await expect(rows.nth(2)).toContainText('Bom Jesus')
    await expect(page.getByText('3 places within 5 km')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Map of places near Braga' })).toBeVisible()
  })

  test('the search is a POST with no coordinates in the URL and at most 3 decimals in the body', async ({ page }) => {
    const request = page.waitForRequest(SEARCH)
    await page.goto('/en')
    const req = await request
    expect(req.method()).toBe('POST')
    expect(new URL(req.url()).pathname).toBe('/api/places/search')
    expect(new URL(req.url()).search).toBe('')
    expect(new URL(req.url()).pathname).not.toMatch(/\d|lat|lon/)
    const body = req.postDataJSON() as Record<string, number>
    expect(body).toEqual({ lat: 41.55, lon: -8.427, radius_m: 5000, limit: 50 })
    for (const n of [body.lat, body.lon]) expect(String(n)).toMatch(/^-?\d+(\.\d{1,3})?$/)
    expect(Number.isInteger(body.radius_m)).toBe(true)
  })

  test('only one search per visit', async ({ page }) => {
    let searches = 0
    page.on('request', (r) => r.url().includes('/api/places/search') && searches++)
    await page.goto('/en')
    await expect(items(page)).toHaveCount(3)
    await page.waitForLoadState('networkidle') // a late second request would still be counted
    expect(searches).toBe(1)
  })

  test('a place name is shown as text, never as HTML', async ({ page }) => {
    await page.goto('/en')
    await expect(page.getByText(PLACES[1]!.name, { exact: false })).toBeVisible()
    await expect(items(page).locator('b')).toHaveCount(0)
  })

  test('no storage, cookie or hash is used for the places or the location', async ({ page, context }) => {
    await page.goto('/en')
    await expect(items(page)).toHaveCount(3)
    expect(await context.cookies()).toEqual([])
    const url = new URL(page.url())
    expect(url.search + url.hash).toBe('')
    const stored = await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }]))
    expect(stored).not.toMatch(/41\.|-8\.|Sameiro/)
  })

  test('switching to PT shows the list in Portuguese at /pt', async ({ page }) => {
    await page.goto('/en')
    await expect(items(page)).toHaveCount(3)
    await page.getByRole('link', { name: 'PT (Português)' }).click()
    await expect(page).toHaveURL(/\/pt$/)
    await expect(page.locator('html')).toHaveAttribute('lang', 'pt-PT')
    await expect(page.getByText('3 sítios num raio de 5 km')).toBeVisible()
    await expect(items(page)).toHaveCount(3)
    await expect(page.getByText('1,2 km')).toBeVisible()
  })

  test('an empty answer shows the empty state, in both languages', async ({ page }) => {
    await page.route(SEARCH, (route) => route.fulfill({ status: 200, json: { places: [] } }))
    await page.goto('/en')
    await expect(page.getByText("Nothing here yet. Either it's quiet, or we haven't reached this area.")).toBeVisible()
    await expect(items(page)).toHaveCount(0)
    await page.goto('/pt')
    await expect(page.getByText('Ainda nada por aqui. Ou é sossego, ou ainda não chegámos a esta zona.')).toBeVisible()
  })

  test('while the answer is pending, a loading message is announced', async ({ page }) => {
    let release!: () => void
    const gate = new Promise<void>((r) => (release = r))
    await page.route(SEARCH, async (route) => {
      await gate
      await route.fulfill({ status: 200, json: { places: PLACES } })
    })
    await page.goto('/en')
    // The map has its own status line while it loads: pick the list's.
    await expect(page.getByRole('status').filter({ hasText: 'Looking for places…' })).toHaveText('Looking for places…')
    release()
    await expect(items(page)).toHaveCount(3)
  })

  test.describe('API error', () => {
    // Only the browser's own log line for a 500 (a 404 or any other message still fails the test).
    test.use({ allowedProblems: /^console\.error: Failed to load resource: the server responded with a status of 500/ })

    test('a 500 shows the translated message by code and never the server message; Try again recovers', async ({
      page,
    }) => {
      let fail = true
      await page.route(SEARCH, (route) =>
        fail
          ? route.fulfill({ status: 500, json: { code: 'internal', message: 'SECRET server detail 41.5503' } })
          : route.fulfill({ status: 200, json: { places: PLACES } }),
      )
      await page.goto('/en')
      const alert = page.getByRole('alert')
      await expect(alert).toContainText('Something went wrong on our side. Please try again shortly.')
      expect(await page.content()).not.toContain('SECRET')
      fail = false
      const retry = page.getByRole('button', { name: 'Try again' })
      expect((await retry.boundingBox())!.height).toBeGreaterThanOrEqual(44)
      await retry.click()
      await expect(items(page)).toHaveCount(3)
      await expect(alert).toHaveCount(0)
      // The button is gone: focus must land on the list title, not fall back to <body> (WCAG 2.4.3).
      await expect(page.getByRole('heading', { name: 'Places', level: 2 })).toBeFocused()
    })

    test('the error message follows the language', async ({ page }) => {
      await page.route(SEARCH, (route) => route.fulfill({ status: 500, json: { code: 'internal', message: 'x' } }))
      await page.goto('/pt')
      await expect(page.getByRole('alert')).toContainText('Algo correu mal do nosso lado. Tenta daqui a pouco.')
    })

    test('an unknown code shows the generic message', async ({ page }) => {
      await page.route(SEARCH, (route) =>
        route.fulfill({ status: 500, json: { code: 'brand_new_code', message: 'server text' } }),
      )
      await page.goto('/en')
      await expect(page.getByRole('alert')).toHaveText(/Something went wrong\. Please try again\./)
      expect(await page.content()).not.toContain('server text')
    })
  })

  test.describe('network down', () => {
    // An aborted request is a "requestfailed" event: this test expects it.
    test.use({
      allowedProblems:
        /^requestfailed: \S+\/api\/places\/search$|^console\.error: Failed to load resource: net::ERR_CONNECTION_REFUSED$/,
    })

    test('shows the network message', async ({ page }) => {
      await page.route(SEARCH, (route) => route.abort('connectionrefused'))
      await page.goto('/en')
      await expect(page.getByRole('alert')).toContainText("We couldn't reach the server.")
    })
  })
})

test.describe('places list accessibility', () => {
  for (const path of ['/en', '/pt']) {
    test(`axe finds no violations on ${path} with the list loaded`, async ({ page }) => {
      await page.goto(path)
      await expect(items(page)).toHaveCount(3)
      const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([])
      expect(results.violations).toEqual([])
    })
  }

  test('axe finds no violations in the empty state', async ({ page }) => {
    await page.route(SEARCH, (route) => route.fulfill({ status: 200, json: { places: [] } }))
    await page.goto('/en')
    await expect(page.getByText('Nothing here yet.', { exact: false })).toBeVisible()
    const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
    expect(results.violations).toEqual([])
  })

  test('the list has no horizontal overflow', async ({ page }) => {
    await page.goto('/en')
    await expect(items(page)).toHaveCount(3)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0)
  })
})
