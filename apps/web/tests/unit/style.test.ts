import { createPropertyExpression, latest, validateStyleMin } from '@maplibre/maplibre-gl-style-spec'
import type { StyleSpecification } from '@maplibre/maplibre-gl-style-spec'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { CATEGORIES, CATEGORY_LOOK, GLYPH_PREFIX } from '../../app/map/categories'
import { buildingBaseExpression, buildingHeightExpression, buildStyle, DEFAULT_BUILDING_HEIGHT_RANGE, TOWER_HEIGHT } from '../../app/map/style'

// Invented credits: the real ones are never in the repository.
const CREDITS = [{ text: 'Example Source A' }, { text: 'Example Source B', href: 'https://example.org/credit' }]

const withTerrain = buildStyle({ basemap: true, terrain: CREDITS })
const noCredits = buildStyle({ basemap: true, terrain: null })
const noBasemap = buildStyle({ basemap: false, terrain: null })

const types = (style: StyleSpecification) => style.layers.map((l) => l.type)
const rasterDemSources = (style: StyleSpecification) => Object.values(style.sources).filter((s) => s.type === 'raster-dem')

describe('map style', () => {
  it.each([
    ['with basemap and terrain', withTerrain],
    ['with basemap, without terrain', noCredits],
    ['without basemap', noBasemap],
  ])('is valid for the MapLibre style specification %s', (_name, style) => {
    expect(validateStyleMin(style)).toEqual([])
  })

  it('has no external URL: only pmtiles:///tiles/ and /map/ paths', () => {
    for (const style of [withTerrain, noCredits, noBasemap]) {
      const text = JSON.stringify(style)
      expect(text).not.toMatch(/https?:\/\//i)
      expect(text).not.toMatch(/\/\/[a-z0-9-]+\.[a-z]{2,}/i) // protocol-relative hosts
      expect(style.glyphs).toBe('/map/glyphs/{fontstack}/{range}.pbf')
      expect(style.sprite).toBeUndefined() // no sprite file: the marker glyphs are drawn in code (mapView.ts)
      for (const source of Object.values(style.sources)) {
        if ('url' in source) expect(source.url).toMatch(/^pmtiles:\/\/\/tiles\/[a-z-]+\.pmtiles$/)
      }
    }
  })

  it('only asks for the two font stacks that exist in public/map/glyphs', () => {
    const fonts = new Set(withTerrain.layers.flatMap((l) => ('layout' in l && l.layout?.['text-font']) || []))
    expect([...fonts].sort()).toEqual(['Noto Sans Medium', 'Noto Sans Regular'])
    // ...and the files really are in the repository (a missing glyph range is a 404 at runtime).
    for (const font of fonts) {
      for (const range of ['0-255', '256-511', '8192-8447']) {
        const url = new URL(`../../public/map/glyphs/${font}/${range}.pbf`, import.meta.url)
        expect(existsSync(fileURLToPath(url)), `${font}/${range}.pbf`).toBe(true)
      }
    }
  })

  it('extrudes the buildings, and uses kind=building only (no building_part, which would z-fight)', () => {
    const extrusions = withTerrain.layers.filter((l) => l.type === 'fill-extrusion')
    expect(extrusions.map((l) => l.id)).toEqual(['buildings', 'buildings-towers'])
    for (const layer of extrusions) {
      expect(JSON.stringify(layer.filter)).toContain('"building"')
      expect(JSON.stringify(layer.filter)).not.toContain('building_part')
      expect(layer.paint?.['fill-extrusion-vertical-gradient']).toBe(true)
    }
  })

  it('towers (OSM height above TOWER_HEIGHT) are their own, lighter and see-through layer: each building is in exactly one layer', () => {
    const [normal, towers] = withTerrain.layers.filter((l) => l.type === 'fill-extrusion')
    expect(towers!.paint?.['fill-extrusion-opacity']).toBeLessThan(1)
    expect(normal!.paint?.['fill-extrusion-opacity']).toBe(1)
    // The two filters are complementary: same test on `height`, one negated.
    expect(JSON.stringify(normal!.filter)).toContain(JSON.stringify(['<=', ['number', ['get', 'height'], 0], TOWER_HEIGHT]))
    expect(JSON.stringify(towers!.filter)).toContain(JSON.stringify(['!', ['<=', ['number', ['get', 'height'], 0], TOWER_HEIGHT]]))
  })

  it('main roads are amber with a blurred glow layer drawn before every road line', () => {
    const ids = withTerrain.layers.map((l) => l.id)
    const glow = withTerrain.layers.find((l) => l.id === 'roads-glow')!
    expect(glow.type).toBe('line')
    expect(glow.paint?.['line-color']).toBe('#F5A623')
    expect(glow.paint?.['line-blur']).toBeDefined()
    for (const road of ['roads-minor', 'roads-path', 'roads-medium', 'roads-major', 'roads-highway']) expect(ids.indexOf('roads-glow')).toBeLessThan(ids.indexOf(road))
  })

  it('only uses source layers that exist in the tiles', () => {
    const used = new Set(withTerrain.layers.flatMap((l) => ('source-layer' in l && l['source-layer'] ? [l['source-layer']] : [])))
    expect([...used].sort()).toEqual(['buildings', 'earth', 'landuse', 'places', 'roads', 'water'])
  })

  it('with credits: terrain (exaggeration 1.2), hillshade, raster-dem 512 terrarium, and sky', () => {
    expect(withTerrain.terrain).toEqual({ source: 'terrain-dem', exaggeration: 1.2 })
    expect(types(withTerrain)).toContain('hillshade')
    expect(withTerrain.sky).toBeDefined()
    expect(withTerrain.sources['terrain-dem']).toMatchObject({ type: 'raster-dem', tileSize: 512, encoding: 'terrarium' })
  })

  it.each([
    ['null credits', buildStyle({ basemap: true, terrain: null })],
    ['an empty list of credits', buildStyle({ basemap: true, terrain: [] })],
    ['no basemap (even with credits)', buildStyle({ basemap: false, terrain: CREDITS })],
  ])('without terrain credits there is no relief at all: %s', (_name, style) => {
    expect(style.terrain).toBeUndefined()
    expect(rasterDemSources(style)).toEqual([])
    expect(types(style)).not.toContain('hillshade')
    expect(JSON.stringify(style)).not.toContain('terrain')
  })

  it('keeps the sky and the buildings even without terrain', () => {
    expect(noCredits.sky).toBeDefined()
    expect(types(noCredits)).toContain('fill-extrusion')
  })

  it('without the basemap: Charcoal background and our places on top, nothing else', () => {
    expect(Object.keys(noBasemap.sources)).toEqual(['places'])
    expect(noBasemap.layers[0]).toMatchObject({ type: 'background', paint: { 'background-color': '#1A1817' } })
    expect(noBasemap.layers.every((l) => l.type === 'background' || l.type === 'circle' || l.type === 'symbol')).toBe(true)
  })

  it('every layer points at an existing source, ids are unique', () => {
    for (const style of [withTerrain, noCredits, noBasemap]) {
      const ids = style.layers.map((l) => l.id)
      expect(new Set(ids).size).toBe(ids.length)
      for (const layer of style.layers) if ('source' in layer && layer.source) expect(style.sources).toHaveProperty(layer.source)
    }
  })

  it('draws our places as discs coloured by the feature category, with a Charcoal outline, a glyph on top and a label', () => {
    const circle = noBasemap.layers.find((l) => l.id === 'places-circle')!
    expect(circle).toMatchObject({ type: 'circle', paint: { 'circle-stroke-color': '#1A1817' } })
    const colour = JSON.stringify(circle.paint?.['circle-color'])
    expect(colour).toContain('"category"')
    for (const category of CATEGORIES) expect(colour).toContain(CATEGORY_LOOK[category].color)
    const icon = noBasemap.layers.find((l) => l.id === 'places-icon')!
    expect(icon).toMatchObject({ type: 'symbol', layout: { 'icon-image': ['concat', GLYPH_PREFIX, ['coalesce', ['get', 'category'], 'other']], 'icon-allow-overlap': true } })
    expect(noBasemap.layers.find((l) => l.id === 'places-label')).toMatchObject({ type: 'symbol' })
  })

  it('labels come before (below) the glyphs, so they are placed around the markers and not over them', () => {
    const ids = noBasemap.layers.map((l) => l.id)
    expect(ids.indexOf('places-label')).toBeLessThan(ids.indexOf('places-icon'))
  })
})

describe('building height expression', () => {
  const evaluate = (expression: unknown, properties: Record<string, unknown>, id?: unknown) => {
    const parsed = createPropertyExpression(expression, 'fill-extrusion-height', latest['paint_fill-extrusion']['fill-extrusion-height'])
    if (parsed.result !== 'success') throw new Error(JSON.stringify(parsed.value))
    return parsed.value.evaluate({ zoom: 15 }, { type: 'Polygon', properties, ...(id === undefined ? {} : { id }) } as never) as number
  }
  const height = (properties: Record<string, unknown>, id?: unknown) => evaluate(buildingHeightExpression(), properties, id)
  const [dMin, dMax] = DEFAULT_BUILDING_HEIGHT_RANGE
  // Ids like the ones in the tiles: large, and consecutive for neighbouring ways.
  const ids = Array.from({ length: 400 }, (_, i) => 35184394835210 + i)

  it.each([
    ['uses the OSM height when it exists', { height: 25, kind_detail: 'house' }, 25],
    ['ignores the id when there is an OSM height', { height: 31 }, 31],
    ['never goes below base + 2 (bad min_height)', { height: 4, min_height: 10 }, 12],
  ])('%s', (_name, properties, expected) => {
    expect(height(properties, 35184394835210)).toBe(expected)
  })

  it('without a height, a guess inside the range of its type (house 5-8, apartments 14-24, unknown and empty: the default range)', () => {
    for (const id of ids) {
      expect(height({ kind_detail: 'house' }, id)).toBeGreaterThanOrEqual(5)
      expect(height({ kind_detail: 'house' }, id)).toBeLessThanOrEqual(8)
      expect(height({ kind_detail: 'apartments' }, id)).toBeGreaterThanOrEqual(14)
      expect(height({ kind_detail: 'apartments' }, id)).toBeLessThanOrEqual(24)
      for (const properties of [{ kind_detail: 'something_new' }, {}, { height: 'tall' }]) {
        expect(height(properties, id)).toBeGreaterThanOrEqual(dMin)
        expect(height(properties, id)).toBeLessThanOrEqual(dMax)
      }
    }
  })

  it('the guess is stable (same id, same height) and varies between ids, covering the whole range', () => {
    expect(height({}, 35184394835210)).toBe(height({}, 35184394835210))
    const values = ids.map((id) => height({}, id))
    expect(new Set(values).size).toBeGreaterThan(100) // not uniform
    expect(Math.min(...values)).toBeLessThan(dMin + 1)
    expect(Math.max(...values)).toBeGreaterThan(dMax - 1)
    // Neighbouring ids do not form a staircase: the average step is large.
    const steps = values.slice(1).map((v, i) => Math.abs(v - values[i]!))
    expect(steps.reduce((a, b) => a + b, 0) / steps.length).toBeGreaterThan((dMax - dMin) / 6)
  })

  it('without a usable id (absent or not a number) it falls back to the middle of the range, never to NaN or 0', () => {
    const middle = (dMin + dMax) / 2
    expect(height({})).toBe(middle)
    expect(height({}, 'abc')).toBe(middle)
    expect(height({ kind_detail: 'house' })).toBe(6.5)
  })

  it('a guessed height never reaches the tower height (towers only come from real OSM data)', () => {
    expect(Math.max(...ids.map((id) => height({ kind_detail: 'apartments' }, id)))).toBeLessThan(TOWER_HEIGHT)
  })

  it('base is 0 when absent or negative, and min_height otherwise', () => {
    const base = (properties: Record<string, unknown>) => evaluate(buildingBaseExpression(), properties)
    expect(base({})).toBe(0)
    expect(base({ min_height: -5 })).toBe(0)
    expect(base({ min_height: 8 })).toBe(8)
  })
})
