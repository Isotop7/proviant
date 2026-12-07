import { describe, expect, it, vi } from "vitest";
import { loadClassicScript } from "./helpers/loadScript.js";

/**
 * The recurrence of an item is reached through the item of its current cycle:
 * every gesture PATCHes that item. The add form carries the interval of a new
 * item, the badge opens the dialog, the section pauses and stops, and the
 * delete of a recurring row offers the item alone or the recurrence with it.
 *
 * One load only: every load adds another click listener to the shared
 * document, so a second load would fire the handler twice per click. The whole
 * flow therefore runs against one page, and the timers are stubbed away because
 * every success ends in a reload. The rows are deleted last, because a delete
 * takes its row out of the DOM.
 */
const ITEMS = [
  {
    ID: 7,
    name: "Milk",
    category: "dairy products",
    quantity: 2,
    checked: false,
    RecurringItemID: 3,
    recurrenceInterval: "weekly",
    recurrenceNextDueAt: "2030-01-02T00:00:00Z",
  },
  { ID: 8, name: "Bread", category: "bakery", quantity: 1, checked: false },
  {
    ID: 9,
    name: "Oat milk",
    category: "dairy products",
    quantity: 1,
    checked: false,
    RecurringItemID: 4,
    recurrenceInterval: "monthly",
    recurrenceNextDueAt: "2030-02-02T00:00:00Z",
  },
];

function row(item) {
  const recurrenceButton = item.RecurringItemID
    ? `<button type="button" class="btn-icon" data-recurrence-toggle="${item.ID}"><i class="bi bi-arrow-repeat"></i></button>`
    : "";
  return `
    <div class="list-group-item shopping-list__item" data-id="${item.ID}" id="item-${item.ID}">
      <input type="checkbox" class="item-checkbox list-checkbox" data-item-id="${item.ID}">
      <div class="shopping-list__actions">
        ${recurrenceButton}
        <button type="button" class="btn-icon" data-delete-item="${item.ID}"><i class="bi bi-trash3"></i></button>
      </div>
    </div>`;
}

const PAGE_MARKUP = `
<div class="shopping-list-add-form" id="addItemForm">
  <input type="text" id="inputItemName">
  <input type="number" id="inputItemQuantity" value="1">
  <select id="inputItemRecurrence">
    <option value="">Never</option>
    <option value="weekly">Weekly</option>
    <option value="fortnightly">Every two weeks</option>
    <option value="monthly">Monthly</option>
  </select>
  <button type="button" id="btnAddItem">Add</button>
</div>
<section id="shoppingListRecurrences">
  <li class="list-group-item shopping-list-recurrences__item" data-recurrence-id="3">
    <button type="button" class="btn-icon fg-secondary" data-recurrence-action="pause" data-recurrence-item="7" title="Pause" aria-label="Pause the repetition of Milk">
      <i class="bi bi-pause-circle" aria-hidden="true"></i>
    </button>
    <button type="button" class="btn-icon fg-danger" data-recurrence-action="stop" data-recurrence-item="7" title="Stop repeating" aria-label="Stop repeating Milk">
      <i class="bi bi-x-circle" aria-hidden="true"></i>
    </button>
  </li>
  <li class="list-group-item shopping-list-recurrences__item" data-recurrence-id="4">
    <button type="button" class="btn-icon fg-secondary" data-recurrence-action="resume" data-recurrence-item="9" title="Resume" aria-label="Resume the repetition of Oat milk">
      <i class="bi bi-play-circle" aria-hidden="true"></i>
    </button>
  </li>
</section>
<div id="shoppingListContainer" class="card shopping-list">
  <div class="list-group list-group-flush">
    ${ITEMS.map(row).join("")}
  </div>
</div>
<dialog class="dialog" id="recurrenceDialog">
  <div class="dialog-header"><div class="dialog-subtitle" id="recurrenceItemName"></div></div>
  <form id="recurrenceForm">
    <div class="dialog-body">
      <select id="recurrenceInterval">
        <option value="">Never</option>
        <option value="weekly">Weekly</option>
        <option value="fortnightly">Every two weeks</option>
        <option value="monthly">Monthly</option>
      </select>
      <p id="recurrenceHint" class="d-none"></p>
    </div>
    <div class="dialog-footer"><button type="submit" id="btnRecurrenceSave">Save</button></div>
  </form>
</dialog>
<dialog class="dialog" id="recurringDeleteDialog">
  <div class="dialog-header"><div class="dialog-subtitle" id="recurringDeleteItemName"></div></div>
  <div class="dialog-body"><p id="recurringDeleteBody"></p></div>
  <div class="dialog-footer">
    <button type="button" id="btnDeleteItemOnly">Delete item</button>
    <button type="button" id="btnDeleteAndStop">Delete and stop repeating</button>
  </div>
</dialog>
<script type="application/json" id="shoppingListData">${JSON.stringify(ITEMS)}</script>
`;

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

