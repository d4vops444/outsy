import { describe, expect, it } from 'vitest'
import { placesToGeoJSON } from '../../app/map/places'

describe('placesToGeoJSON', () => {
  it('puts longitude first and keeps names as plain properties (text, never HTML)', () => {
    const geo = placesToGeoJSON([{ id: 2, name: 'Jardim <b>da</b> Sé', lat: 41.5511, lon: -8.4262, distance_m: 1234, category: 'nature' }])
    expect(geo.type).toBe('FeatureCollection')
    expect(geo.features[0]).toEqual({
      type: 'Feature',
      geometry: { type: 'Point', coordinates: [-8.4262, 41.5511] },
      properties: { id: 2, name: 'Jardim <b>da</b> Sé', distance_m: 1234, category: 'nature' },
    })
  })

  it('gives an empty collection for no places', () => {
    expect(placesToGeoJSON([]).features).toEqual([])
  })
})
