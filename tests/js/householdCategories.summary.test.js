import { describe, expect, it } from "vitest";
import { loadClassicScript } from "./helpers/loadScript.js";

/**
 * A category row shows what the household has, not what was typed: a save
 * brings the summary, the inputs and the move labels up to date with the answer
 * of the server, and a refused save leaves the row alone.
 *
 * One load per file: every load adds another click listener to the shared
 * document, so the cases swap the fetch stub on the realm instead of loading
 * the script again.
 */
const PAGE_MARKUP = `
  <ul id="householdCategoryList">
    <li class="list-group-item" data-category-key="dairy products">
      <details class="accordion-item">
        <summary class="accordion-header">
          <span class="cat-summary-name">Dairy Products</span>
          <span class="cat-summary-chips" data-chip-class="badge badge--neutral"></span>
          <svg class="accordion-icon"></svg>
        </summary>
        <div class="accordion-body">
          <input class="cat-name" value="Milk">
          <input class="cat-shelf-life" value="14">
          <input class="cat-days-after-opening" value="3">
          <input type="checkbox" class="cat-visible">
          <button type="button" class="btn-cat-save" data-category-key="dairy products">Save</button>
        </div>
      </details>
      <div class="cat-row-actions">
        <button type="button" class="btn-cat-up" aria-label="Move Dairy Products up">Up</button>
        <button type="button" class="btn-cat-down" aria-label="Move Dairy Products down">Down</button>
      </div>
    </li>
  </ul>
`;

const { exports: proviant } = loadClassicScript("proviant.js", ["proviant"], {
  globals: { fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }) },
});
proviant.showFeedback = () => {};

const { realm } = loadClassicScript("householdCategories.js", [], {
  prelude: `localStorage.clear(); document.body.innerHTML = \`${PAGE_MARKUP}\`;`,
  globals: { proviant },
});

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

function resetRow(hidden) {
  realm.document.body.innerHTML = PAGE_MARKUP;
  const row = realm.document.querySelector("#householdCategoryList li[data-category-key]");
  if (hidden) row.classList.add("cat-row--hidden");
}

function row() {
  return realm.document.querySelector("#householdCategoryList li[data-category-key]");
}

function summary() {
  return {
    name: row().querySelector(".cat-summary-name").textContent,
    chips: Array.from(row().querySelectorAll(".cat-summary-chips .badge")).map((chip) => chip.textContent),
    hidden: row().classList.contains("cat-row--hidden"),
    input: row().querySelector(".cat-name").value,
    shelfLife: row().querySelector(".cat-shelf-life").value,
    moveUp: row().querySelector(".btn-cat-up").getAttribute("aria-label"),
  };
}

async function save(response) {
  realm.fetch = async () => response;
  row()
    .querySelector(".btn-cat-save")
    .dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
  await flush();
  await flush();
}

describe("householdCategories.js summary", () => {
  it("shows what the server stored", async () => {
    resetRow(false);

    await save({
      ok: true,
      status: 200,
      json: async () => ({
        categoryKey: "dairy products",
        displayName: "Milk & Honey",
        hidden: true,
        defaultShelfLifeDays: 14,
        defaultDaysAfterOpening: 3,
      }),
    });

    expect(summary()).toEqual({
      name: "Milk & Honey",
      chips: ["14 days", "3 days after opening", "Hidden"],
      hidden: true,
      input: "Milk & Honey",
      shelfLife: "14",
      moveUp: "Move Milk & Honey up",
    });
  });

  it("clears what the server cleared", async () => {
    resetRow(true);

    await save({
      ok: true,
      status: 200,
      json: async () => ({ categoryKey: "dairy products", displayName: "Milk", hidden: false }),
    });

    expect(summary()).toEqual({
      name: "Milk",
      chips: [],
      hidden: false,
      input: "Milk",
      shelfLife: "",
      moveUp: "Move Milk up",
    });
  });

  it("keeps the row the server refused", async () => {
    resetRow(false);

    await save({ ok: false, status: 500, json: async () => ({ message: "nope" }) });

    expect(summary()).toEqual({
      name: "Dairy Products",
      chips: [],
      hidden: false,
      input: "Milk",
      shelfLife: "14",
      moveUp: "Move Dairy Products up",
    });
  });

  it("disables the row while the write is in flight", async () => {
    resetRow(false);
    let release;
    realm.fetch = async () => {
      await new Promise((resolve) => {
        release = resolve;
      });
      return {
        ok: true,
        status: 200,
        json: async () => ({ categoryKey: "dairy products", displayName: "Milk", hidden: false }),
      };
    };

    row()
      .querySelector(".btn-cat-save")
      .dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(row().querySelector(".cat-name").disabled).toBe(true);
    expect(row().querySelector(".cat-shelf-life").disabled).toBe(true);
    expect(row().querySelector(".cat-visible").disabled).toBe(true);
    expect(row().querySelector(".btn-cat-save").disabled).toBe(true);

    release();
    await flush();
    await flush();

    expect(row().querySelector(".cat-name").disabled).toBe(false);
    expect(row().querySelector(".cat-visible").disabled).toBe(false);
    expect(row().querySelector(".btn-cat-save").disabled).toBe(false);
  });
});
