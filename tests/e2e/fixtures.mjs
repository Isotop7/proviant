// Shared fixtures for the browser end-to-end suite.
//
// The `app` fixture boots one server per test against a freshly seeded
// database, installs the two network stubs the flows need, and tears both down
// afterwards. Every spec uses it, so no flow can observe another flow's rows.
//
// The built-in `context` fixture is deliberately NOT overridden: replacing it
// would break `test.use({ viewport })` in the navigation spec and the
// locale/timezoneId pinning in playwright.config.mjs. The fixture hands out
// absolute URLs instead. `context` is already test-scoped in Playwright, so
// every test still gets its own cookies and storage.

import { test as base, expect } from '@playwright/test';

import { startServer } from './server.mjs';

// The barcode the manual-add flow types. It is absent from the seed on purpose:
// a create that matches an existing row is answered with a duplicate prompt
// instead of a new row (assets/js/productsCreate.js openDuplicatePrompt).
export const MANUAL_ADD_BARCODE = '4006381333900';
export const MANUAL_ADD_NAME = 'E2E Manual Product';

export const E2E_USERNAME = 'e2e';
export const E2E_PASSWORD = 'E2e-Harness-Pass1!';

// The raw token behind the seeded password-reset row. Only its SHA-256 digest
// is persisted, so it must change together with E2EResetToken in
// tests/e2e/seed/main.go.
export const E2E_RESET_TOKEN = 'e2e-password-reset-token';

// Matches the expect timeout in playwright.config.mjs, so a dialog that never
// opens fails as fast as any other assertion in the suite.
const DIALOG_OPEN_TIMEOUT_MS = 15_000;

export const test = base.extend({
  app: [
    async ({ page }, use) => {
      const server = await startServer();
      try {
        // productsCreate.js wipes the barcode field when the Open Food Facts
        // lookup fails, and the add button then refuses on checkValidity, so
        // the manual-add flow cannot run without a 200 here.
        await page.route('**/api/v1/products/openfoodfacts/**', async (route) => {
          const barcode = route.request().url().split('/').pop();
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: JSON.stringify({
              barcode,
              productName: MANUAL_ADD_NAME,
              categories: '',
              countries: '',
              imageUrl: '',
            }),
          });
        });

        // The meal plan page loads the household's recipes on DOMContentLoaded,
        // which the server proxies to the configured recipe provider. Stubbing
        // it keeps the navigation flow off the network. The pattern also covers
        // the recipes page's /suggestions?limit=… and the per-recipe paths, so a
        // future flow cannot silently reach the provider.
        await page.route(/\/api\/v1\/recipes(\/|\?|$)/, async (route) => {
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: '[]',
          });
        });

        await use({
          baseURL: server.baseURL,
          page,
          go: (path) => page.goto(`${server.baseURL}${path}`),
        });
      } finally {
        await server.stop();
      }
    },
    { scope: 'test' },
  ],
});

export { expect };

// Signs in through the real form. The auth spec performs the steps inline so it
// can assert on them; every other spec calls this.
export async function signIn(app) {
  await app.go('/web/auth');
  await app.page.fill('#auth-username', E2E_USERNAME);
  await app.page.fill('#auth-password', E2E_PASSWORD);
  await app.page.click('#btn-auth-submit');
  await app.page.waitForURL(DASHBOARD_URL);
}

// The login handler navigates to /web, which the server answers with a
// redirect to /web/ — so the trailing slash is optional and a plain glob for
// "**/web" never matches.
export const DASHBOARD_URL = /\/web\/?$/;

// Reads a catalog entry out of the page's own injected catalog. The server
// renders window.proviantI18n per page, so an assertion written this way holds
// in every language the catalogs carry instead of pinning English.
//
// A missing key throws here rather than reaching the matcher: toHaveText gets
// undefined, matches nothing and reports an expected value the reader cannot
// place.
export async function catalog(page, key) {
  const value = await page.evaluate((catalogKey) => globalThis.proviantI18n?.[catalogKey], key);
  if (typeof value !== 'string') {
    throw new Error(`window.proviantI18n carries no string for "${key}" on ${page.url()}`);
  }
  return value;
}

// Opens the add-product dialog and waits until it has finished opening.
//
// The dialog resets itself to its scan step on `shown.bs.dialog`, wiping the
// barcode field and re-hiding the product data. That event fires after the
// dialog is already visible, so filling the barcode as soon as the dialog
// appears races the reset and loses. The listener is installed before the click
// so the event cannot be missed, and both waits are bounded so a button that
// never acts or an event that never fires fails on them instead of on the test
// timeout.
export async function openAddProductDialog(app) {
  const shown = app.page.evaluate(
    () =>
      new Promise((resolve) => {
        document
          .getElementById('addProductModal')
          .addEventListener('shown.bs.dialog', () => resolve(true), { once: true });
      }),
  );
  // A click that times out leaves the evaluate pending, and the teardown then
  // rejects it with no handler attached.
  shown.catch(() => {});

  await app.page.click('#btnOpenAddProductModal', { timeout: DIALOG_OPEN_TIMEOUT_MS });
  await withTimeout(shown, DIALOG_OPEN_TIMEOUT_MS, '#addProductModal never fired shown.bs.dialog');
  await expect(app.page.locator('#addProductModal')).toBeVisible();
}

function withTimeout(promise, ms, message) {
  let timer;
  const expiry = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(`${message} within ${ms} ms`)), ms);
  });
  return Promise.race([promise, expiry]).finally(() => clearTimeout(timer));
}
