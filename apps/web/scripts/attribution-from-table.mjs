// Writes the terrain credits JSON that the map reads at runtime (/tiles/attribution.json), on stdout:
//
//   node scripts/attribution-from-table.mjs <table.md> [terrain.pmtiles] > ../../data/tiles/attribution.json
//
// - <table.md>: markdown with a "## Terrain" section and a pipe table (see attribution-table.mjs); the 3rd column
//   is the credit text. The file is local and never versioned.
// - [terrain.pmtiles]: optional; its metadata `attribution` (an HTML link) gives the credit of whoever produced the tiles.
// No dependencies, plain Node. The output is [{ "text": string, "href"?: string }], without duplicates.
import { closeSync, openSync, readFileSync, readSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { gunzipSync } from 'node:zlib'
import { parseAttributionTable } from './attribution-table.mjs'

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", copy: '©', nbsp: ' ' }

function decodeEntities(text) {
  return text
    .replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(Number(n)))
    .replace(/&#x([0-9a-f]+);/gi, (_, n) => String.fromCodePoint(Number.parseInt(n, 16)))
    .replace(/&([a-z]+);/gi, (m, name) => ENTITIES[name.toLowerCase()] ?? m)
}

/** One `<a href="https://...">Text</a>` (or plain text) to `{ text, href? }`; `href` only when it is https. */
export function htmlToCredit(html) {
  const link = html.match(/<a\s[^>]*?href\s*=\s*"([^"]*)"[^>]*>([\s\S]*?)<\/a>/i)
  const text = decodeEntities((link ? link[2] : html).replace(/<[^>]*>/g, '')).replace(/\s+/g, ' ').trim()
  if (text === '') return null
  const href = link ? decodeEntities(link[1]).trim() : ''
  try {
    return new URL(href).protocol === 'https:' ? { text, href } : { text }
  } catch {
    return { text }
  }
}

/** The `attribution` string of a PMTiles v3 file (HTML), or undefined. Reads only the header and the metadata. */
export function readPmtilesAttribution(path) {
  const fd = openSync(path, 'r')
  try {
    const header = Buffer.alloc(127)
    readSync(fd, header, 0, 127, 0)
    if (header.toString('latin1', 0, 7) !== 'PMTiles') throw new Error(`${path} is not a PMTiles file`)
    const offset = Number(header.readBigUInt64LE(24))
    const length = Number(header.readBigUInt64LE(32))
    const compression = header[97] // 1 none, 2 gzip
    if (compression !== 1 && compression !== 2) throw new Error(`unsupported metadata compression ${compression}`)
    const raw = Buffer.alloc(length)
    readSync(fd, raw, 0, length, offset)
    const json = JSON.parse((compression === 2 ? gunzipSync(raw) : raw).toString('utf8'))
    return typeof json.attribution === 'string' ? json.attribution : undefined
  } finally {
    closeSync(fd)
  }
}

/** Producer credit first (it carries the link), then one credit per table row; duplicates by text are dropped. */
export function buildAttribution(rows, tilesAttributionHtml) {
  const all = []
  const producer = tilesAttributionHtml ? htmlToCredit(tilesAttributionHtml) : null
  if (producer) all.push(producer)
  for (const row of rows) all.push({ text: row.credit })
  const seen = new Set()
  return all.filter((credit) => !seen.has(credit.text) && seen.add(credit.text))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    const [table, pmtiles] = process.argv.slice(2)
    if (!table) throw new Error('usage: node attribution-from-table.mjs <table.md> [terrain.pmtiles]')
    const rows = parseAttributionTable(readFileSync(table, 'utf8'))
    const credits = buildAttribution(rows, pmtiles ? readPmtilesAttribution(pmtiles) : undefined)
    process.stdout.write(`${JSON.stringify(credits, null, 2)}\n`)
  } catch (err) {
    console.error(`attribution-from-table: ${err.message}`)
    process.exit(1)
  }
}
