import tailwindcss from '@tailwindcss/vite'

// Dev-only proxy target. Not a secret: it is the address of our own API.
const apiOrigin = process.env.API_ORIGIN ?? 'http://127.0.0.1:8080'

// Dev server in Docker on Windows: bind mounts do not forward file events, so watch by polling.
// Set WEB_DEV_POLLING=1 (see README). Off by default: polling costs CPU.
const watch = process.env.WEB_DEV_POLLING === '1' ? { usePolling: true, interval: 500 } : undefined

export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  telemetry: false,
  devtools: { enabled: false },
  ssr: true,

  modules: ['@nuxtjs/i18n', 'nuxt-security'],
  css: ['~/assets/css/main.css'],
  vite: { plugins: [tailwindcss()], server: { watch } },
  watchers: { chokidar: watch },

  // Styles stay in external files so `style-src 'self'` needs no 'unsafe-inline'.
  features: { inlineStyles: false },

  i18n: {
    strategy: 'prefix',
    defaultLocale: 'en',
    locales: [
      { code: 'en', language: 'en', name: 'English', file: 'en.json' },
      { code: 'pt', language: 'pt-PT', name: 'Português', file: 'pt-PT.json' },
    ],
    // No cookie: "/" is redirected by Accept-Language (pt-* -> /pt, anything else -> /en).
    // The language links point at /en and /pt, which are never redirected.
    detectBrowserLanguage: { useCookie: false, redirectOn: 'root', fallbackLocale: 'en' },
  },

  // ADR 0007: the browser only talks to our own origin (plan 7.1).
  security: {
    // Only headers and CSP: everything else in nuxt-security stays off.
    rateLimiter: false,
    xssValidator: false,
    corsHandler: false,
    allowedMethodsRestricter: false,
    requestSizeLimiter: false,
    removeLoggers: false,
    headers: {
      contentSecurityPolicy: {
        'default-src': ["'none'"],
        // 'nonce-{{nonce}}' is filled per request by nuxt-security for the scripts Nuxt injects.
        'script-src': ["'self'", "'nonce-{{nonce}}'"],
        'script-src-attr': ["'none'"],
        'style-src': ["'self'"],
        'img-src': ["'self'", 'data:', 'blob:'],
        'font-src': ["'self'"],
        'connect-src': ["'self'"],
        'worker-src': ["'self'", 'blob:'],
        'manifest-src': ["'self'"],
        'frame-src': ["'none'"],
        'media-src': ["'none'"],
        'base-uri': ["'none'"],
        'form-action': ["'self'"],
        'frame-ancestors': ["'none'"],
        'object-src': ["'none'"],
        'upgrade-insecure-requests': false,
      },
      permissionsPolicy: { geolocation: [], camera: [], microphone: [] },
      // No COEP: nothing here needs cross-origin isolation, and it would only add breakage risk.
      crossOriginEmbedderPolicy: false,
      xFrameOptions: 'DENY',
      // HSTS belongs to the HTTPS reverse proxy (issue #30), not to the app.
      strictTransportSecurity: false,
    },
  },

  nitro: {
    devProxy: {
      '/api': { target: apiOrigin, changeOrigin: true },
    },
  },

  $development: {
    // The Vite HMR client needs inline scripts and ws:, so the CSP is off in dev.
    // The CSP that counts is the production one, checked by the e2e tests.
    security: { headers: { contentSecurityPolicy: false } },
  },
})
