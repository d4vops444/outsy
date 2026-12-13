import { randomBytes } from 'node:crypto'
import { gzipSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
// @ts-expect-error plain .mjs script without type declarations
import { BUDGET_BYTES, initialJsGzipBytes, withinBudget } from '../../scripts/check-bundle.mjs'

const files: Record<string, Buffer> = {
  '/_nuxt/entry.js': Buffer.from('a'.repeat(1000)),
  '/_nuxt/shared.js': Buffer.from('b'.repeat(1000)),
  '/_nuxt/map.js': Buffer.from('c'.repeat(1000)),
}
const read = (url: string) => files[url]!
const gz = (url: string) => gzipSync(files[url]!).length

// Shape of the Nuxt SSR output: entry script, modulepreload for static imports,
// prefetch for lazy chunks, CSS (not JS) and an inline payload script.
const html = `<!DOCTYPE html><html><head>
<link rel="stylesheet" href="/_nuxt/entry.css">
<link rel="modulepreload" as="script" crossorigin href="/_nuxt/shared.js" integrity="sha384-x">
<link rel="prefetch" as="script" crossorigin href="/_nuxt/map.js">
<script type="module" src="/_nuxt/entry.js" crossorigin nonce="n"></script>
</head><body><script type="application/json" id="__NUXT_DATA__">[1]</script></body></html>`

describe('initialJsGzipBytes', () => {
  it('counts the entry script and the modulepreload chunks, not the prefetched lazy chunk', () => {
    expect(initialJsGzipBytes(html, read)).toBe(gz('/_nuxt/entry.js') + gz('/_nuxt/shared.js'))
  })

  it('counts a chunk listed twice only once', () => {
    const twice = html.replace('</head>', '<link rel="modulepreload" href="/_nuxt/shared.js"></head>')
    expect(initialJsGzipBytes(twice, read)).toBe(initialJsGzipBytes(html, read))
  })

  it('counts inline executable scripts but not JSON data', () => {
    const inline = 'window.__x = ' + JSON.stringify('q'.repeat(500))
    const withInline = html.replace('</head>', `<script nonce="n">${inline}</script></head>`)
    expect(initialJsGzipBytes(withInline, read)).toBe(
      initialJsGzipBytes(html, read) + gzipSync(Buffer.from(inline)).length,
    )
  })
})

describe('withinBudget', () => {
  it('accepts a page just under the limit and rejects one just over it', () => {
    expect(withinBudget(BUDGET_BYTES)).toBe(true)
    expect(withinBudget(BUDGET_BYTES + 1)).toBe(false)
  })

  it('rejects a real page whose incompressible script is over the limit', () => {
    // Random bytes do not compress, so the gzip size is about the raw size.
    const big = { '/_nuxt/big.js': randomBytes(BUDGET_BYTES + 10_000) }
    const page = '<script type="module" src="/_nuxt/big.js"></script>'
    const bytes = initialJsGzipBytes(page, (url: string) => big[url as keyof typeof big])
    expect(withinBudget(bytes)).toBe(false)
  })
})

describe('initialJsGzipBytes on a page without scripts', () => {
  it('throws instead of reporting 0 KB (a broken parser must not pass the budget)', () => {
    expect(() => initialJsGzipBytes('<html><body>no scripts</body></html>', read)).toThrow(/no script/i)
  })
})
