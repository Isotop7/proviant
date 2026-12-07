// Password recovery.
//
// Both states this spec covers are driven by the browser: the forgot-password
// confirmation and the reset-password redirect live in a success branch no
// server-side test can reach. A dead selector there used to leave the send
// button disabled forever and the reset page without a way back to sign-in.
//
// The forgot-password request is answered generically whether or not the
// address exists, and the harness switches notifications off, so no mail is
// sent and no flow has to read one. The reset flow needs a token, which is why
// the seed carries a pending reset for the seeded user.

import { catalog, E2E_RESET_TOKEN, expect, test } from '../fixtures.mjs';

// Satisfies the policy the harness pins: twelve characters, an uppercase
// letter and a digit.
const NEW_PASSWORD = 'E2e-Reset-Pass1!';

// resetRedirectDelayMs in src/assets/js/resetPassword.js has to stay below this,
// or the redirect assertion waits for a navigation that is not due yet.
const REDIRECT_TIMEOUT_MS = 15_000;

test('requesting a reset link replaces the form with the confirmation', async ({ app }) => {
  await app.go('/web/forgot-password');

  await app.page.fill('#forgot-email', 'e2e@proviant.test');
  await app.page.click('#btn-forgot-submit');

  await expect(app.page.locator('#forgot-confirmation')).toBeVisible();
  await expect(app.page.locator('#forgot-password-form')).toBeHidden();
  await expect(app.page.locator('#forgot-heading-title')).toHaveText(
    await catalog(app.page, 'js.auth.checkYourEmail'),
  );
  await expect(app.page.locator('#forgot-confirmation-message')).toHaveText(
    await catalog(app.page, 'js.auth.resetLinkSentFallback'),
  );
});

test('an empty address is refused and the form stays', async ({ app }) => {
  await app.go('/web/forgot-password');

  await app.page.click('#btn-forgot-submit');

  await expect(app.page.locator('#forgot-email-error')).toBeVisible();
  await expect(app.page.locator('#forgot-email-error-text')).toHaveText(
    await catalog(app.page, 'js.auth.enterEmail'),
  );
  await expect(app.page.locator('#forgot-password-form')).toBeVisible();
  await expect(app.page.locator('#forgot-confirmation')).toBeHidden();
});

test('resetting the password confirms and returns to the sign-in page', async ({ app }) => {
  await app.go(`/web/reset-password?token=${E2E_RESET_TOKEN}`);

  await app.page.fill('#reset-password', NEW_PASSWORD);
  await app.page.fill('#reset-password-confirm', NEW_PASSWORD);
  await app.page.click('#btn-reset-submit');

  await expect(app.page.locator('#reset-confirmation')).toBeVisible();
  await expect(app.page.locator('#reset-password-form')).toBeHidden();
  await expect(app.page.locator('#reset-heading-title')).toHaveText(
    await catalog(app.page, 'js.auth.passwordResetTitle'),
  );
  await expect(app.page.locator('#reset-confirmation-message')).toHaveText(
    await catalog(app.page, 'js.auth.passwordResetSuccess'),
  );

  await app.page.waitForURL(/\/web\/auth$/, { timeout: REDIRECT_TIMEOUT_MS });
  await expect(app.page.locator('#authForm')).toBeVisible();
});

test('an unknown token is refused and the form stays usable', async ({ app }) => {
  await app.go('/web/reset-password?token=not-a-real-token');

  await app.page.fill('#reset-password', NEW_PASSWORD);
  await app.page.fill('#reset-password-confirm', NEW_PASSWORD);
  await app.page.click('#btn-reset-submit');

  await expect(app.page.locator('#reset-password-error')).toBeVisible();
  await expect(app.page.locator('#reset-password-error-text')).toHaveText(
    await catalog(app.page, 'js.auth.passwordResetTokenInvalid'),
  );
  await expect(app.page.locator('#btn-reset-submit')).toBeEnabled();
  await expect(app.page.locator('#reset-password-form')).toBeVisible();
  await expect(app.page.locator('#reset-confirmation')).toBeHidden();
  await expect(app.page).toHaveURL(/\/web\/reset-password\?token=not-a-real-token$/);
});

// Both endpoints answer a success with a hard-coded English constant. In
// English that constant is byte-identical to the catalog entry, so only a
// non-English page can tell a localized confirmation from a server message
// leaking through.
test.describe('in German', () => {
  test.use({ locale: 'de-DE' });

  test('the reset-link confirmation follows the page language', async ({ app }) => {
    await app.go('/web/forgot-password');
    await expect(app.page.locator('html')).toHaveAttribute('lang', 'de');

    await app.page.fill('#forgot-email', 'e2e@proviant.test');
    await app.page.click('#btn-forgot-submit');

    await expect(app.page.locator('#forgot-confirmation-message')).toHaveText(
      await catalog(app.page, 'js.auth.resetLinkSentFallback'),
    );
  });

  test('the reset confirmation follows the page language', async ({ app }) => {
    await app.go(`/web/reset-password?token=${E2E_RESET_TOKEN}`);
    await expect(app.page.locator('html')).toHaveAttribute('lang', 'de');

    await app.page.fill('#reset-password', NEW_PASSWORD);
    await app.page.fill('#reset-password-confirm', NEW_PASSWORD);
    await app.page.click('#btn-reset-submit');

    await expect(app.page.locator('#reset-confirmation-message')).toHaveText(
      await catalog(app.page, 'js.auth.passwordResetSuccess'),
    );
  });

  test('a refused token is explained in the page language', async ({ app }) => {
    await app.go('/web/reset-password?token=not-a-real-token');
    await expect(app.page.locator('html')).toHaveAttribute('lang', 'de');

    await app.page.fill('#reset-password', NEW_PASSWORD);
    await app.page.fill('#reset-password-confirm', NEW_PASSWORD);
    await app.page.click('#btn-reset-submit');

    await expect(app.page.locator('#reset-password-error-text')).toHaveText(
      await catalog(app.page, 'js.auth.passwordResetTokenInvalid'),
    );
  });
});