class Dialog {
  constructor(element) {
    this.element = element;
  }
  show() {
    this.element.setAttribute("open", "");
  }
  hide() {
    this.element.removeAttribute("open");
  }
  static getOrCreateInstance(element) {
    return new Dialog(element);
  }
  static getInstance(element) {
    return new Dialog(element);
  }
}

function loadPage(fetchStub, timers) {
  const { exports: proviantExports } = loadClassicScript("proviant.js", ["proviant"], {
    prelude: "localStorage.clear(); document.body.innerHTML = '';",
    globals: { fetch: fetchStub },
  });

  const { realm } = loadClassicScript("shoppingList.js", [], {
    prelude: `localStorage.clear(); document.body.innerHTML = ${JSON.stringify(PAGE_MARKUP)};`,
    globals: { fetch: fetchStub, bootstrap: { Dialog }, setTimeout: timers },
  });

  realm.document.dispatchEvent(new realm.Event("DOMContentLoaded"));
  return { realm, proviant: proviantExports.proviant };
}

describe("shoppingList.js recurrence", () => {
  it("marks, edits, pauses, stops and deletes a recurring item through the item of its cycle", async () => {
    const calls = [];
    const fetchStub = vi.fn((url, options) => {
      calls.push({ url: String(url), options });
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({}) });
    });
    // Every success ends in a reload; the callbacks are collected instead of
    // being run, so the page stays as it is and the reload can be asserted.
    const scheduled = [];
    const timers = (callback) => {
      scheduled.push(callback);
      return 0;
    };

    const { realm, proviant } = loadPage(fetchStub, timers);
    const doc = realm.document;

    // The confirmation is recorded instead of shown: the fixture carries no
    // confirm modal, and a destructive action must ask before it writes.
    const confirms = [];
    proviant.showConfirm = (title, message, onConfirm, label, type) => {
      confirms.push({ title, message, label, type, onConfirm });
    };

    const click = (selector) => {
      doc.querySelector(selector).dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    };
    const methodsSince = (from) => calls.slice(from).map((call) => call.options.method);

    // The add form carries the interval of a new item.
    doc.getElementById("inputItemName").value = "Yoghurt";
    doc.getElementById("inputItemRecurrence").value = "monthly";
    click("#btnAddItem");
    await flush();

    expect(calls[0].url).toBe("/api/v1/shopping-list");
    expect(JSON.parse(calls[0].options.body)).toEqual({
      name: "Yoghurt",
      quantity: 1,
      recurrenceInterval: "monthly",
    });
    let mark = calls.length;

    // The badge opens the dialog filled from the item, and saving PATCHes it.
    click('[data-recurrence-toggle="7"]');
    await flush();

    expect(doc.getElementById("recurrenceDialog").hasAttribute("open")).toBe(true);
    expect(doc.getElementById("recurrenceItemName").textContent).toBe("Milk");
    expect(doc.getElementById("recurrenceInterval").value).toBe("weekly");
    expect(doc.getElementById("recurrenceHint").classList.contains("d-none")).toBe(false);

    doc.getElementById("recurrenceInterval").value = "fortnightly";
    doc.getElementById("recurrenceForm").dispatchEvent(new realm.Event("submit", { bubbles: true, cancelable: true }));
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH"]);
    expect(calls[mark].url).toBe("/api/v1/shopping-list/7");
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrenceInterval: "fortnightly" });
    mark = calls.length;

    // The section pauses and stops through the same item. Stopping deletes the
    // recurrence, so it asks first.
    click('[data-recurrence-action="pause"]');
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH"]);
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrencePaused: true });
    mark = calls.length;

    click('[data-recurrence-action="stop"]');
    await flush();

    expect(methodsSince(mark)).toEqual([]);
    expect(confirms).toHaveLength(1);
    expect(confirms[0].type).toBe("danger");
    confirms[0].onConfirm();
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH"]);
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrenceInterval: "" });
    mark = calls.length;

    // A paused recurrence is resumed through the same item.
    click('[data-recurrence-action="resume"]');
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH"]);
    expect(calls[mark].url).toBe("/api/v1/shopping-list/9");
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrencePaused: false });
    mark = calls.length;

    // Choosing "never" in the dialog stops the recurrence, and asks as well.
    click('[data-recurrence-toggle="7"]');
    await flush();
    doc.getElementById("recurrenceInterval").value = "";
    doc.getElementById("recurrenceForm").dispatchEvent(new realm.Event("submit", { bubbles: true, cancelable: true }));
    await flush();

    expect(methodsSince(mark)).toEqual([]);
    expect(confirms).toHaveLength(2);
    confirms[1].onConfirm();
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH"]);
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrenceInterval: "" });
    mark = calls.length;

    // A row that does not recur keeps the ordinary confirmation, and writes
    // nothing until it is confirmed.
    click('[data-delete-item="8"]');
    await flush();

    expect(doc.getElementById("recurringDeleteDialog").hasAttribute("open")).toBe(false);
    expect(methodsSince(mark)).toEqual([]);
    expect(confirms).toHaveLength(3);
    mark = calls.length;

    // A recurring row offers both, and stopping the recurrence comes first: the
    // other order would leave a recurrence that writes the item again.
    click('[data-delete-item="7"]');
    await flush();

    expect(doc.getElementById("recurringDeleteDialog").hasAttribute("open")).toBe(true);
    expect(doc.getElementById("recurringDeleteItemName").textContent).toBe("Milk");
    expect(doc.getElementById("recurringDeleteBody").textContent).toContain("2030");

    click("#btnDeleteAndStop");
    await flush();
    await flush();

    expect(methodsSince(mark)).toEqual(["PATCH", "DELETE"]);
    expect(JSON.parse(calls[mark].options.body)).toEqual({ recurrenceInterval: "" });
    expect(calls[mark + 1].url).toBe("/api/v1/shopping-list/7");
    mark = calls.length;

    // Deleting the item alone leaves the recurrence untouched, and the page
    // reloads so the section drops the actions of an item that is gone.
    click('[data-delete-item="9"]');
    await flush();

    expect(doc.getElementById("recurringDeleteDialog").hasAttribute("open")).toBe(true);
    expect(doc.getElementById("recurringDeleteItemName").textContent).toBe("Oat milk");

    const reloadsBefore = scheduled.length;
    click("#btnDeleteItemOnly");
    await flush();
    await flush();

    expect(methodsSince(mark)).toEqual(["DELETE"]);
    expect(calls[mark].url).toBe("/api/v1/shopping-list/9");
    expect(doc.getElementById("recurringDeleteDialog").hasAttribute("open")).toBe(false);
    // The row fades out on one timer and the page reloads on another; without
    // the reload the section would keep actions for an item that is gone.
    expect(scheduled.length).toBeGreaterThan(reloadsBefore);
  });
});
