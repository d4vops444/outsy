import { expect, test as base } from '@playwright/test'

// Every test fails on: a console error or warning, a page error, a securitypolicyviolation
// event, a failed request, or any request that leaves our own origin (ADR 0007).
export const test = base.extend<{ guard: undefined }>({
  guard: [
    async ({ page, baseURL }, use) => {
      const problems: string[] = []
      page.on('console', (m) => {
        if (m.type() === 'error' || m.type() === 'warning') problems.push(`console.${m.type()}: ${m.text()}`)
      })
      page.on('pageerror', (e) => problems.push(`pageerror: ${e.message}`))
      page.on('requestfailed', (r) => problems.push(`requestfailed: ${r.url()}`))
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
      expect(problems, 'console, page and network problems').toEqual([])
    },
    { auto: true },
  ],
})

export { expect }
