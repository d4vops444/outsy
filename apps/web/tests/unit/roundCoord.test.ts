import { describe, expect, it } from 'vitest'
import { roundCoord } from '../../app/utils/roundCoord'

describe('roundCoord (3 decimals, about 111 m)', () => {
  it.each([
    [41.55034, 41.55],
    [-8.42749, -8.427],
    [41.5503, 41.55],
    [-8.427, -8.427],
    // The rule is "nearest to the exact value of the double, ties away from zero", so it is
    // symmetric: f(-x) === -f(x). A double that prints as ...5 may sit just below or above the tie.
    [8.4275, 8.428],
    [-8.4275, -8.428],
    [41.5505, 41.55],
    [-41.5505, -41.55],
    // Exact ties (0.0625 is representable): away from zero on both sides (Math.round would give -0.062).
    [0.0625, 0.063],
    [-0.0625, -0.063],
    [0, 0],
    [90, 90],
    [-90, -90],
    [180, 180],
    [-180, -180],
  ])('roundCoord(%s) = %s', (input, expected) => {
    expect(roundCoord(input)).toBe(expected)
  })

  it('never returns negative zero (it would print as "-0" in the JSON body)', () => {
    expect(Object.is(roundCoord(-0.0004), 0)).toBe(true)
    expect(Object.is(roundCoord(-0), 0)).toBe(true)
  })

  it.each([NaN, Infinity, -Infinity])('throws on %s, so nothing is sent', (input) => {
    expect(() => roundCoord(input)).toThrow(RangeError)
  })
})
