/* Household category management: the display name, the order, the visibility
   and the shelf-life defaults of the household's categories. Every write goes
   to the API — the list on the page is the household's, not the browser's. */
(function () {
  'use strict';

  function categoryRows() {
    return Array.from(document.querySelectorAll('#householdCategoryList li[data-category-key]'));
  }

  function rowValues(row) {
    const nameInput = row.querySelector('.cat-name');
    const shelfLifeInput = row.querySelector('.cat-shelf-life');
    const daysAfterOpeningInput = row.querySelector('.cat-days-after-opening');
    const visibleInput = row.querySelector('.cat-visible');
    return {
      displayName: nameInput ? nameInput.value.trim() : '',
      defaultShelfLifeDays: shelfLifeInput && shelfLifeInput.value !== ''
        ? Number.parseInt(shelfLifeInput.value, 10)
        : 0,
      defaultDaysAfterOpening: daysAfterOpeningInput && daysAfterOpeningInput.value !== ''
        ? Number.parseInt(daysAfterOpeningInput.value, 10)
        : 0,
      hidden: visibleInput ? !visibleInput.checked : false,
    };
  }

  function feedback(type, title, message) {
    if (typeof proviant.showFeedback !== 'function') return;
    proviant.showFeedback(type, title, message);
  }

  function summaryChip(chipClass, text) {
    const chip = document.createElement('span');
    chip.className = chipClass;
    chip.textContent = text;
    return chip;
  }

  // The keys are literal double-quoted calls on purpose: the catalog reference
  // check scans for a quoted key after the translator.
  function summaryChips(chipClass, category) {
    const chips = [];
    if (category.defaultShelfLifeDays > 0) {
      chips.push(summaryChip(chipClass, proviant.tn("household.categoryShelfLifeChip", category.defaultShelfLifeDays)));
    }
    if (category.defaultDaysAfterOpening > 0) {
      chips.push(summaryChip(chipClass, proviant.tn("household.categoryDaysAfterOpeningChip", category.defaultDaysAfterOpening)));
    }
    if (category.hidden) {
      chips.push(summaryChip(chipClass, proviant.t("household.categoryHiddenChip")));
    }
    return chips;
  }

  // The row shows what the server stored, not what was typed.
  function renderRow(row, category) {
    const label = category.displayName || row.dataset.categoryKey;
    const name = row.querySelector('.cat-summary-name');
    if (name) name.textContent = label;
    const chips = row.querySelector('.cat-summary-chips');
    if (chips) chips.replaceChildren(...summaryChips(chips.dataset.chipClass, category));
    row.classList.toggle('cat-row--hidden', Boolean(category.hidden));

    const nameInput = row.querySelector('.cat-name');
    if (nameInput) nameInput.value = label;
    const shelfLifeInput = row.querySelector('.cat-shelf-life');
    if (shelfLifeInput) shelfLifeInput.value = category.defaultShelfLifeDays > 0 ? String(category.defaultShelfLifeDays) : '';
    const daysAfterOpeningInput = row.querySelector('.cat-days-after-opening');
    if (daysAfterOpeningInput) daysAfterOpeningInput.value = category.defaultDaysAfterOpening > 0 ? String(category.defaultDaysAfterOpening) : '';

    const moveUp = row.querySelector('.btn-cat-up');
    if (moveUp) moveUp.setAttribute('aria-label', proviant.t("household.categoryMoveUpAria", label));
    const moveDown = row.querySelector('.btn-cat-down');
    if (moveDown) moveDown.setAttribute('aria-label', proviant.t("household.categoryMoveDownAria", label));
  }

  async function saveCategory(row) {
    const categoryKey = row.dataset.categoryKey;
    if (!categoryKey) return;
    const controls = Array.from(row.querySelectorAll('.cat-name, .cat-shelf-life, .cat-days-after-opening, .cat-visible, .btn-cat-save'));
    const values = rowValues(row);
    controls.forEach(function (control) { control.disabled = true; });
    try {
      const response = await fetch(`/api/v1/household/categories/${encodeURIComponent(categoryKey)}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          displayName: values.displayName,
          hidden: values.hidden,
          defaultShelfLifeDays: values.defaultShelfLifeDays,
          defaultDaysAfterOpening: values.defaultDaysAfterOpening,
        }),
      });
      const body = await response.json().catch(function () { return {}; });
      if (!response.ok) {
        feedback('error', proviant.t('common.error'), body.message || proviant.t('js.settings.unknownError'));
        return;
      }
      if (body.categoryKey) renderRow(row, body);
      feedback('success', proviant.t('js.settings.categorySaved'), proviant.t('js.settings.categorySavedMessage', body.displayName || values.displayName));
    } catch (error) {
      feedback('error', proviant.t('common.error'), error && error.message ? error.message : String(error));
    } finally {
      controls.forEach(function (control) { control.disabled = false; });
    }
  }

  // Moves a category one place up or down and writes the whole order, so the
  // list on the page and the order in the database stay the same. A write that
  // fails puts the row back where it was: the list on the page has to show the
  // order the database holds.
  async function moveCategory(row, offset) {
    const list = document.getElementById('householdCategoryList');
    if (!list || !row) return;
    const rows = categoryRows();
    const index = rows.indexOf(row);
    const target = index + offset;
    if (index < 0 || target < 0 || target >= rows.length) return;

    const neighbour = rows[target];
    if (offset < 0) list.insertBefore(row, neighbour);
    else list.insertBefore(neighbour, row);

    const keys = categoryRows().map(function (entry) {
      return entry.dataset.categoryKey;
    });
    try {
      const response = await fetch('/api/v1/household/categories/order', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ keys: keys }),
      });
      const body = await response.json().catch(function () { return {}; });
      if (!response.ok) {
        feedback('error', proviant.t('common.error'), body.message || proviant.t('js.settings.unknownError'));
        restoreOrder(list, row, neighbour, offset);
        return;
      }
    } catch (error) {
      feedback('error', proviant.t('common.error'), error && error.message ? error.message : String(error));
      restoreOrder(list, row, neighbour, offset);
    }
  }

  // Puts a moved row back in the place it came from.
  function restoreOrder(list, row, neighbour, offset) {
    if (offset < 0) list.insertBefore(neighbour, row);
    else list.insertBefore(row, neighbour);
  }

  document.addEventListener('click', function (event) {
    const saveButton = event.target.closest('.btn-cat-save');
    if (saveButton) {
      event.preventDefault();
      const row = saveButton.closest('li[data-category-key]');
      void saveCategory(row);
      return;
    }

    const upButton = event.target.closest('.btn-cat-up');
    if (upButton) {
      event.preventDefault();
      void moveCategory(upButton.closest('li[data-category-key]'), -1);
      return;
    }

    const downButton = event.target.closest('.btn-cat-down');
    if (downButton) {
      event.preventDefault();
      void moveCategory(downButton.closest('li[data-category-key]'), 1);
    }
  });
})();
