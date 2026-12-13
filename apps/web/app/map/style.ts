// The map style: dark, 3D, written by us (plan 2.8). A pure function, so it can be validated and tested without a browser.
// Everything the browser loads from here comes from our own origin (ADR 0007): `pmtiles:///tiles/...` (read with Range
// requests by the pmtiles protocol) and `/map/glyphs/...`. No external URL may ever appear in this file.
import type { ExpressionSpecification, LayerSpecification, StyleSpecification } from 'maplibre-gl'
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

// Palette (docs/produto.md section 9). Map tones are our own dark, desaturated variants: nothing but our places has colour.
export const COLORS = {
  charcoal: '#1A1817',
  snow: '#F6F3EE',
  amber: '#F5A623',
} as const

export const PLACES_SOURCE = 'places'
export const LAYER_PLACES_HIT = 'places-hit'
export const LAYER_PLACES_CIRCLE = 'places-circle'
export const LAYER_PLACES_SELECTED = 'places-selected'
export const LAYER_PLACES_LABEL = 'places-label'

const BASEMAP_URL = 'pmtiles:///tiles/basemap.pmtiles'
const TERRAIN_URL = 'pmtiles:///tiles/terrain.pmtiles'
// The glyph files (Noto Sans, SIL OFL) live in public/map/glyphs; only these two font stacks exist there.
const GLYPHS_URL = '/map/glyphs/{fontstack}/{range}.pbf'
const FONT_REGULAR = ['Noto Sans Regular']
const FONT_MEDIUM = ['Noto Sans Medium']

// Camera: the Se of Braga is a public landmark, not anyone's home. `centre` is applied by the caller (it is not part of the style).
export const CAMERA = { zoom: 15, pitch: 60, bearing: -20, maxPitch: 70 } as const

/** Plain fallback when a building has neither `height` nor a known `kind_detail` (about 3 floors). */
export const DEFAULT_BUILDING_HEIGHT = 9

// Heights by building type (metres). VISUAL ONLY: this is a guess to avoid a flat city where OpenStreetMap has no height,
// not data about any real building. `kind_detail` carries the OSM `building=*` value.
const HEIGHT_BY_KIND: [string[], number][] = [
  [['shed', 'hut', 'cabin', 'garage', 'garages', 'carport', 'roof', 'kiosk', 'greenhouse', 'barn', 'service', 'toilets'], 3.5],
  [['house', 'detached', 'semidetached_house', 'terrace', 'bungalow', 'farm', 'farm_auxiliary', 'static_caravan', 'chapel'], 6],
  [['retail', 'warehouse', 'industrial', 'supermarket', 'stable', 'parking', 'train_station', 'transportation'], 8],
  [['residential', 'dormitory', 'school', 'kindergarten', 'civic', 'public', 'government', 'commercial', 'church'], 12],
  [['apartments', 'hotel', 'hospital', 'university', 'college', 'office', 'cathedral', 'stadium'], 18],
]

/**
 * Wall height in metres: the OSM `height` when present, otherwise a guess by type, otherwise the default.
 * Never below `base + 2`, so that a bad `min_height` cannot invert the building.
 */
