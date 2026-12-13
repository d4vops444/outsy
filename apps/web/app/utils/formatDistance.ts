/** Distance from the API (whole metres) as text: "850 m", "1.2 km" (or "1,2 km" in Portuguese). */
export function formatDistance(metres: number, locale: string): string {
  if (metres < 1000) return `${metres} m`
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(metres / 1000)} km`
}
