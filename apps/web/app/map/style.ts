// The map style: dark, 3D, written by us (plan 2.8). A pure function, so it can be validated and tested without a browser.
// Everything the browser loads from here comes from our own origin (ADR 0007): `pmtiles:///tiles/...` (read with Range
// requests by the pmtiles protocol) and `/map/glyphs/...`. No external URL may ever appear in this file.
import type { ExpressionSpecification, LayerSpecification, StyleSpecification } from 'maplibre-gl'
import { CATEGORIES, CATEGORY_LOOK, GLYPH_PREFIX } from './categories'
import type { Category } from './categories'
import type { Credit } from './credits'

export type StyleOptions = {
  /** `false` when /tiles/basemap.pmtiles is not installed: a Charcoal background with our places on top. */
  basemap: boolean
  /**
   * The validated terrain credits (from /tiles/attribution.json). Terrain, hillshade and their `raster-dem` source exist
   * ONLY when this has at least one credit: no credit, no relief (the licences of the elevation data require it).
   */
  terrain: readonly Credit[] | null
}

// Palette (docs/produto.md section 9). Brand colours first; the map tones below are our own dark night variants: slate land,
// navy buildings, dark blue water, dark green parks, grey streets, and amber only for the main roads and our own markers.
export const COLORS = {
  charcoal: '#1A1817',
  snow: '#F6F3EE',
  amber: '#F5A623',
} as const

const MAP = {
  earth: '#1C1B1A',
  halo: '#0F1114',
  water: '#0D2238',
  waterway: '#12304D',
  park: '#16301F',
  roadMinor: '#3A3F47',
  roadMedium: '#5A606A',
  roadPath: '#4A4F58',
  roadMajor: '#D9921F',
  labelRoad: '#A3ABB7',
  labelPlace: '#D9DEE6',
} as const

export const PLACES_SOURCE = 'places'
export const LAYER_PLACES_HIT = 'places-hit'
export const LAYER_PLACES_HALO = 'places-halo'
export const LAYER_PLACES_CIRCLE = 'places-circle'
export const LAYER_PLACES_SELECTED = 'places-selected'
export const LAYER_PLACES_LABEL = 'places-label'
export const LAYER_PLACES_ICON = 'places-icon'

const BASEMAP_URL = 'pmtiles:///tiles/basemap.pmtiles'
const TERRAIN_URL = 'pmtiles:///tiles/terrain.pmtiles'
// The glyph files (Noto Sans, SIL OFL) live in public/map/glyphs; only these two font stacks exist there.
const GLYPHS_URL = '/map/glyphs/{fontstack}/{range}.pbf'
const FONT_REGULAR = ['Noto Sans Regular']
const FONT_MEDIUM = ['Noto Sans Medium']

// Camera: the Se of Braga is a public landmark, not anyone's home. `centre` is applied by the caller (it is not part of the style).
export const CAMERA = { zoom: 15, pitch: 60, bearing: -20, maxPitch: 70 } as const

/** Range (metres) used when a building has neither `height` nor a known `kind_detail` (the usual case: see below). */
export const DEFAULT_BUILDING_HEIGHT_RANGE: readonly [number, number] = [6, 14]

/** Buildings taller than this (metres, OSM `height` only: a guess never gets there) are drawn as glassy towers. */
export const TOWER_HEIGHT = 40

// Height ranges by building type (metres). VISUAL ONLY: a guess to avoid a flat city where OpenStreetMap has no height,
// not data about any real building. `kind_detail` carries the OSM `building=*` value. In our tiles only `building_part`
// has it (`kind=building` has none, measured on the Braga extract), so in practice the default range is what runs.
const HEIGHT_BY_KIND: [string[], readonly [number, number]][] = [
  [['shed', 'hut', 'cabin', 'garage', 'garages', 'carport', 'roof', 'kiosk', 'greenhouse', 'barn', 'service', 'toilets'], [3, 4.5]],
  [['house', 'detached', 'semidetached_house', 'terrace', 'bungalow', 'farm', 'farm_auxiliary', 'static_caravan', 'chapel'], [5, 8]],
  [['retail', 'warehouse', 'industrial', 'supermarket', 'stable', 'parking', 'train_station', 'transportation'], [6, 10]],
  [['residential', 'dormitory', 'school', 'kindergarten', 'civic', 'public', 'government', 'commercial', 'church'], [9, 15]],
  [['apartments', 'hotel', 'hospital', 'university', 'college', 'office', 'cathedral', 'stadium'], [14, 24]],
]

