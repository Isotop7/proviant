// Add a shopping-list item and check it off.

import { expect, signIn, test } from '../fixtures.mjs';

const NEW_ITEM = 'E2E Shopping Item';

test('an added item appears and can be checked off', async ({ app }) => {
  await signIn(app);
  await app.go('/web/shopping-list');

  // The container only renders when the household has items; the seed provides
  // two, so the page is not in its empty state.
  await expect(app.page.locator('#shoppingListContainer')).toBeVisible();

  await app.page.fill('#inputItemName', NEW_ITEM);
  await app.page.click('#btnAddItem');

  // The handler reloads the page 300 ms after the POST, which destroys the
  // success toast — the reloaded row is the signal, not a toast.
  const row = app.page.locator('.shopping-list__item', { hasText: NEW_ITEM });
  await expect(row).toBeVisible();

  // The row carries id="item-<ID>"; the checkbox carries the same id in
  // data-item-id.
  const itemID = await row.getAttribute('data-id');
  expect(itemID).toBeTruthy();

  await app.page.click(`.item-checkbox[data-item-id="${itemID}"]`);

  // toggleItem adds the class to #item-<ID>. The strikethrough on the title is
  // not asserted: that class is only in the server-rendered markup, and after
  // the click the strikethrough comes from CSS.
  await expect(app.page.locator(`#item-${itemID}`)).toHaveClass(/\bchecked\b/);
  await expect(app.page.locator(`.item-checkbox[data-item-id="${itemID}"]`)).toBeChecked();
});

test('the seeded items are listed unchecked', async ({ app }) => {
  await signIn(app);
  await app.go('/web/shopping-list');

  await expect(app.page.locator('.shopping-list__item')).toHaveCount(2);
  await expect(app.page.locator('.shopping-list__item.checked')).toHaveCount(0);
  await expect(app.page.locator('.shopping-list__item', { hasText: 'E2E Bread' })).toBeVisible();
});
