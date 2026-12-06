// Playwright configuration for the browser end-to-end suite.
//
// Chromium only: the issue asks for one browser, and a second project would
// double the CI cost for coverage the app does not target.
//
// retries is 0 on purpose. The issue is explicit that a flaky browser test in
// the default gate is worse than no test, and a retry hides exactly that.

import { defineConfig, devices } from '@playwright/test';

const isCI = Boolean(process.env.CI);

export default defineConfig({
  testDir: './specs',
  // The Go build and the seed template are produced here, once per run, so a
  // cold build cache cannot eat a test's timeout.
  globalSetup: './global-setup.mjs',
  fullyParallel: true,
  forbidOnly: isCI,
  retries: 0,
  workers: isCI ? 2 : undefined,
  timeout: 60_000,
  expect: { timeout: 15_000 },
  reporter: isCI ? [['github'], ['list']] : [['list']],
  outputDir: '../../test-results',
  use: {
    // The server resolves its language from the user, then the household, then
    // Accept-Language, then the default. Pinning the locale and the zone keeps
    // date and number assertions identical on a laptop and on a runner.
    locale: 'en-US',
    timezoneId: 'UTC',
    // The service worker serves /assets/css/main.css cache-first, so a stale
    // stylesheet from a previous run would silently break a flow.
    serviceWorkers: 'block',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