/**
 * A stable number in [0, 1) from the feature id, so a guessed height does not change between tiles, zooms or reloads.
 * Vector tile feature ids are large integers (below 2^53, checked on the tiles), so `%` is exact. The multiplication by 619
 * (coprime with 997) scatters neighbours: OSM ids of nearby ways are often consecutive. Without a numeric id: 0.5 (mid-range).
 */
export function stableFractionExpression(): ExpressionSpecification {
  return [
    'case',
    ['==', ['typeof', ['id']], 'number'],
    ['/', ['%', ['*', ['%', ['id'], 997], 619], 997], 997],
    0.5,
  ]
}

/**
 * Wall height in metres: the OSM `height` when present, otherwise a guess inside the range of its type (position in the range
 * from a hash of the feature id), otherwise the default range. Never below `base + 2`, so a bad `min_height` cannot invert the building.
 */
export function buildingHeightExpression(): ExpressionSpecification {
  const within = ([min, max]: readonly [number, number]): ExpressionSpecification => ['+', min, ['*', ['var', 't'], max - min]]
  const byKind: unknown[] = ['match', ['string', ['get', 'kind_detail'], '']]
  for (const [kinds, range] of HEIGHT_BY_KIND) byKind.push(kinds, within(range))
  byKind.push(within(DEFAULT_BUILDING_HEIGHT_RANGE))
  // Two nested `let`: the variables of one `let` cannot see each other, and the guess uses `t`.
  return [
    'let',
    't',
    stableFractionExpression(),
    [
      'let',
      'base',
      buildingBaseExpression(),
      'h',
      ['number', ['get', 'height'], byKind as ExpressionSpecification],
      ['max', ['+', ['var', 'base'], 2], ['var', 'h']],
    ],
  ]
}

/** Height of the floor of the volume (for parts raised from the ground), 0 when absent. */
export function buildingBaseExpression(): ExpressionSpecification {
  return ['max', 0, ['number', ['get', 'min_height'], 0]]
}

const hasName: ExpressionSpecification = ['has', 'name']
const isPolygon: ExpressionSpecification = ['==', ['geometry-type'], 'Polygon']
const isLine: ExpressionSpecification = ['==', ['geometry-type'], 'LineString']
const notTunnel: ExpressionSpecification = ['!', ['to-boolean', ['get', 'is_tunnel']]]
const notTower: ExpressionSpecification = ['<=', ['number', ['get', 'height'], 0], TOWER_HEIGHT]
// "Main" roads: motorways and every major road except tertiary (a lot of streets in a town). Tertiary and medium roads are a lighter grey.
const isMainRoad: ExpressionSpecification = [
  'any',
  ['==', ['get', 'kind'], 'highway'],
  ['all', ['==', ['get', 'kind'], 'major_road'], ['!', ['in', ['get', 'kind_detail'], ['literal', ['tertiary', 'tertiary_link']]]]],
]
const kindIn = (kinds: string[]): ExpressionSpecification => ['in', ['get', 'kind'], ['literal', kinds]]

const GREEN = ['park', 'forest', 'wood', 'grass', 'garden', 'village_green', 'grassland', 'meadow', 'scrub', 'nature_reserve', 'national_park', 'recreation_ground', 'allotments', 'cemetery', 'pitch', 'playground', 'zoo']

const demSource = () => ({ type: 'raster-dem' as const, url: TERRAIN_URL, tileSize: 512, encoding: 'terrarium' as const, maxzoom: 12 })

