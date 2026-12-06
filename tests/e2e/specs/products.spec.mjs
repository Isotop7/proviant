// Add a product manually, and mark a product consumed.

import {
  expect,
  MANUAL_ADD_BARCODE,
  MANUAL_ADD_NAME,
  openAddProductDialog,
  signIn,
  test,
} from '../fixtures.mjs';

test('adding a product by typing its barcode creates a row', async ({ app }) => {
  await signIn(app);
  await app.go('/web/products');

  // The header button is d-none md:d-flex, so it needs the default desktop
  // viewport — the mobile path is the bottom nav's scan entry.
  await openAddProductDialog(app);

  // The barcode field listens on `input`, so fill() drives the lookup. The
  // lookup is stubbed in the fixture: without a 200 the handler wipes the
  // field and the add button refuses on checkValidity.
  await app.page.fill('#barcode', MANUAL_ADD_BARCODE);

  // Revealing #productData advances the dialog to its form step.
  await expect(app.page.locator('#modalStepForm')).toBeVisible();
  await expect(app.page.locator('#productData')).not.toHaveClass(/d-none/);

  await app.page.fill('#productName', MANUAL_ADD_NAME);
  await app.page.fill('#expireAt', '2099-12-31');

  // The button stays disabled until the duplicate check answers.
  await expect(app.page.locator('#btnAddProduct')).toBeEnabled();
  await app.page.click('#btnAddProduct');

  // The success toast is suppressed on this page: products.js replaces
  // proviant.showFeedback with a switch to the dialog's inline success step.
  // The name element carries the catalog's "… added" sentence, so it is
  // matched as a substring rather than for equality.
  await expect(app.page.locator('#modalStepSuccess')).toBeVisible();
  await expect(app.page.locator('#modalSuccessName')).toContainText(MANUAL_ADD_NAME);
});

test('marking a product consumed removes it from the active list', async ({ app }) => {
  await signIn(app);

  // The seeded product with id 1. The handler reads the id from the page's
  // #labelProductID chip, not from a data attribute.
  await app.go('/web/products/1/edit');
  await expect(app.page.locator('#labelProductID')).toHaveText('1');
  await expect(app.page.locator('#btnConsumeProduct')).toBeVisible();

  // On 200 the handler navigates to /web/products; the offline branch (202 with
  // a queued mutation) shows a toast and stays put, so the navigation itself is
  // part of the assertion.
  await app.page.click('#btnConsumeProduct');
  await app.page.waitForURL('**/web/products');

  // Consuming soft-deletes the row, so it leaves the default query.
  await expect(app.page.locator('.list-row[data-id="1"]')).toHaveCount(0);
  await expect(app.page.locator('.list-row[data-id="2"]')).toHaveCount(1);
});
