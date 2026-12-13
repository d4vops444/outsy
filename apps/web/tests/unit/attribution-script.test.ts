import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'
import { afterAll, describe, expect, it } from 'vitest'
// @ts-expect-error plain .mjs script without type declarations
import { buildAttribution, htmlToCredit, readPmtilesAttribution } from '../../scripts/attribution-from-table.mjs'
// @ts-expect-error plain .mjs script without type declarations
import { parseAttributionTable } from '../../scripts/attribution-table.mjs'

// An INVENTED table: no real source, producer or licence text is ever written in the repository.
const TABLE = `# Sources

Some intro.

## Basemap

| id | name | producer |
|----|------|----------|
| x  | y    | Not this one |

## Terrain sources (snapshot)

| id | name | producer (verbatim) | licence | resolution (m) | access year |
|----|------|---------------------|---------|----------------|-------------|
| a1 | Alpha | Example Source A | Example Licence 1 | 30 | 2026 |
| b2 | Beta  | Example Source B \\| with a pipe | Example Licence 2 | 10 | 2025 |
| c3 | Gamma | Example Source A | Example Licence 1 | 5 | 2026 |

## Something else

| id | name | producer |
|----|------|----------|
| z | z | Not this either |
`

describe('parseAttributionTable', () => {
  it('reads the rows of the Terrain section only, the credit being the 3rd column', () => {
    const rows = parseAttributionTable(TABLE)
    expect(rows.map((r: { credit: string }) => r.credit)).toEqual(['Example Source A', 'Example Source B | with a pipe', 'Example Source A'])
    expect(rows[0]).toEqual({ id: 'a1', name: 'Alpha', credit: 'Example Source A', licence: 'Example Licence 1', resolution: '30', year: '2026' })
  })

  it('accepts Windows line endings', () => {
    expect(parseAttributionTable(TABLE.replace(/\n/g, '\r\n'))).toHaveLength(3)
  })

  it.each([
    ['no Terrain section', '## Basemap\n\n| a | b | c |\n|---|---|---|\n| 1 | 2 | 3 |\n'],
    ['a Terrain section without a table', '## Terrain\n\nNothing here.\n'],
    ['a table with a header only', '## Terrain\n\n| id | name | producer |\n|---|---|---|\n'],
    ['a row with an empty credit', '## Terrain\n\n| id | name | producer |\n|---|---|---|\n| a | b |  |\n'],
  ])('fails loudly on %s', (_name, markdown) => {
    expect(() => parseAttributionTable(markdown)).toThrow()
  })
})

describe('htmlToCredit', () => {
  it('extracts the text and the https link of an anchor', () => {
    expect(htmlToCredit('<a href="https://example.org/credit">© Example Producer</a>')).toEqual({
      text: '© Example Producer',
      href: 'https://example.org/credit',
    })
  })

  it('decodes entities and drops other tags', () => {
    expect(htmlToCredit('<a href="https://example.org/?a=1&amp;b=2"><b>Example &amp; Sons</b> &copy; 2026</a>')).toEqual({
      text: 'Example & Sons © 2026',
      href: 'https://example.org/?a=1&b=2',
    })
  })

  it('drops a link that is not https, and accepts plain text', () => {
    expect(htmlToCredit('<a href="http://example.org">Example</a>')).toEqual({ text: 'Example' })
    expect(htmlToCredit('<a href="javascript:alert(1)">Example</a>')).toEqual({ text: 'Example' })
    expect(htmlToCredit('Plain Example')).toEqual({ text: 'Plain Example' })
  })

  it('gives null when there is no text', () => {
    expect(htmlToCredit('<a href="https://example.org"></a>')).toBeNull()
  })
})

describe('buildAttribution', () => {
  const rows = parseAttributionTable(TABLE)

  it('puts the producer first, then one credit per row, without duplicates', () => {
    const out = buildAttribution(rows, '<a href="https://example.org/p">Example Producer</a>')
    expect(out).toEqual([
      { text: 'Example Producer', href: 'https://example.org/p' },
      { text: 'Example Source A' },
      { text: 'Example Source B | with a pipe' },
    ])
  })

  it('works without a PMTiles file', () => {
    expect(buildAttribution(rows, undefined)).toEqual([{ text: 'Example Source A' }, { text: 'Example Source B | with a pipe' }])
  })
})

describe('readPmtilesAttribution', () => {
  const dir = mkdtempSync(join(tmpdir(), 'outsy-pmtiles-'))
  afterAll(() => rmSync(dir, { recursive: true, force: true }))

  // A minimal PMTiles v3 file: 127-byte header, then the JSON metadata. Only the fields the script reads are filled.
  function fake(name: string, json: string, compression: 1 | 2) {
    const metadata = compression === 2 ? gzipSync(json) : Buffer.from(json)
    const header = Buffer.alloc(127)
    header.write('PMTiles', 0, 'latin1')
    header[7] = 3
    header.writeBigUInt64LE(127n, 24) // metadata offset
    header.writeBigUInt64LE(BigInt(metadata.length), 32) // metadata length
    header[97] = compression
    const path = join(dir, name)
    writeFileSync(path, Buffer.concat([header, metadata]))
    return path
  }

  const meta = JSON.stringify({ attribution: '<a href="https://example.org/p">Example Producer</a>' })

  it('reads the attribution from gzip metadata (compression byte 2)', () => {
    expect(readPmtilesAttribution(fake('gz.pmtiles', meta, 2))).toBe('<a href="https://example.org/p">Example Producer</a>')
  })

  it('reads the attribution from uncompressed metadata (compression byte 1)', () => {
    expect(readPmtilesAttribution(fake('raw.pmtiles', meta, 1))).toContain('Example Producer')
  })

  it('gives undefined when the metadata has no attribution', () => {
    expect(readPmtilesAttribution(fake('none.pmtiles', '{}', 2))).toBeUndefined()
  })

  it('refuses a file that is not PMTiles', () => {
    const path = join(dir, 'bad.pmtiles')
    writeFileSync(path, Buffer.alloc(200))
    expect(() => readPmtilesAttribution(path)).toThrow(/not a PMTiles/)
  })
})
