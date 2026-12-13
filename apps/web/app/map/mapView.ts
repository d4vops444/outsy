// The only module that imports MapLibre and PMTiles. MapView.client.vue loads it with a dynamic import() after
// hydration, so both libraries live in their own chunk and never count towards the initial JS budget.
import { Map as MapLibreMap, NavigationControl, addProtocol, setWorkerUrl } from 'maplibre-gl'
import type { GeoJSONSource } from 'maplibre-gl'
import 'maplibre-gl/dist/maplibre-gl.css'
import { Protocol } from 'pmtiles'
// Our own worker file (same origin, so `worker-src 'self'` is enough and no blob: is needed).
// MapLibre's default worker URL is derived from the bundle's own URL, which does not exist after bundling.
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url'
import type { Place } from '../composables/usePlacesSearch'
import { CATEGORIES, CATEGORY_LOOK, GLYPH_COLOR, GLYPH_PREFIX } from './categories'
import type { Category } from './categories'
import type { Credit } from './credits'
import { placesToGeoJSON } from './places'
import { buildStyle, CAMERA, LAYER_PLACES_CIRCLE, LAYER_PLACES_HIT, LAYER_PLACES_SELECTED, PLACES_SOURCE } from './style'
import './map.css'

export type MapOptions = {
  container: HTMLElement
  center: { lat: number; lon: number }
  basemap: boolean
  terrain: readonly Credit[] | null
  /** Strings of MapLibre's own controls (`Map.Title`, `NavigationControl.ZoomIn`, ...), already translated. */
  locale: Record<string, string>
  reducedMotion: boolean
  /** The user moved the map (mouse, touch, keyboard or the zoom buttons), not code. */
  onUserMove: () => void
  onSelect: (id: number) => void
}

export type MapHandle = {
  setPlaces: (places: readonly Place[]) => void
  setSelected: (id: number | null) => void
  /** Centres the map on a place: a jump with `prefers-reduced-motion`, otherwise a short flight. */
  focusPlace: (place: Place) => void
  getCenter: () => { lat: number; lon: number }
  focusCanvas: () => void
  destroy: () => void
}

// One glyph per category, drawn on a canvas from the SVG path in categories.ts (no sprite file, nothing to download).
// 48 px at pixelRatio 2 = 24 CSS px; Charcoal on the disc colour. Without a 2D canvas the disc alone still marks the place.
function glyphImage(category: Category): ImageData | null {
  const size = 48
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = size
  const ctx = canvas.getContext('2d')
  if (!ctx) return null
  ctx.scale(size / 24, size / 24)
  ctx.strokeStyle = GLYPH_COLOR
  ctx.lineWidth = 2.2
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  ctx.stroke(new Path2D(CATEGORY_LOOK[category].icon))
  return ctx.getImageData(0, 0, size, size)
}

let ready = false
function setupOnce() {
  if (ready) return
  ready = true
  setWorkerUrl(workerUrl)
  // The data is read from our own origin with Range requests (ADR 0007); the browser never talks to anyone else.
  addProtocol('pmtiles', new Protocol().tile)
}

export function mountMap(o: MapOptions): MapHandle {
  setupOnce()
  const map = new MapLibreMap({
    container: o.container,
    style: buildStyle({ basemap: o.basemap, terrain: o.terrain }),
    center: [o.center.lon, o.center.lat],
    zoom: CAMERA.zoom,
    pitch: CAMERA.pitch,
    bearing: CAMERA.bearing,
    maxPitch: CAMERA.maxPitch,
    // The position must never reach the URL (plan 4.2, ADR 0004).
    hash: false,
    canvasContextAttributes: { antialias: false },
    // A phone at 3x would draw 9 pixels per CSS pixel: cap it at 2.
    pixelRatio: Math.min(globalThis.devicePixelRatio || 1, 2),
    // Our own attribution component replaces MapLibre's (it also lists the terrain credits).
    attributionControl: false,
    locale: o.locale,
    fadeDuration: o.reducedMotion ? 0 : 300,
  })
  map.addControl(new NavigationControl({ visualizePitch: true }), 'top-right')

  // Errors can carry tile or glyph URLs (an area being viewed): never log them (plan 4.2). A missing tile just stays empty.
  map.on('error', () => {})

  let loaded = false
  let places: readonly Place[] = []
  let selected: number | null = null
  const apply = () => {
    if (!loaded) return
    ;(map.getSource(PLACES_SOURCE) as GeoJSONSource).setData(placesToGeoJSON(places))
    map.setFilter(LAYER_PLACES_SELECTED, ['==', ['get', 'id'], selected ?? -1])
  }
  // Our places live in a GeoJSON source of the style itself: they can be drawn as soon as the style is parsed, without
  // waiting for the first tiles ('load').
  map.once('style.load', () => {
    for (const category of CATEGORIES) {
      const image = glyphImage(category)
      if (image) map.addImage(GLYPH_PREFIX + category, image, { pixelRatio: 2 })
    }
    loaded = true
    apply()
  })

  // Read by the e2e tests (they wait on a condition, not on a timer): 'idle' is true when the camera has stopped and
  // every tile is drawn; 'placesRendered' lists the ids of our places that are really on screen. No coordinates.
  const state = o.container.dataset
  state.mapIdle = 'false'
  map.on('idle', () => {
    const ids = new Set(map.queryRenderedFeatures({ layers: [LAYER_PLACES_CIRCLE] }).map((f) => f.properties.id))
    state.placesRendered = [...ids].sort((a, b) => a - b).join(',')
    state.mapIdle = 'true'
  })
  map.on('movestart', (e) => {
    state.mapIdle = 'false'
    if (e.originalEvent) o.onUserMove()
  })
  map.on('click', LAYER_PLACES_HIT, (e) => {
    const id = e.features?.[0]?.properties?.id
    if (typeof id === 'number') o.onSelect(id)
  })
  map.on('mouseenter', LAYER_PLACES_HIT, () => (map.getCanvas().style.cursor = 'pointer'))
  map.on('mouseleave', LAYER_PLACES_HIT, () => (map.getCanvas().style.cursor = ''))

  return {
    setPlaces(next) {
      places = next
      apply()
    },
    setSelected(id) {
      selected = id
      apply()
    },
    focusPlace(place) {
      const center: [number, number] = [place.lon, place.lat]
      if (o.reducedMotion) map.jumpTo({ center })
      else map.flyTo({ center, zoom: Math.max(map.getZoom(), CAMERA.zoom), essential: false })
    },
    getCenter() {
      const c = map.getCenter()
      return { lat: c.lat, lon: c.lng }
    },
    focusCanvas() {
      map.getCanvas().focus()
    },
    destroy() {
      map.remove()
    },
  }
}
