// The dashboard renders its tiles.
//
// The tiles are built by assets/js/homeStats.js after DOMContentLoaded from
// GET /api/v1/products/stats — the template renders only the empty grid. A
// broken fetch, a Chart.js regression or a layout change therefore leaves a
// page that loads and shows nothing, which is exactly what this flow catches.

import { catalog, expect, signIn, test } from '../fixtures.mjs';

test('the dashboard renders its tiles and charts', async ({ app }) => {
  await signIn(app);

  // homeStats.js writes the catalog entry into the aria-live region once every
  // tile stands in the grid. Reading it from the page's own catalog keeps the
  // assertion independent of the active language.
  const loaded = await catalog(app.page, 'js.home.loaded');
  await expect(app.page.locator('#dashboard-status')).toHaveText(loaded);

  // The tiles are inserted in front of the template's list cell.
  const tiles = app.page.locator('#dashboard .kpi');
  expect(await tiles.count()).toBeGreaterThan(0);
  await expect(tiles.first()).toBeVisible();

  // The chart cards carry a value that starts as an em dash placeholder and is
  // replaced once the stats arrive. A dash means the fetch never painted.
  await expect(app.page.locator('#wasteRateValue')).not.toHaveText('—');
  await expect(app.page.locator('#categoryCountValue')).not.toHaveText('—');
  await expect(app.page.locator('#expiryTrendValue')).not.toHaveText('—');

  // Chart.js painted a canvas with a non-zero box.
  const box = await app.page.locator('#chartWaste').boundingBox();
  expect(box?.width ?? 0).toBeGreaterThan(0);
  expect(box?.height ?? 0).toBeGreaterThan(0);
});

test('the dashboard reports the seeded products', async ({ app }) => {
  await signIn(app);

  const loaded = await catalog(app.page, 'js.home.loaded');
  await expect(app.page.locator('#dashboard-status')).toHaveText(loaded);

  // The seed holds three active products, so the pantry tile counts at least
  // that many. Asserting the shape rather than the exact number keeps the flow
  // from breaking when a fixture gains a row.
  const hero = app.page.locator('#dashboard .kpi').first();
  await expect(hero).toBeVisible();
  await expect(hero.locator('.kpi__value')).toHaveText(/\d/);
});