export function buildStyle({ basemap, terrain }: StyleOptions): StyleSpecification {
  const withTerrain = basemap && terrain !== null && terrain.length > 0

  const layers: LayerSpecification[] = [{ id: 'background', type: 'background', paint: { 'background-color': COLORS.charcoal } }]

  if (basemap) {
    layers.push(
      { id: 'earth', type: 'fill', source: 'basemap', 'source-layer': 'earth', paint: { 'fill-color': MAP.earth } },
      {
        id: 'landuse',
        type: 'fill',
        source: 'basemap',
        'source-layer': 'landuse',
        filter: isPolygon,
        paint: {
          'fill-color': [
            'match',
            ['get', 'kind'],
            GREEN,
            MAP.park,
            ['farmland', 'orchard', 'vineyard'],
            '#1F2316',
            ['industrial', 'railway', 'quarry', 'military'],
            '#242222',
            ['school', 'university', 'hospital', 'kindergarten', 'commercial', 'retail'],
            '#212226',
            ['pedestrian'],
            '#27282B',
            'rgba(0,0,0,0)',
          ],
        },
      },
      {
        id: 'water',
        type: 'fill',
        source: 'basemap',
        'source-layer': 'water',
        filter: isPolygon,
        paint: { 'fill-color': MAP.water },
      },
      {
        id: 'waterway',
        type: 'line',
        source: 'basemap',
        'source-layer': 'water',
        filter: ['all', isLine, kindIn(['river', 'stream', 'canal'])],
        paint: { 'line-color': MAP.waterway, 'line-width': ['interpolate', ['linear'], ['zoom'], 10, 0.6, 16, 4] },
      },
    )
    if (withTerrain) {
      // Under roads and buildings, over land and water. Warm highlights on the cool navy buildings: the relief reads as ground, not as city.
      layers.push({
        id: 'hillshade',
        type: 'hillshade',
        source: 'hillshade-dem',
        paint: {
          'hillshade-method': 'basic',
          'hillshade-exaggeration': 0.35,
          'hillshade-shadow-color': '#000000',
          'hillshade-highlight-color': '#645F54',
          'hillshade-accent-color': '#000000',
        },
      })
    }
    const roadWidth = (a: number, b: number): ExpressionSpecification => ['interpolate', ['exponential', 1.4], ['zoom'], 11, a, 18, b]
    layers.push(
      // Soft amber glow under the main roads: a wide, blurred copy of the line, drawn before the streets so it never covers them.
      {
        id: 'roads-glow',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 10,
        filter: ['all', notTunnel, isMainRoad],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: {
          'line-color': COLORS.amber,
          'line-opacity': 0.3,
          'line-width': roadWidth(3, 36),
          'line-blur': ['interpolate', ['linear'], ['zoom'], 10, 3, 18, 18],
        },
      },
      {
        id: 'roads-minor',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 12,
        filter: ['all', notTunnel, kindIn(['minor_road', 'other'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': MAP.roadMinor, 'line-width': roadWidth(0.3, 7) },
      },
      {
        id: 'roads-path',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 14,
        filter: ['all', notTunnel, kindIn(['path'])],
        paint: { 'line-color': MAP.roadPath, 'line-width': 1, 'line-dasharray': [2, 2] },
      },
      {
        id: 'roads-medium',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 11,
        filter: ['all', notTunnel, ['!', isMainRoad], kindIn(['major_road', 'medium_road'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': MAP.roadMedium, 'line-width': roadWidth(0.5, 9) },
      },
      {
        id: 'roads-major',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        filter: ['all', notTunnel, isMainRoad, kindIn(['major_road'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': MAP.roadMajor, 'line-width': roadWidth(0.6, 12) },
      },
      {
        id: 'roads-highway',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        filter: ['all', notTunnel, kindIn(['highway'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': COLORS.amber, 'line-width': roadWidth(1, 15) },
      },
      {
        id: 'buildings',
        type: 'fill-extrusion',
        source: 'basemap',
        'source-layer': 'buildings',
        minzoom: 14,
        // Only `kind=building`: the schema also has `building_part`, which sits inside the same footprint, and drawing
        // both makes the faces fight for the same pixels (z-fighting). Polygons only: the layer also has address points.
        // Towers are a second layer (below): each building is in exactly one of the two.
        filter: ['all', ['==', ['get', 'kind'], 'building'], isPolygon, notTower],
        paint: {
          // Dark navy slate; taller is slightly lighter (depth with one hue). The vertical gradient darkens the walls towards the ground.
          'fill-extrusion-color': ['interpolate', ['linear'], buildingHeightExpression(), 0, '#18212F', 15, '#1F2B3E', 40, '#2B3C57'],
          'fill-extrusion-height': buildingHeightExpression(),
          'fill-extrusion-base': buildingBaseExpression(),
          'fill-extrusion-vertical-gradient': true,
          'fill-extrusion-opacity': 1,
        },
      },
      {
        // Tall towers (real OSM height above TOWER_HEIGHT): lighter, cooler and a little see-through, so they read as glass.
        id: 'buildings-towers',
        type: 'fill-extrusion',
        source: 'basemap',
        'source-layer': 'buildings',
        minzoom: 14,
        filter: ['all', ['==', ['get', 'kind'], 'building'], isPolygon, ['!', notTower]],
        paint: {
          'fill-extrusion-color': ['interpolate', ['linear'], buildingHeightExpression(), TOWER_HEIGHT, '#4B6A8C', 90, '#7C9FC0'],
          'fill-extrusion-height': buildingHeightExpression(),
          'fill-extrusion-base': buildingBaseExpression(),
          'fill-extrusion-vertical-gradient': true,
          'fill-extrusion-opacity': 0.88,
        },
      },
      {
        id: 'labels-roads',
        type: 'symbol',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 15,
        filter: ['all', hasName, notTunnel, kindIn(['highway', 'major_road', 'medium_road', 'minor_road'])],
        layout: {
          'symbol-placement': 'line',
          'text-field': ['get', 'name'],
          'text-font': FONT_REGULAR,
          'text-size': 11,
          'text-letter-spacing': 0.04,
        },
        paint: { 'text-color': MAP.labelRoad, 'text-halo-color': MAP.halo, 'text-halo-width': 1.6 },
      },
      {
        id: 'labels-places',
        type: 'symbol',
        source: 'basemap',
        'source-layer': 'places',
        minzoom: 10,
        filter: ['all', hasName, kindIn(['locality', 'neighbourhood'])],
        layout: {
          'text-font': FONT_MEDIUM,
          'text-field': ['get', 'name'],
          'text-size': ['interpolate', ['linear'], ['zoom'], 10, 12, 16, 15],
          'text-max-width': 8,
        },
        paint: { 'text-color': MAP.labelPlace, 'text-halo-color': MAP.halo, 'text-halo-width': 1.8 },
      },
    )
  }

  // Our places: bigger discs (a constant size on screen, 'viewport' pitch scale, so the glyph always fits), one colour and one glyph per category (categories.ts; the feature property `category`).
  // The disc is a circle layer and the glyph a symbol layer on top (images drawn in code by mapView.ts, no sprite file),
  // so a marker is still a coloured disc if a glyph is missing. Colour is never the only cue: the glyph differs too.
  const category: ExpressionSpecification = ['get', 'category']
  const byCategory = (pick: (c: Category) => string): ExpressionSpecification => {
    const match: unknown[] = ['match', category]
    for (const c of CATEGORIES) match.push(c, pick(c))
    match.push(pick(CATEGORIES[0])) // a match needs a fallback; unreachable, the API always sends one of the six
    return match as ExpressionSpecification
  }
  const zoomRadius = (a: number, b: number): ExpressionSpecification => ['interpolate', ['linear'], ['zoom'], 9, a, 16, b]
  layers.push(
    // Invisible and bigger than the visible disc: a touch target of 48 px.
    {
      id: LAYER_PLACES_HIT,
      type: 'circle',
      source: PLACES_SOURCE,
      paint: { 'circle-radius': 24, 'circle-opacity': 0, 'circle-pitch-scale': 'viewport' },
    },
    // A soft glow of the category colour, so the markers stand out on the dark map.
    {
      id: LAYER_PLACES_HALO,
      type: 'circle',
      source: PLACES_SOURCE,
      paint: { 'circle-color': byCategory((c) => CATEGORY_LOOK[c].color), 'circle-radius': zoomRadius(18, 26), 'circle-opacity': 0.25, 'circle-blur': 1, 'circle-pitch-scale': 'viewport' },
    },
    {
      id: LAYER_PLACES_CIRCLE,
      type: 'circle',
      source: PLACES_SOURCE,
      paint: {
        'circle-color': byCategory((c) => CATEGORY_LOOK[c].color),
        'circle-radius': zoomRadius(11, 17),
        'circle-stroke-color': COLORS.charcoal,
        'circle-stroke-width': 2,
        'circle-pitch-scale': 'viewport',
      },
    },
    // The selected place is also bigger and has a Snow ring: selection is never only a colour.
    {
      id: LAYER_PLACES_SELECTED,
      type: 'circle',
      source: PLACES_SOURCE,
      filter: ['==', ['get', 'id'], -1],
      paint: {
        'circle-color': byCategory((c) => CATEGORY_LOOK[c].color),
        'circle-radius': zoomRadius(16, 23),
        'circle-stroke-color': COLORS.snow,
        'circle-stroke-width': 3,
        'circle-pitch-scale': 'viewport',
      },
    },
    // Labels are placed BEFORE the glyphs (they are below them in this list), so they avoid the markers and each other;
    // the nearest place wins a collision. A label on the side that is free: top, bottom, right or left.
    {
      id: LAYER_PLACES_LABEL,
      type: 'symbol',
      source: PLACES_SOURCE,
      minzoom: 11,
      layout: {
        'text-field': ['get', 'name'],
        'text-font': FONT_MEDIUM,
        'text-size': 13,
        'text-variable-anchor': ['top', 'bottom', 'right', 'left'],
        'text-radial-offset': ['interpolate', ['linear'], ['zoom'], 9, 1.2, 16, 1.9],
        'text-justify': 'auto',
        'text-max-width': 9,
        'symbol-sort-key': ['get', 'distance_m'],
      },
      paint: { 'text-color': COLORS.snow, 'text-halo-color': MAP.halo, 'text-halo-width': 2.4, 'text-halo-blur': 0.5 },
    },
    {
      id: LAYER_PLACES_ICON,
      type: 'symbol',
      source: PLACES_SOURCE,
      layout: {
        'icon-image': ['concat', GLYPH_PREFIX, category],
        'icon-size': ['interpolate', ['linear'], ['zoom'], 9, 0.62, 16, 0.9],
        // A marker is never hidden by another one; its label may be.
        'icon-allow-overlap': true,
      },
    },
  )

  return {
    version: 8,
    glyphs: GLYPHS_URL,
    // Cool moonlight from behind and to the left of the view: roofs catch it, the walls that face the viewer stay in shade.
    light: { anchor: 'viewport', color: '#D8E4F4', intensity: 0.5, position: [1.3, 320, 45] },
    // Night sky with a faint glow and fog at the horizon: it hides the "end of the world" at 60 degrees, gives depth and
    // fades the far terrain (which is warmer than the navy buildings, so the two never merge).
    sky: {
      'sky-color': '#080B12',
      'horizon-color': '#33415A',
      'fog-color': '#161B26',
      'sky-horizon-blend': 0.5,
      'horizon-fog-blend': 0.8,
      'fog-ground-blend': 0.5,
    },
    sources: {
      ...(basemap ? { basemap: { type: 'vector' as const, url: BASEMAP_URL } } : {}),
      ...(withTerrain
        ? {
            // Two sources on the same file: MapLibre warns (and renders worse) if hillshade and terrain share one.
            // maxzoom 12: beyond it the tiles are stretched, which is plenty for relief and keeps the phone light.
            'terrain-dem': demSource(),
            'hillshade-dem': demSource(),
          }
        : {}),
      [PLACES_SOURCE]: { type: 'geojson', data: { type: 'FeatureCollection', features: [] } },
    },
    ...(withTerrain ? { terrain: { source: 'terrain-dem', exaggeration: 1.2 } } : {}),
    layers,
  }
}
