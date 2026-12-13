/**
 * Rounds a latitude or longitude to 3 decimals (about 111 m). Every point that leaves the
 * browser goes through this function (plan 7, D4), and it is called from one place only:
 * the composable that searches places.
 *
 * The rule is "the nearest value to the exact number the double stores, and exact ties go away
 * from zero". It is symmetric, f(-x) === -f(x), unlike Math.round, which sends -0.0625 to -0.062.
 * A number that prints as 8.4275 is stored slightly above or below the tie, so it can go either
 * way: that is fine for a privacy rounding. -0 is returned as 0 so the JSON body never says "-0".
 *
 * NaN and Infinity throw: nothing is sent.
 */
export function roundCoord(value: number): number {
  if (!Number.isFinite(value)) throw new RangeError('A coordinate must be a finite number')
  return Number(value.toFixed(3)) + 0
}
