// Fails when the initial JS (what the server-rendered page loads, gzipped) passes the budget.
// Lazy chunks (prefetch, dynamic imports such as the future map) are not counted: that is the point.
import { spawn } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

export const BUDGET_BYTES = 150 * 1024

export const withinBudget = (bytes) => bytes <= BUDGET_BYTES

/**
 * @param {string} html server-rendered page
 * @param {(urlPath: string) => Buffer} read returns the bytes of a script served at that path
 */
export function initialJsGzipBytes(html, read) {
  const urls = new Set()
  for (const tag of html.match(/<(?:script|link)\b[^>]*>/g) ?? []) {
    const isScript = tag.startsWith('<script') && /\bsrc="[^"]+"/.test(tag)
    const isPreload = tag.startsWith('<link') && /\brel="modulepreload"/.test(tag)
    const url = (tag.match(isScript ? /\bsrc="([^"]+)"/ : /\bhref="([^"]+)"/) ?? [])[1]
    if ((isScript || isPreload) && url) urls.add(url)
  }
  if (urls.size === 0) throw new Error('no script found in the page: the HTML parser or the build is broken')
  let total = [...urls].reduce((sum, url) => sum + gzipSync(read(url)).length, 0)
  // Inline executable scripts (not JSON data blocks) also count.
  for (const m of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
    const [, attrs, body] = m
    if (!/\bsrc=/.test(attrs) && !/type="application\/json"/.test(attrs) && body) {
      total += gzipSync(Buffer.from(body)).length
    }
  }
  return total
}

async function main() {
  const root = new URL('../.output/', import.meta.url)
  // Port 0: the server picks a free port; Nitro prints it as "Listening on http://127.0.0.1:<port>".
  const server = spawn(process.execPath, [fileURLToPath(new URL('server/index.mjs', root))], {
    env: { ...process.env, PORT: '0', HOST: '127.0.0.1', NITRO_PORT: '0', NITRO_HOST: '127.0.0.1' },
    stdio: ['ignore', 'pipe', 'inherit'],
  })
  try {
    const base = await new Promise((resolve, reject) => {
      let out = ''
      const timer = setTimeout(() => reject(new Error('server did not start in 20 s; run `npm run build` first')), 20_000)
      server.once('exit', (code) => reject(new Error(`server exited with code ${code} before answering`)))
      server.stdout.on('data', (chunk) => {
        out += chunk
        const m = out.match(/Listening on (http:\/\/\S+)/)
        if (m) {
          clearTimeout(timer)
          resolve(m[1].replace(/\/$/, ''))
        }
      })
    })
    const res = await fetch(`${base}/en`)
    if (!res.ok) throw new Error(`GET /en answered ${res.status}`)
    const read = (urlPath) => readFileSync(fileURLToPath(new URL(`public${urlPath}`, root)))
    const bytes = initialJsGzipBytes(await res.text(), read)
    console.log(`check-bundle: initial JS ${(bytes / 1024).toFixed(1)} KB gzip (budget ${BUDGET_BYTES / 1024} KB)`)
    return withinBudget(bytes)
  } finally {
    server.kill()
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().then(
    (ok) => process.exit(ok ? 0 : 1),
    (err) => {
      console.error(`check-bundle: ${err.message}`)
      process.exit(1)
    },
  )
}
