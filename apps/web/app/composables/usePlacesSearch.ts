import createClient from 'openapi-fetch'
import { ref } from 'vue'
import type { components, paths } from '../api/schema'
import { roundCoord } from '../utils/roundCoord'

export type Place = components['schemas']['Place']
export type SearchStatus = 'idle' | 'loading' | 'success' | 'error'

// No geolocation in this issue (D5): the search is around the Se of Braga, a public landmark.
export const BRAGA_CENTER = { lat: 41.5503, lon: -8.427 }
export const SEARCH_RADIUS_M = 5000
const SEARCH_LIMIT = 50

type ErrorCode = components['schemas']['Error']['code']
// If the contract gains a code, this stops compiling; the locales test also fails until it is translated.
const KNOWN_CODES: Record<ErrorCode, true> = {
  invalid_body: true,
  body_too_large: true,
  unsupported_media_type: true,
  invalid_coordinates: true,
  invalid_radius: true,
  invalid_limit: true,
  invalid_mode: true,
  invalid_minutes: true,
  no_road_nearby: true,
  routing_unavailable: true,
  internal: true,
}

/** i18n key for an API error body. Only `code` is read: `message` is for debugging and is never shown. */
function errorKeyOf(error: unknown): string {
  const code = typeof error === 'object' && error !== null ? (error as { code?: unknown }).code : undefined
  return typeof code === 'string' && Object.hasOwn(KNOWN_CODES, code) ? `errors.${code}` : 'errors.generic'
}

type Options = { fetch?: typeof globalThis.fetch; baseUrl?: string }

/**
 * Searches places around a point. Browser only: call `search` from `onMounted`, never during SSR.
 * The generated client (`api/schema.d.ts`) builds the request: POST /api/places/search, JSON body, no query.
 */
export function usePlacesSearch(options: Options = {}) {
  const status = ref<SearchStatus>('idle')
  const places = ref<Place[]>([])
  const errorKey = ref<string | null>(null)

  const fail = (key: string) => {
    places.value = []
    errorKey.value = key
    status.value = 'error'
  }

  async function search(center: { lat: number; lon: number }) {
    status.value = 'loading'
    errorKey.value = null

    let body
    try {
      body = { lat: roundCoord(center.lat), lon: roundCoord(center.lon), radius_m: SEARCH_RADIUS_M, limit: SEARCH_LIMIT }
    } catch {
      return fail('errors.invalid_coordinates')
    }

    try {
      const client = createClient<paths>({
        baseUrl: options.baseUrl ?? `${globalThis.location.origin}/api`,
        fetch: options.fetch,
      })
      const { data, error } = await client.POST('/places/search', { body })
      if (error !== undefined) return fail(errorKeyOf(error))
      if (!Array.isArray(data?.places)) return fail('errors.generic')
      places.value = data.places
      status.value = 'success'
    } catch (e) {
      // fetch() rejects with a TypeError when the network is down; anything else is unexpected.
      fail(e instanceof TypeError ? 'errors.network' : 'errors.generic')
    }
  }

  return { status, places, errorKey, search }
}
