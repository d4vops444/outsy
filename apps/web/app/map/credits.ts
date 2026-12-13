// The terrain credits are read at runtime from /tiles/attribution.json (a local file, not versioned: the data
// providers are not named anywhere in this repository). The rule: no valid credits, no terrain (see style.ts).

export type Credit = { text: string; href?: string }

const MAX_CREDITS = 50
const MAX_TEXT = 300

/** `href` is kept only when it is a plain https URL. */
function safeHref(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined
  try {
    const url = new URL(value)
    return url.protocol === 'https:' ? url.href : undefined
  } catch {
    return undefined
  }
}

/**
 * Validates the parsed JSON of attribution.json: a non-empty array where every item has a non-empty `text`.
 * Anything else gives `null` (fail closed: the caller then shows no terrain). A bad `href` only loses the link, not the credit.
 */
export function parseCredits(json: unknown): Credit[] | null {
  if (!Array.isArray(json) || json.length === 0 || json.length > MAX_CREDITS) return null
  const credits: Credit[] = []
  for (const item of json) {
    if (typeof item !== 'object' || item === null) return null
    const { text, href } = item as { text?: unknown; href?: unknown }
    if (typeof text !== 'string' || text.trim() === '' || text.length > MAX_TEXT) return null
    const safe = safeHref(href)
    credits.push(safe ? { text: text.trim(), href: safe } : { text: text.trim() })
  }
  return credits
}

export const CREDITS_URL = '/tiles/attribution.json'

/** Reads and validates the credits; `null` on any failure (404, not JSON, wrong shape). */
export async function loadCredits(fetchFn: typeof fetch = fetch): Promise<Credit[] | null> {
  try {
    // A timeout counts as "no credits", so the terrain stays off.
    const res = await fetchFn(CREDITS_URL, { headers: { accept: 'application/json' }, signal: AbortSignal.timeout(5000) })
    if (!res.ok) return null
    return parseCredits(await res.json())
  } catch {
    return null
  }
}
