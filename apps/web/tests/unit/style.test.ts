import { createPropertyExpression, latest, validateStyleMin } from '@maplibre/maplibre-gl-style-spec'
import type { StyleSpecification } from '@maplibre/maplibre-gl-style-spec'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { buildingBaseExpression, buildingHeightExpression, buildStyle, DEFAULT_BUILDING_HEIGHT } from '../../app/map/style'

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
      expect(style.sprite).toBeUndefined() // no sprites in this issue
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
    const buildings = withTerrain.layers.find((l) => l.type === 'fill-extrusion')
    expect(buildings).toBeDefined()
    expect(JSON.stringify(buildings!.filter)).toContain('"building"')
    expect(JSON.stringify(buildings!.filter)).not.toContain('building_part')
    expect(buildings!.paint?.['fill-extrusion-vertical-gradient']).toBe(true)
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

  it('draws our places as Amber circles with a Charcoal outline, and labels as plain text (no sprites)', () => {
    const circle = noBasemap.layers.find((l) => l.id === 'places-circle')!
    expect(circle).toMatchObject({ type: 'circle', paint: { 'circle-color': '#F5A623', 'circle-stroke-color': '#1A1817' } })
    expect(noBasemap.layers.find((l) => l.id === 'places-label')).toMatchObject({ type: 'symbol' })
    expect(JSON.stringify(noBasemap.layers)).not.toContain('icon-image')
  })
})

describe('building height expression', () => {
  const evaluate = (expression: unknown, properties: Record<string, unknown>) => {
    const parsed = createPropertyExpression(expression, 'fill-extrusion-height', latest['paint_fill-extrusion']['fill-extrusion-height'])
    if (parsed.result !== 'success') throw new Error(JSON.stringify(parsed.value))
    return parsed.value.evaluate({ zoom: 15 }, { type: 'Polygon', properties } as never)
  }
  const height = (properties: Record<string, unknown>) => evaluate(buildingHeightExpression(), properties)

  it.each([
    ['uses the OSM height when it exists', { height: 25, kind_detail: 'house' }, 25],
    ['guesses by type when there is no height', { kind_detail: 'house' }, 6],
    ['guesses a taller type', { kind_detail: 'apartments' }, 18],
    ['uses the default for an unknown type', { kind_detail: 'something_new' }, DEFAULT_BUILDING_HEIGHT],
    ['uses the default when there is nothing', {}, DEFAULT_BUILDING_HEIGHT],
    ['ignores a height that is not a number', { height: 'tall', kind_detail: 'church' }, 12],
    ['never goes below base + 2 (bad min_height)', { height: 4, min_height: 10 }, 12],
  ])('%s', (_name, properties, expected) => {
    expect(height(properties)).toBe(expected)
  })

  it('base is 0 when absent or negative, and min_height otherwise', () => {
    const base = (properties: Record<string, unknown>) => evaluate(buildingBaseExpression(), properties)
    expect(base({})).toBe(0)
    expect(base({ min_height: -5 })).toBe(0)
    expect(base({ min_height: 8 })).toBe(8)
  })
})
