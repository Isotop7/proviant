// The mobile navigation opens the drawer and navigates.
//
// .bottom-nav is display:none from 1024 px up, so the drawer toggle cannot be
// clicked on a desktop viewport — hence the phone-sized viewport here.
//
// The drawer link goes to /web/mealplan rather than /web/recipes: both live
// behind the same "more" sheet, and the recipes page renders recipe cards from
// the recipe provider. The meal plan grid is server-rendered, and its recipe
// fetch is stubbed in the fixture, so the flow stays off the network.

import { expect, signIn, test } from '../fixtures.mjs';

test.use({ viewport: { width: 390, height: 844 } });

test('the more sheet opens and its link navigates', async ({ app }) => {
  await signIn(app);

  const drawer = app.page.locator('#mobileNavOffcanvas');
  await expect(drawer).toBeHidden();

  // The toggle carries no id and no aria-expanded, so neither can be asserted —
  // aria-controls is the stable handle.
  await app.page.click('.bottom-nav button[aria-controls="mobileNavOffcanvas"]');

  await expect(drawer).toBeVisible();
  // Recipes, meal plan and waste analytics.
  await expect(drawer.locator('a.mobile-nav-link')).toHaveCount(3);

  await drawer.locator('a.mobile-nav-link[href="/web/mealplan"]').click();

  // A full server-rendered navigation, not a client-side route change.
  await app.page.waitForURL('**/web/mealplan');
  await expect(app.page.locator('#mealPlanGrid')).toBeVisible();
});

test('the bottom bar reaches the products list', async ({ app }) => {
  await signIn(app);

  await app.page.click('.bottom-nav a[href="/web/products"]');
  await app.page.waitForURL('**/web/products');
  await expect(app.page.locator('#productRows .list-row').first()).toBeVisible();
});
