import { defineConfig, devices } from '@playwright/test'

const port = Number(process.env.E2E_PORT ?? 3000)
// E2E_BASE_URL points the tests at a server that is already running (for example the dev server with the map
// tiles mounted, see README "Map"). Without it, the production build is started below.
const external = process.env.E2E_BASE_URL
const baseURL = external ?? `http://127.0.0.1:${port}`

// The e2e tests run against the production build (`npm run build` first), because the CSP
// and the security headers only exist there.
export default defineConfig({
  testDir: 'tests/e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  use: {
    baseURL,
    locale: 'en-US',
    trace: 'off',
    // The map needs WebGL 2, and headless Chromium has no GPU: SwiftShader is its software renderer. These flags make
    // it available (and the same way on every machine); without them the tests would only see the "no WebGL" message.
    launchOptions: {
      args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'],
    },
  },
  projects: [
    { name: 'desktop-1440', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
    {
      name: 'mobile-390',
      use: { ...devices['Desktop Chrome'], viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
    },
  ],
  webServer: external
    ? undefined
    : {
        command: 'node .output/server/index.mjs',
        url: baseURL,
        reuseExistingServer: false,
        timeout: 30_000,
        env: { PORT: String(port), HOST: '127.0.0.1' },
      },
})
