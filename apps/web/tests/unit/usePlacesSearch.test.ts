import { describe, expect, it } from 'vitest'
import { BRAGA_CENTER, usePlacesSearch } from '../../app/composables/usePlacesSearch'

const BASE = 'http://localhost/api'
const place = { id: 1, name: '[dev] Braga 1 km N', lat: 41.5593, lon: -8.427, distance_m: 1000, category: 'eat' as const }

type Call = { url: string; method: string; body: unknown }

function fake(respond: () => Response | Promise<Response>) {
  const calls: Call[] = []
  const fetch = async (input: Request | string | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : new Request(input, init)
    calls.push({ url: req.url, method: req.method, body: JSON.parse((await req.clone().text()) || 'null') })
    return respond()
  }
  return { fetch: fetch as typeof globalThis.fetch, calls }
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } })

describe('usePlacesSearch', () => {
  it('POSTs to /api/places/search with a URL that carries no coordinates and no query', async () => {
    const { fetch, calls } = fake(() => json(200, { places: [place] }))
    await usePlacesSearch({ fetch, baseUrl: BASE }).search({ lat: 41.55034, lon: -8.42749 })
    expect(calls).toHaveLength(1)
    expect(calls[0]!.method).toBe('POST')
    expect(calls[0]!.url).toBe('http://localhost/api/places/search')
    expect(calls[0]!.url).not.toMatch(/\d{2}\.\d|\?|#|lat|lon/)
  })

  it('sends rounded coordinates, an integer radius in metres and limit 50', async () => {
    const { fetch, calls } = fake(() => json(200, { places: [] }))
    await usePlacesSearch({ fetch, baseUrl: BASE }).search({ lat: 41.55034, lon: -8.42749 })
    expect(calls[0]!.body).toEqual({ lat: 41.55, lon: -8.427, radius_m: 5000, limit: 50 })
  })

  it('searches around the Se of Braga by default (no geolocation)', () => {
    expect(BRAGA_CENTER).toEqual({ lat: 41.5503, lon: -8.427 })
  })

  it('refuses to send a point that is not a finite number', async () => {
    const { fetch, calls } = fake(() => json(200, { places: [] }))
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    await s.search({ lat: NaN, lon: -8.4 })
    expect(calls).toHaveLength(0)
    expect(s.status.value).toBe('error')
    expect(s.errorKey.value).toBe('errors.invalid_coordinates')
  })

  it('goes loading -> success with the places in the order of the API', async () => {
    let release!: () => void
    const gate = new Promise<void>((r) => (release = r))
    const second = { ...place, id: 2, name: 'Second', distance_m: 2000 }
    const { fetch } = fake(async () => {
      await gate
      return json(200, { places: [place, second] })
    })
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    expect(s.status.value).toBe('idle')
    const done = s.search(BRAGA_CENTER)
    await Promise.resolve()
    expect(s.status.value).toBe('loading')
    release()
    await done
    expect(s.status.value).toBe('success')
    expect(s.places.value.map((p) => p.id)).toEqual([1, 2])
    expect(s.errorKey.value).toBeNull()
  })

  it('an empty array is a success with no places (the empty state)', async () => {
    const { fetch } = fake(() => json(200, { places: [] }))
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    await s.search(BRAGA_CENTER)
    expect(s.status.value).toBe('success')
    expect(s.places.value).toEqual([])
  })

  it.each([
    [400, 'invalid_body'],
    [413, 'body_too_large'],
    [415, 'unsupported_media_type'],
    [422, 'invalid_coordinates'],
    [422, 'invalid_radius'],
    [422, 'invalid_limit'],
    [422, 'invalid_mode'],
    [422, 'invalid_minutes'],
    [422, 'no_road_nearby'],
    [503, 'routing_unavailable'],
    [500, 'internal'],
  ])('%s with code %s -> errors.%s, and the server message is never kept', async (status, code) => {
    const { fetch } = fake(() => json(status, { code, message: 'SERVER TEXT 41.5503' }))
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    await s.search(BRAGA_CENTER)
    expect(s.status.value).toBe('error')
    expect(s.errorKey.value).toBe(`errors.${code}`)
    expect(JSON.stringify(s.errorKey.value)).not.toContain('SERVER TEXT')
    expect(s.places.value).toEqual([])
  })

  it.each([
    ['an unknown code', () => json(500, { code: 'new_code_from_the_future', message: 'x' })],
    ['a code that is not a string', () => json(500, { code: 7, message: 'x' })],
    ['a prototype key as code', () => json(500, { code: 'constructor', message: 'x' })],
    ['an HTML error page from a proxy', () => new Response('<html>Bad gateway</html>', { status: 502 })],
    ['a 200 with a body of the wrong shape', () => json(200, { nope: true })],
  ])('%s -> the generic message', async (_name, respond) => {
    const { fetch } = fake(respond)
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    await s.search(BRAGA_CENTER)
    expect(s.status.value).toBe('error')
    expect(s.errorKey.value).toBe('errors.generic')
  })

  it('the network being down -> errors.network', async () => {
    const s = usePlacesSearch({
      fetch: (async () => {
        throw new TypeError('Failed to fetch')
      }) as typeof globalThis.fetch,
      baseUrl: BASE,
    })
    await s.search(BRAGA_CENTER)
    expect(s.status.value).toBe('error')
    expect(s.errorKey.value).toBe('errors.network')
  })

  it('a new search after an error clears the error', async () => {
    let ok = false
    const { fetch } = fake(() => (ok ? json(200, { places: [place] }) : json(500, { code: 'internal', message: 'x' })))
    const s = usePlacesSearch({ fetch, baseUrl: BASE })
    await s.search(BRAGA_CENTER)
    expect(s.errorKey.value).toBe('errors.internal')
    ok = true
    await s.search(BRAGA_CENTER)
    expect(s.errorKey.value).toBeNull()
    expect(s.places.value).toHaveLength(1)
  })
})
