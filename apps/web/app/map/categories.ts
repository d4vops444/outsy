// Place categories: one colour and one icon each, shared by the map markers (style.ts, mapView.ts) and the list cards.
// The API Place has NO category field yet (api/openapi.yaml), so `categoryOf` is the single place that decides it and
// returns 'other' for everything. When the API exposes a category, ONLY `categoryOf` changes. Never guess one from the name.
import type { Place } from '../composables/usePlacesSearch'

export const CATEGORIES = ['food', 'nature', 'lodging', 'other'] as const
export type Category = (typeof CATEGORIES)[number]

/** Name prefix of the marker glyphs registered in the map (`glyph-food`, ...). The style reads the feature `category`. */
export const GLYPH_PREFIX = 'glyph-'

// `icon` is SVG path data on a 24x24 grid, drawn as a stroke (our own drawings, no external set): the map paints it on a canvas
// with Path2D and the cards draw the very same string in an inline <svg>. Glyphs are always Charcoal on the colour, so every
// pair must keep at least 3:1 (checked by tests/unit/categories.test.ts).
export const CATEGORY_LOOK: Record<Category, { color: string; icon: string }> = {
  food: { color: '#F0782A', icon: 'M6 3v5a2.5 2.5 0 0 0 5 0V3M8.5 3v18M17 21V3c-2 1.5-3 4-3 8h3' },
  nature: { color: '#58B87A', icon: 'M12 3 6 11h3l-4 6h14l-4-6h3zM12 17v4' },
  lodging: { color: '#A98BEA', icon: 'M3 19V6M3 15h18v4M21 15v-3a3 3 0 0 0-3-3h-8v6M6.5 12.5h.01' },
  other: { color: '#B9B1A6', icon: 'M12 5l7 7-7 7-7-7z' },
}

/** Colour of the glyph on top of every category colour. */
export const GLYPH_COLOR = '#1A1817'

/** The category of a place. Always 'other' until the API sends one (see the top of this file). */
export function categoryOf(_place: Place): Category {
  return 'other'
}
