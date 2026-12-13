import { describe, expect, it } from 'vitest'
import { loadCredits, parseCredits } from '../../app/map/credits'
import { hasPmtiles } from '../../app/map/probe'

// All names here are invented ("Example Source"): real credits never go in the repository.
describe('parseCredits', () => {
  it('accepts a non-empty list and trims the text', () => {
    expect(parseCredits([{ text: '  Example Source A  ' }])).toEqual([{ text: 'Example Source A' }])
  })

  it('keeps an https link and drops any other', () => {
    const out = parseCredits([
      { text: 'A', href: 'https://example.org/a' },
      { text: 'B', href: 'http://example.org/b' },
      { text: 'C', href: 'javascript:alert(1)' },
      { text: 'D', href: 42 },
      { text: 'E', href: 'not a url' },
    ])
    expect(out).toEqual([{ text: 'A', href: 'https://example.org/a' }, { text: 'B' }, { text: 'C' }, { text: 'D' }, { text: 'E' }])
  })

  it.each([
    ['not an array', { text: 'A' }],
    ['null', null],
    ['an empty array', []],
    ['an item that is not an object', ['Example Source A']],
    ['an item with no text', [{ href: 'https://example.org' }]],
    ['an item with blank text', [{ text: '   ' }]],
    ['an item with a text that is not a string', [{ text: 5 }]],
    ['a valid item followed by a bad one', [{ text: 'A' }, { text: '' }]],
    ['a text that is far too long', [{ text: 'x'.repeat(301) }]],
    ['too many items', Array.from({ length: 51 }, (_, i) => ({ text: `Example ${i}` }))],
  ])('rejects %s (no valid credits means no terrain)', (_name, input) => {
    expect(parseCredits(input)).toBeNull()
  })
})

describe('loadCredits', () => {
  const answer = (body: BodyInit, status = 200) => (() => Promise.resolve(new Response(body, { status }))) as typeof fetch

  it('asks with a timeout signal (a slow server counts as no credits)', async () => {
    let signal: AbortSignal | null | undefined
    const spy = ((_url: string, init?: RequestInit) => {
      signal = init?.signal
      return Promise.resolve(new Response('[]'))
    }) as typeof fetch
    await loadCredits(spy)
    expect(signal).toBeInstanceOf(AbortSignal)
  })

  it('reads the credits', async () => {
    expect(await loadCredits(answer('[{"text":"Example Source A"}]'))).toEqual([{ text: 'Example Source A' }])
  })

  it.each([
    ['404', answer('nope', 404)],
    ['HTML instead of JSON', answer('<!doctype html>')],
    ['a wrong shape', answer('{"a":1}')],
    ['a network failure', (() => Promise.reject(new TypeError('offline'))) as typeof fetch],
  ])('gives null on %s', async (_name, fetchFn) => {
    expect(await loadCredits(fetchFn)).toBeNull()
  })
})

describe('hasPmtiles', () => {
  const answer = (body: BodyInit | null, status = 206) => (() => Promise.resolve(new Response(body, { status }))) as typeof fetch

  it('is true when the first bytes are the PMTiles magic', async () => {
    expect(await hasPmtiles('/tiles/x.pmtiles', answer('PMTiles\x03rest of the header'))).toBe(true)
  })

  it('also works when the server ignores Range and answers 200', async () => {
    expect(await hasPmtiles('/tiles/x.pmtiles', answer('PMTiles\x03rest', 200))).toBe(true)
  })

  it.each([
    ['404', answer('Not found', 404)],
    ['an HTML fallback page with 200', answer('<!doctype html><html>', 200)],
    ['an empty body', answer(null)],
    ['a network failure', (() => Promise.reject(new TypeError('offline'))) as typeof fetch],
  ])('is false on %s', async (_name, fetchFn) => {
    expect(await hasPmtiles('/tiles/x.pmtiles', fetchFn)).toBe(false)
  })

  it('asks for the first 7 bytes only, with a timeout signal', async () => {
    let range: string | null = null
    let signal: AbortSignal | null | undefined
    const spy = ((_url: string, init?: RequestInit) => {
      signal = init?.signal
      range = new Headers(init?.headers).get('range')
      return Promise.resolve(new Response('PMTiles', { status: 206 }))
    }) as typeof fetch
    await hasPmtiles('/tiles/x.pmtiles', spy)
    expect(range).toBe('bytes=0-6')
    expect(signal).toBeInstanceOf(AbortSignal)
  })
})