export function buildingHeightExpression(): ExpressionSpecification {
  const byKind: unknown[] = ['match', ['string', ['get', 'kind_detail'], '']]
  for (const [kinds, metres] of HEIGHT_BY_KIND) byKind.push(kinds, metres)
  byKind.push(DEFAULT_BUILDING_HEIGHT)
  return [
    'let',
    'base',
    buildingBaseExpression(),
    'h',
    ['number', ['get', 'height'], byKind as ExpressionSpecification],
    ['max', ['+', ['var', 'base'], 2], ['var', 'h']],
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
const kindIn = (kinds: string[]): ExpressionSpecification => ['in', ['get', 'kind'], ['literal', kinds]]

const GREEN = ['park', 'forest', 'wood', 'grass', 'garden', 'village_green', 'grassland', 'meadow', 'scrub', 'nature_reserve', 'national_park', 'recreation_ground', 'allotments', 'cemetery', 'pitch', 'playground', 'zoo']

const demSource = () => ({ type: 'raster-dem' as const, url: TERRAIN_URL, tileSize: 512, encoding: 'terrarium' as const, maxzoom: 12 })

export function buildStyle({ basemap, terrain }: StyleOptions): StyleSpecification {
  const withTerrain = basemap && terrain !== null && terrain.length > 0

  const layers: LayerSpecification[] = [{ id: 'background', type: 'background', paint: { 'background-color': COLORS.charcoal } }]

  if (basemap) {
    layers.push(
      { id: 'earth', type: 'fill', source: 'basemap', 'source-layer': 'earth', paint: { 'fill-color': '#1F1D1B' } },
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
            '#232A24',
            ['farmland', 'orchard', 'vineyard'],
            '#24241F',
            ['industrial', 'railway', 'quarry', 'military'],
            '#272320',
            ['school', 'university', 'hospital', 'kindergarten', 'commercial', 'retail'],
            '#242120',
            ['pedestrian'],
            '#2A2724',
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
        paint: { 'fill-color': '#1C2629' },
      },
      {
        id: 'waterway',
        type: 'line',
        source: 'basemap',
        'source-layer': 'water',
        filter: ['all', isLine, kindIn(['river', 'stream', 'canal'])],
        paint: { 'line-color': '#1D2527', 'line-width': ['interpolate', ['linear'], ['zoom'], 10, 0.6, 16, 4] },
      },
    )
    if (withTerrain) {
      // Under roads and buildings, over land and water. Soft: the relief should be felt, not drawn.
      layers.push({
        id: 'hillshade',
        type: 'hillshade',
        source: 'hillshade-dem',
        paint: {
          'hillshade-method': 'basic',
          'hillshade-exaggeration': 0.3,
          'hillshade-shadow-color': '#000000',
          'hillshade-highlight-color': '#6B655B',
          'hillshade-accent-color': '#000000',
        },
      })
    }
    const roadWidth = (a: number, b: number): ExpressionSpecification => ['interpolate', ['exponential', 1.4], ['zoom'], 11, a, 18, b]
    layers.push(
      {
        id: 'roads-minor',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 12,
        filter: ['all', notTunnel, kindIn(['minor_road', 'other'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': '#4A4540', 'line-width': roadWidth(0.3, 7) },
      },
      {
        id: 'roads-path',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        minzoom: 14,
        filter: ['all', notTunnel, kindIn(['path'])],
        paint: { 'line-color': '#4A4540', 'line-width': 1, 'line-dasharray': [2, 2] },
      },
      {
        id: 'roads-major',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        filter: ['all', notTunnel, kindIn(['major_road', 'medium_road'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': '#6A635A', 'line-width': roadWidth(0.6, 12) },
      },
      {
        id: 'roads-highway',
        type: 'line',
        source: 'basemap',
        'source-layer': 'roads',
        filter: ['all', notTunnel, kindIn(['highway'])],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-color': '#8A8174', 'line-width': roadWidth(1, 15) },
      },
      {
        id: 'buildings',
        type: 'fill-extrusion',
        source: 'basemap',
        'source-layer': 'buildings',
        minzoom: 14,
        // Only `kind=building`: the schema also has `building_part`, which sits inside the same footprint, and drawing
        // both makes the faces fight for the same pixels (z-fighting). Polygons only: the layer also has address points.
        filter: ['all', ['==', ['get', 'kind'], 'building'], isPolygon],
        paint: {
          // Taller buildings are slightly lighter: it gives depth without any new hue.
          'fill-extrusion-color': ['interpolate', ['linear'], buildingHeightExpression(), 0, '#78736C', 30, '#8B867E', 80, '#A29D94'],
          'fill-extrusion-height': buildingHeightExpression(),
          'fill-extrusion-base': buildingBaseExpression(),
          // Walls darken towards the ground; the light (below) makes the roofs brighter than the walls.
          'fill-extrusion-vertical-gradient': true,
          'fill-extrusion-opacity': 1,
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
        paint: { 'text-color': '#A59D92', 'text-halo-color': COLORS.charcoal, 'text-halo-width': 1.5 },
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
        paint: { 'text-color': '#CFC8BD', 'text-halo-color': COLORS.charcoal, 'text-halo-width': 1.6 },
      },
    )
  }

  // Our places: the only thing with colour. Amber with a Charcoal outline (8.7:1); no sprites, labels are plain text.
  layers.push(
    // Invisible and bigger than the visible dot: a touch target of 44 px (the dot alone would be about 18 px).
    {
      id: LAYER_PLACES_HIT,
      type: 'circle',
      source: PLACES_SOURCE,
      paint: { 'circle-radius': 22, 'circle-opacity': 0 },
    },
    {
      id: LAYER_PLACES_CIRCLE,
      type: 'circle',
      source: PLACES_SOURCE,
      paint: {
        'circle-color': COLORS.amber,
        'circle-radius': ['interpolate', ['linear'], ['zoom'], 9, 5, 16, 9],
        'circle-stroke-color': COLORS.charcoal,
        'circle-stroke-width': 2,
      },
    },
    // The selected place is also bigger and has a Snow ring: selection is never only a colour.
    {
      id: LAYER_PLACES_SELECTED,
      type: 'circle',
      source: PLACES_SOURCE,
      filter: ['==', ['get', 'id'], -1],
      paint: {
        'circle-color': COLORS.amber,
        'circle-radius': 13,
        'circle-stroke-color': COLORS.snow,
        'circle-stroke-width': 3,
      },
    },
    {
      id: LAYER_PLACES_LABEL,
      type: 'symbol',
      source: PLACES_SOURCE,
      minzoom: 11,
      layout: {
        'text-field': ['get', 'name'],
        'text-font': FONT_MEDIUM,
        'text-size': 12,
        'text-anchor': 'top',
        'text-offset': [0, 1],
        'text-max-width': 9,
        'text-optional': true,
        // Nearest places keep their label when two collide.
        'symbol-sort-key': ['get', 'distance_m'],
      },
      paint: { 'text-color': COLORS.snow, 'text-halo-color': COLORS.charcoal, 'text-halo-width': 2 },
    },
  )

  return {
    version: 8,
    glyphs: GLYPHS_URL,
    // Warm light from behind and to the left of the view: roofs catch it, the walls that face the viewer stay in shade.
    light: { anchor: 'viewport', color: '#FFF4E0', intensity: 0.45, position: [1.3, 320, 45] },
    // The horizon hides the "end of the world" at 60 degrees and gives depth. Charcoal tones, no blue.
    sky: {
      'sky-color': '#1A1817',
      'horizon-color': '#4A423A',
      'fog-color': '#2B2724',
      'sky-horizon-blend': 0.6,
      'horizon-fog-blend': 0.7,
      'fog-ground-blend': 0.4,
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
