import AxeBuilder from '@axe-core/playwright'
import { expect, test } from './fixtures'

test.describe('first screen', () => {
  test('/en renders in English with the landmarks and the empty state', async ({ page }) => {
    await page.route('**/api/places/search', (route) => route.fulfill({ status: 200, json: { places: [] } }))
    await page.goto('/en')
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
    await expect(page.getByRole('banner')).toBeVisible()
    await expect(page.getByRole('main')).toBeVisible()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Outsy')
    await expect(page.getByText("Nothing here yet. Either it's quiet, or we haven't reached this area.")).toBeVisible()
    await expect(page.getByRole('region', { name: 'Map of places near Braga' })).toBeVisible()
  })

  test('/pt renders in European Portuguese', async ({ page }) => {
    await page.route('**/api/places/search', (route) => route.fulfill({ status: 200, json: { places: [] } }))
    await page.goto('/pt')
    await expect(page.locator('html')).toHaveAttribute('lang', 'pt-PT')
    await expect(page.getByText('Ainda nada por aqui. Ou é sossego, ou ainda não chegámos a esta zona.')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Mapa de sítios perto de Braga' })).toBeVisible()
  })

  test('the layout fits the viewport: panel on the left on desktop, sheet below the map on mobile', async ({
    page,
    viewport,
  }) => {
    await page.goto('/en')
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    expect(overflow).toBeLessThanOrEqual(0)
    const panel = (await page.locator('#places-title').boundingBox())!
    const map = (await page.getByRole('region', { name: 'Map of places near Braga' }).boundingBox())!
    if (viewport!.width >= 768) {
      expect(panel.x).toBeLessThan(map.x) // desktop: panel on the left, map on the right
      expect(map.x).toBeGreaterThanOrEqual(360)
    } else {
      expect(map.y).toBeLessThan(panel.y) // mobile: map on top, sheet below
    }
  })

  test('the URL carries no hash, query or coordinates, and there are no cookies', async ({ page, context }) => {
    await page.goto('/en')
    await expect(page.getByText('3 places within 5 km')).toBeVisible() // hydrated: the router has stored its scroll key
    expect(new URL(page.url()).search + new URL(page.url()).hash).toBe('')
    expect(await context.cookies()).toEqual([])
    const stored = await page.evaluate(() => [
      ...Object.keys(localStorage).map((k) => `local:${k}`),
      ...Object.keys(sessionStorage).map((k) => `session:${k}`),
      ...document.cookie.split('; ').filter(Boolean).map((c) => `cookie:${c.split('=')[0]}`),
    ])
    // vue-router keeps scroll offsets (no location data). Nothing else may be stored.
    expect(stored).toEqual(['session:vue-router:scroll'])
  })

  test('the page asks for a favicon that exists', async ({ page, request }) => {
    await page.goto('/en')
    const href = await page.locator('link[rel="icon"]').getAttribute('href')
    expect(href).toBe('/favicon.svg')
    expect((await request.get(href!)).status()).toBe(200)
  })
})

test.describe('language', () => {
  test('the switcher goes EN -> PT -> EN with full accessible names, and keeps <html lang> in sync', async ({
    page,
  }) => {
    await page.goto('/en')
    const en = page.getByRole('link', { name: 'EN (English)' })
    const pt = page.getByRole('link', { name: 'PT (Português)' })
    await expect(en).toHaveText('EN')
    await expect(pt).toHaveText('PT')
    await expect(pt).toHaveAttribute('lang', 'pt-PT')
    await expect(pt).toHaveAttribute('href', '/pt')
    await expect(en).toHaveAttribute('href', '/en')
    await pt.click()
    await expect(page).toHaveURL(/\/pt$/)
    await expect(page.locator('html')).toHaveAttribute('lang', 'pt-PT')
    await expect(page.getByRole('navigation', { name: 'Língua' })).toBeVisible()
    await en.click()
    await expect(page).toHaveURL(/\/en$/)
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  })

  test('/ goes to /en for an English browser', async ({ page }) => {
    await page.goto('/')
    await expect(page).toHaveURL(/\/en$/)
  })

  test.describe('browser in Portuguese', () => {
    test.use({ locale: 'pt-PT' })

    test('/ goes to /pt, and choosing EN sticks without any cookie', async ({ page, context }) => {
      await page.goto('/')
      await expect(page).toHaveURL(/\/pt$/)
      await expect(page.locator('html')).toHaveAttribute('lang', 'pt-PT')
      await page.getByRole('link', { name: 'EN (English)' }).click()
      await expect(page).toHaveURL(/\/en$/)
      await expect(page.locator('html')).toHaveAttribute('lang', 'en')
      await page.reload()
      await expect(page).toHaveURL(/\/en$/)
      expect(await context.cookies()).toEqual([])
    })
  })

  test('"//host" is never turned into a redirect to another site (no open redirect)', async ({ request, baseURL }) => {
    for (const lang of ['pt-PT', 'en-US']) {
      const res = await request.get(`${baseURL}//example.org`, { headers: { 'Accept-Language': lang }, maxRedirects: 0 })
      const location = res.headers()['location'] ?? ''
      expect(location.startsWith('//'), `Location: ${location}`).toBe(false)
      if (location) expect(new URL(location, baseURL).origin).toBe(new URL(baseURL!).origin)
    }
  })
})

test.describe('security headers (production build)', () => {
  test('the document carries the CSP and the other headers, and sets no cookie', async ({ request }) => {
    const res = await request.get('/en')
    const h = res.headers()
    const csp = h['content-security-policy']!
    expect(csp).toContain("default-src 'none'")
    expect(csp).toContain("connect-src 'self'")
    expect(csp).toContain("worker-src 'self' blob:")
    expect(csp).toContain("frame-ancestors 'none'")
    expect(csp).toMatch(/style-src 'self'(;|$)/)
    expect(csp).not.toContain('unsafe-inline')
    expect(csp).not.toContain('unsafe-eval')
    const scriptSrc = csp.split(';').find((d) => d.trim().startsWith('script-src '))!
    expect(scriptSrc).toContain("'nonce-")
    expect(scriptSrc).not.toContain('strict-dynamic')
    expect(scriptSrc).not.toContain('https:')
    expect(scriptSrc).not.toContain('*')
    expect(h['permissions-policy']).toContain('geolocation=()')
    expect(h['permissions-policy']).toContain('camera=()')
    expect(h['permissions-policy']).toContain('microphone=()')
    expect(h['x-content-type-options']).toBe('nosniff')
    expect(h['referrer-policy']).toBe('no-referrer')
    expect(h['cross-origin-opener-policy']).toBe('same-origin')
    expect(h['cross-origin-embedder-policy']).toBeUndefined()
    expect(h['strict-transport-security']).toBeUndefined() // HSTS belongs to the HTTPS proxy
    expect(h['set-cookie']).toBeUndefined()
  })

  test('/pt carries the same headers, and static assets carry no COEP', async ({ request }) => {
    const res = await request.get('/pt')
    expect(res.headers()['content-security-policy']).toContain("default-src 'none'")
    expect(res.headers()['cross-origin-embedder-policy']).toBeUndefined()
    const html = await res.text()
    const asset = html.match(/(?:href|src)="(\/_nuxt\/[^"]+)"/)![1]!
    const assetRes = await request.get(asset)
    expect(assetRes.status()).toBe(200)
    expect(assetRes.headers()['cross-origin-embedder-policy']).toBeUndefined()
  })
})

test.describe('accessibility', () => {
  for (const path of ['/en', '/pt']) {
    test(`axe finds no violations on ${path}`, async ({ page }) => {
      await page.goto(path)
      const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([])
      expect(results.violations).toEqual([])
    })
  }

  test('the language links are reachable with Tab, have a visible focus and are at least 44 px', async ({ page }) => {
    await page.goto('/en')
    await page.keyboard.press('Tab')
    const en = page.getByRole('link', { name: 'EN (English)' })
    const pt = page.getByRole('link', { name: 'PT (Português)' })
    await expect(en).toBeFocused()
    const outline = await en.evaluate((el) => getComputedStyle(el).outlineStyle)
    expect(outline).not.toBe('none')
    await page.keyboard.press('Tab')
    await expect(pt).toBeFocused()
    for (const link of [en, pt]) {
      const box = (await link.boundingBox())!
      expect(box.width).toBeGreaterThanOrEqual(44)
      expect(box.height).toBeGreaterThanOrEqual(44)
    }
  })
})
