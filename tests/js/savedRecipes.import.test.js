import { beforeEach, describe, expect, it, vi } from "vitest";
import { loadClassicScript } from "./helpers/loadScript.js";

/**
 * Every load of savedRecipes.js registers another document-level click
 * listener, so a second load in the same realm would fire every handler twice
 * per click. The file therefore loads the script once and resets the page
 * between the tests.
 */
const PAGE_MARKUP = `
<div id="recipeEditor" class="d-none">
  <span id="recipeEditorTitle"></span>
  <input id="recipeName">
  <input id="recipeServings">
  <input id="recipeSourceUrl">
  <textarea id="recipeDescription"></textarea>
  <textarea id="recipeInstructions"></textarea>
  <div id="ingredientRows"></div>
  <button id="btnAddIngredient"></button>
  <button id="btnSaveRecipe"></button>
  <button id="btnCancelRecipe"></button>
  <button id="btnImportRecipe"></button>
</div>
<div id="savedRecipesContainer"></div>
`;

const IMPORTED_RECIPE = {
  code: 200,
  recipe: {
    name: "Pancakes",
    description: "Fluffy pancakes",
    instructions: "Mix.\nFry.",
    servings: 4,
    sourceUrl: "https://recipes.test/pancakes",
    imageUrl: "https://img.test/pancakes.jpg",
    ingredients: [
      { name: "flour", portion: "200 g" },
      { name: "eggs", portion: "2" },
    ],
  },
  message: "",
};

// The busy state helper is part of proviant, not of savedRecipes.js: the stub
// runs the work and hands a failure to the error handler, exactly as the
// shipped helper does.
const proviant = {
  getProducts: vi.fn(),
  getRecipes: vi.fn(),
  importRecipe: vi.fn(),
  createRecipe: vi.fn(),
  updateRecipe: vi.fn(),
  showFeedback: vi.fn(),
  showConfirm: vi.fn(),
  // The refusal message is a proviant helper; the stub keeps the prose of the
  // answer so the test can name it.
  recipeImportRefusalMessage: vi.fn((data) => (data && data.message) || "Import failed"),
  runWithButtonBusyState: vi.fn(async function (button, work, successMessage, onError) {
    try {
      await work();
    } catch (error) {
      if (onError) onError(error);
    }
  }),
};

const { realm } = loadClassicScript("savedRecipes.js", ["renderSavedRecipes"], {
  prelude: `document.body.innerHTML = ${JSON.stringify(PAGE_MARKUP)};`,
  globals: { proviant },
});
const doc = realm.document;

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

beforeEach(() => {
  doc.body.innerHTML = PAGE_MARKUP;
  vi.clearAllMocks();
  proviant.getProducts.mockResolvedValue({ code: 200, products: [] });
  proviant.getRecipes.mockResolvedValue({ code: 200, recipes: [] });
  proviant.importRecipe.mockResolvedValue(IMPORTED_RECIPE);
});

describe("savedRecipes.js recipe import", () => {
  it("loads the imported recipe into the editor and saves nothing", async () => {
    doc.dispatchEvent(new realm.Event("DOMContentLoaded"));
    await flush();

    doc.getElementById("recipeSourceUrl").value = "https://recipes.test/pancakes";
    doc.getElementById("btnImportRecipe").dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(proviant.importRecipe).toHaveBeenCalledTimes(1);
    expect(proviant.importRecipe).toHaveBeenCalledWith("https://recipes.test/pancakes");
    expect(proviant.createRecipe).not.toHaveBeenCalled();
    expect(proviant.updateRecipe).not.toHaveBeenCalled();

    expect(doc.getElementById("recipeName").value).toBe("Pancakes");
    expect(doc.getElementById("recipeInstructions").value).toBe("Mix.\nFry.");
    expect(doc.getElementById("recipeServings").value).toBe("4");
    // The URL the member pasted stays in the field: it is what the next
    // import fetches.
    expect(doc.getElementById("recipeSourceUrl").value).toBe("https://recipes.test/pancakes");
    expect(doc.getElementById("recipeEditor").classList.contains("d-none")).toBe(false);

    const rows = doc.querySelectorAll("[data-ingredient-row]");
    expect(rows.length).toBe(2);
    expect(rows[0].querySelector("[data-ingredient-name]").value).toBe("flour");
    expect(rows[0].querySelector("[data-ingredient-portion]").value).toBe("200 g");
    expect(rows[1].querySelector("[data-ingredient-name]").value).toBe("eggs");
    expect(rows[1].querySelector("[data-ingredient-portion]").value).toBe("2");

    expect(proviant.showFeedback.mock.calls[0][0]).toBe("success");
  });

  it("reports a failed import and leaves the form alone", async () => {
    proviant.importRecipe.mockResolvedValue({
      code: 502,
      recipe: { message: "the recipe page could not be fetched" },
      message: "the recipe page could not be fetched",
    });

    doc.dispatchEvent(new realm.Event("DOMContentLoaded"));
    await flush();

    doc.getElementById("recipeSourceUrl").value = "https://recipes.test/broken";
    doc.getElementById("btnImportRecipe").dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(proviant.createRecipe).not.toHaveBeenCalled();
    expect(proviant.updateRecipe).not.toHaveBeenCalled();

    const feedback = proviant.showFeedback.mock.calls[0];
    expect(feedback[0]).toBe("error");
    expect(feedback[2]).toBe("the recipe page could not be fetched");
    expect(doc.getElementById("recipeName").value).toBe("");
  });

  it("names a refused import in the page's language", async () => {
    proviant.importRecipe.mockResolvedValue({
      code: 429,
      reason: "RECIPE_IMPORT_RATE_LIMITED",
      message: "too many recipe import requests, please try again later",
      recipe: { message: "too many recipe import requests, please try again later" },
    });

    doc.dispatchEvent(new realm.Event("DOMContentLoaded"));
    await flush();

    doc.getElementById("recipeSourceUrl").value = "https://recipes.test/pancakes";
    doc.getElementById("btnImportRecipe").dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(proviant.recipeImportRefusalMessage).toHaveBeenCalledTimes(1);
    expect(proviant.createRecipe).not.toHaveBeenCalled();
    expect(proviant.showFeedback.mock.calls[0][0]).toBe("error");
  });

  it("asks before it replaces a recipe that is open in the editor", async () => {
    doc.dispatchEvent(new realm.Event("DOMContentLoaded"));
    await flush();

    const newButton = doc.createElement("button");
    newButton.id = "btnNewRecipe";
    doc.body.appendChild(newButton);
    newButton.dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    doc.getElementById("recipeName").value = "Half-written recipe";
    doc.getElementById("recipeSourceUrl").value = "https://recipes.test/pancakes";
    doc.getElementById("btnImportRecipe").dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(proviant.showConfirm).toHaveBeenCalledTimes(1);
    expect(proviant.importRecipe).not.toHaveBeenCalled();
    expect(doc.getElementById("recipeName").value).toBe("Half-written recipe");
  });

  it("does not call the server without a URL", async () => {
    doc.dispatchEvent(new realm.Event("DOMContentLoaded"));
    await flush();

    doc.getElementById("btnImportRecipe").dispatchEvent(new realm.MouseEvent("click", { bubbles: true }));
    await flush();

    expect(proviant.importRecipe).not.toHaveBeenCalled();
    expect(proviant.showFeedback.mock.calls[0][0]).toBe("error");
  });
});
