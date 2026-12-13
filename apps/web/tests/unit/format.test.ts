import { describe, expect, it } from 'vitest'
import { formatDistance } from '../../app/utils/formatDistance'

describe('formatDistance', () => {
  it.each([
    [0, 'en', '0 m'],
    [850, 'en', '850 m'],
    [999, 'en', '999 m'],
    [1000, 'en', '1 km'],
    [1234, 'en', '1.2 km'],
    [4999, 'en', '5 km'],
    [1234, 'pt-PT', '1,2 km'],
  ])('%s m in %s is "%s"', (metres, locale, expected) => {
    expect(formatDistance(metres, locale)).toBe(expected)
  })
})
