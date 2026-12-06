// Sign in.
//
// The database behind this server was seeded for this test alone — the `app`
// fixture boots one server per test — so no other flow has touched it.

import { catalog, DASHBOARD_URL, E2E_PASSWORD, E2E_USERNAME, expect, test } from '../fixtures.mjs';

test('signing in lands on the dashboard', async ({ app }) => {
  await app.go('/web/auth');

  await app.page.fill('#auth-username', E2E_USERNAME);
  await app.page.fill('#auth-password', E2E_PASSWORD);
  await app.page.click('#btn-auth-submit');

  // The login handler navigates to /web for a user whose onboarding is
  // complete, and to /web/onboarding for one whose is not. The seed marks the
  // user as onboarded, so reaching the dashboard is the assertion.
  await app.page.waitForURL(DASHBOARD_URL);
  await expect(app.page).toHaveURL(DASHBOARD_URL);

  // The dashboard announces itself in an aria-live region once its tiles are
  // built. Reading the expected text out of the page's own catalog keeps the
  // assertion independent of the active language.
  const loaded = await catalog(app.page, 'js.home.loaded');
  await expect(app.page.locator('#dashboard-status')).toHaveText(loaded);
});

test('a wrong password is refused and stays on the form', async ({ app }) => {
  await app.go('/web/auth');

  await app.page.fill('#auth-username', E2E_USERNAME);
  await app.page.fill('#auth-password', 'Wrong-Password-1!');
  await app.page.click('#btn-auth-submit');

  const rejected = await catalog(app.page, 'js.auth.loginFailed');
  await expect(app.page.locator('#authForm')).toBeVisible();
  await expect(app.page).toHaveURL(/\/web\/auth$/);
  await expect(app.page.locator('body')).toContainText(rejected);
});
