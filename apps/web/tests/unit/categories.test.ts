import { describe, expect, it } from 'vitest'
import { CATEGORIES, CATEGORY_LOOK, GLYPH_COLOR, categoryOf } from '../../app/map/categories'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const luminance = (hex: string) => {
  const [r, g, b] = [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}
const contrast = (a: string, b: string) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi! + 0.05) / (lo! + 0.05)
}

describe('categories', () => {
  it('has the six categories of the API, each with a colour and an icon', () => {
    expect([...CATEGORIES]).toEqual(['eat', 'cafe', 'nature', 'culture', 'stay', 'do'])
    for (const category of CATEGORIES) {
      expect(CATEGORY_LOOK[category].color).toMatch(/^#[0-9A-F]{6}$/i)
      expect(CATEGORY_LOOK[category].icon).toMatch(/^M[\d\sMLHVCSQTAZmlhvcsqtaz.,-]+$/) // SVG path data only: it ends up in a canvas and in a <svg>
    }
    expect(new Set(CATEGORIES.map((c) => CATEGORY_LOOK[c].color)).size).toBe(CATEGORIES.length)
    expect(new Set(CATEGORIES.map((c) => CATEGORY_LOOK[c].icon)).size).toBe(CATEGORIES.length)
  })

  it('the Charcoal glyph keeps at least 3:1 on every category colour (WCAG 1.4.11), and each colour stands out from the dark map', () => {
    for (const category of CATEGORIES) {
      expect(contrast(GLYPH_COLOR, CATEGORY_LOOK[category].color), category).toBeGreaterThanOrEqual(3)
      expect(contrast('#1C1B1A', CATEGORY_LOOK[category].color), `${category} on the map`).toBeGreaterThanOrEqual(3)
    }
  })

  it('categoryOf reads the category the API sent, and never guesses one from the name', () => {
    expect(categoryOf({ id: 1, name: 'Restaurante O Jardim', category: 'nature', lat: 41.55, lon: -8.42, distance_m: 100 })).toBe('nature')
    expect(categoryOf({ id: 2, name: 'Parque da Cidade', category: 'do', lat: 41.55, lon: -8.42, distance_m: 100 })).toBe('do')
  })

  it('the categories are exactly the enum of Place.category in the contract', () => {
    const yaml = readFileSync(fileURLToPath(new URL('../../../../api/openapi.yaml', import.meta.url)), 'utf8')
    const place = yaml.slice(yaml.indexOf('    Place:\n'), yaml.indexOf('    Error:\n'))
    const enumText = /category:[\s\S]*?enum: \[([^\]]*)\]/.exec(place)?.[1] ?? ''
    expect(enumText.split(',').map((s) => s.trim()).sort()).toEqual([...CATEGORIES].sort())
  })
})
