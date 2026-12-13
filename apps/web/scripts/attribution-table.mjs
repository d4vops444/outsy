// Reads the terrain sources table of a markdown file. Shared by attribution-from-table.mjs (which writes
// /tiles/attribution.json) and the e2e test tests/e2e/attribution.spec.ts (which checks the credits are visible).
//
// The table lives under a heading that starts with "## Terrain". Its columns are
//   id | name | producer (verbatim) | licence | resolution (m) | access year
// and the credit text is the 3rd column (the producer, verbatim). The file itself is local and never versioned.

/** Splits a table row on `|` that are not escaped (`\|` stays inside the cell and loses its backslash). */
function cells(line) {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split(/(?<!\\)\|/)
    .map((cell) => cell.replace(/\\\|/g, '|').trim())
}

const isSeparator = (line) => /^[\s|:-]+$/.test(line) && line.includes('---')

/**
 * @param {string} markdown
 * @returns {{ id: string, name: string, credit: string, licence: string, resolution: string, year: string }[]} one item per table row
 * @throws when there is no "## Terrain" section, no table in it, or a row without a credit
 */
export function parseAttributionTable(markdown) {
  const lines = markdown.split(/\r?\n/)
  const start = lines.findIndex((line) => /^##\s+Terrain\b/i.test(line))
  if (start === -1) throw new Error('no "## Terrain" section found in the table file')
  const rows = []
  let inTable = false
  let seenHeader = false
  for (const line of lines.slice(start + 1)) {
    if (/^#{1,2}\s/.test(line)) break // next section
    if (!line.trim().startsWith('|')) {
      if (inTable) break // the first table ends at the first line that is not a row
      continue
    }
    inTable = true
    if (!seenHeader) {
      seenHeader = true
      continue
    }
    if (isSeparator(line)) continue
    const [id = '', name = '', credit = '', licence = '', resolution = '', year = ''] = cells(line)
    if (credit === '') throw new Error(`row "${id}" has an empty credit (3rd column)`)
    rows.push({ id, name, credit, licence, resolution, year })
  }
  if (rows.length === 0) throw new Error('the "## Terrain" section has no table rows')
  return rows
}
