import type { Place } from '../composables/usePlacesSearch'
import { categoryOf } from './categories'

// GeoJSON order is [longitude, latitude]. Names are third-party text: they stay plain properties and are
// drawn by a `symbol` layer (text), never inserted as HTML. `category` is what the marker layers read for colour and icon.
export function placesToGeoJSON(places: readonly Place[]) {
  return {
    type: 'FeatureCollection' as const,
    features: places.map((p) => ({
      type: 'Feature' as const,
      geometry: { type: 'Point' as const, coordinates: [p.lon, p.lat] },
      properties: { id: p.id, name: p.name, distance_m: p.distance_m, category: categoryOf(p) },
    })),
  }
}
