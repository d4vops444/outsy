// Place categories: one colour and one icon each, shared by the map markers (style.ts, mapView.ts) and the list cards.
// They are the six slugs of the API Place (api/openapi.yaml, the taxonomy of the backend). The API always sends one, so there
// is no fallback category: `categoryOf` only reads it. Never guess one from the name.
import type { Place } from '../composables/usePlacesSearch'

export const CATEGORIES = ['eat', 'cafe', 'nature', 'culture', 'stay', 'do'] as const
export type Category = (typeof CATEGORIES)[number]

/** Name prefix of the marker glyphs registered in the map (`glyph-eat`, ...). The style reads the feature `category`. */
export const GLYPH_PREFIX = 'glyph-'

// `icon` is SVG path data on a 24x24 grid, drawn as a stroke (our own drawings, no external set): the map paints it on a canvas
// with Path2D and the cards draw the very same string in an inline <svg>. Glyphs are always Charcoal on the colour, so every
// pair must keep at least 3:1 (checked by tests/unit/categories.test.ts). Colour is never the only cue: the six icons differ.
export const CATEGORY_LOOK: Record<Category, { color: string; icon: string }> = {
  eat: { color: '#F0782A', icon: 'M6 3v5a2.5 2.5 0 0 0 5 0V3M8.5 3v18M17 21V3c-2 1.5-3 4-3 8h3' }, // fork and knife (was "food")
  cafe: { color: '#D8B98F', icon: 'M4 9h12v4a5 5 0 0 1-5 5H9a5 5 0 0 1-5-5zM16 10h1.5a2.5 2.5 0 0 1 0 5H16M8 3v3M12 3v3' }, // cup with steam
  nature: { color: '#58B87A', icon: 'M12 3 6 11h3l-4 6h14l-4-6h3zM12 17v4' }, // tree
  culture: { color: '#5FB5D6', icon: 'M3 9l9-5 9 5zM6 12v6M10 12v6M14 12v6M18 12v6M4 21h16' }, // columns under a pediment
  stay: { color: '#A98BEA', icon: 'M3 19V6M3 15h18v4M21 15v-3a3 3 0 0 0-3-3h-8v6M6.5 12.5h.01' }, // bed (was "lodging")
  do: { color: '#E5708F', icon: 'M13 3 5 13h6l-1 8 8-10h-6z' }, // lightning bolt
}

/** Colour of the glyph on top of every category colour. */
export const GLYPH_COLOR = '#1A1817'

/** The category of a place: what the API sent. */
export function categoryOf(place: Place): Category {
  return place.category
}
