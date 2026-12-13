import { readFileSync } from 'node:fs'
import { expect, test } from './fixtures'
// @ts-expect-error plain .mjs script without type declarations
import { parseAttributionTable } from '../../scripts/attribution-table.mjs'

// The terrain credits are a licence obligation. The real table lives outside the repository, so this test only
// runs where it is available: set ATTRIBUTION_TABLE to the markdown file (the same one attribution-from-table.mjs reads).
//   ATTRIBUTION_TABLE=/path/to/table.md E2E_BASE_URL=http://127.0.0.1:3000 npx playwright test attribution
// E2E_BASE_URL must be a server that serves /tiles (the dev server with data/tiles mounted, see README "Map").
// Without the table the test is skipped, unless REQUIRE_ATTRIBUTION=1 (set it in the release checks): then it FAILS.
const tablePath = process.env.ATTRIBUTION_TABLE
const required = process.env.REQUIRE_ATTRIBUTION === '1'

test.describe('terrain credits', () => {
  test.skip(!tablePath && !required, 'ATTRIBUTION_TABLE is not set: the credits table is not available here (set REQUIRE_ATTRIBUTION=1 to make this a failure)')

  test('the visible map text has OpenStreetMap and EVERY credit of the table', async ({ page }) => {
    if (!tablePath) throw new Error('REQUIRE_ATTRIBUTION=1 but ATTRIBUTION_TABLE is not set')
    const credits = (parseAttributionTable(readFileSync(tablePath, 'utf8')) as { credit: string }[]).map((row) => row.credit)
    expect(credits.length).toBeGreaterThan(0)

    await page.goto('/en')
    await expect(page.locator('canvas.maplibregl-canvas')).toBeVisible()
    // Compact on a phone: open the panel first (on a PC it is already open).
    const toggle = page.getByRole('button', { name: 'Map credits and licences' })
    if (await toggle.isVisible()) await toggle.click()
    const panel = page.locator('#map-credits')
    await expect(panel).toBeVisible()

    // toContainText compares the visible text with whitespace normalised; the message names the missing credit.
    await expect(panel, 'OpenStreetMap credit').toContainText('OpenStreetMap')
    for (const credit of credits) await expect(panel, `missing credit: ${credit}`).toContainText(credit)
  })
})
