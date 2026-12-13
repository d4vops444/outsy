// Is a PMTiles file really installed at this URL? A missing file can answer 404, or 200 with the app's HTML
// (a fallback page), so the status alone is not enough: we read the first 7 bytes and compare them with the magic.
const MAGIC = 'PMTiles'
/** A probe that takes longer than this counts as "not installed": the map must not wait for a slow server. */
export const PROBE_TIMEOUT_MS = 5000

export async function hasPmtiles(url: string, fetchFn: typeof fetch = fetch): Promise<boolean> {
  try {
    const res = await fetchFn(url, {
      headers: { range: `bytes=0-${MAGIC.length - 1}` },
      signal: AbortSignal.timeout(PROBE_TIMEOUT_MS),
    })
    if (!res.ok || !res.body) return false
    // Read only the first chunk and stop: a server that ignores Range would otherwise send the whole file.
    const reader = res.body.getReader()
    const { value } = await reader.read()
    await reader.cancel()
    return value !== undefined && new TextDecoder().decode(value.subarray(0, MAGIC.length)) === MAGIC
  } catch {
    return false
  }
}
