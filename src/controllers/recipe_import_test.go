package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/util"
)

func TestSplitIngredientLine(t *testing.T) {
	tests := []struct {
		raw     string
		name    string
		portion string
	}{
		{"200 g flour", "flour", "200 g"},
		{"2 eggs", "eggs", "2"},
		{"salt", "salt", ""},
		{"1 1/2 cups flour", "flour", "1 1/2 cups"},
		{"200ml milk", "milk", "200ml"},
		{"1,5 kg Zucker", "Zucker", "1,5 kg"},
		{"2 EL Mehl", "Mehl", "2 EL"},
		{"a pinch of salt", "salt", "a pinch"},
		{"200 g of flour", "flour", "200 g"},
		{"ca. 200 g Mehl", "Mehl", "200 g"},
		{"½ tsp salt", "salt", "½ tsp"},
		{"½tsp salt", "salt", "½tsp"},
		{"1 Dose Tomaten", "Tomaten", "1 Dose"},
		{"", "", ""},
	}

	for _, tt := range tests {
		name, portion := splitIngredientLine(tt.raw)
		if name != tt.name || portion != tt.portion {
			t.Errorf("splitIngredientLine(%q) = (%q, %q), want (%q, %q)", tt.raw, name, portion, tt.name, tt.portion)
		}
	}
}

// recipePage wraps a JSON-LD document into a page that carries it.
func recipePage(jsonLD string) []byte {
	return []byte("<html><head><script type=\"application/ld+json\">" + jsonLD + "</script></head><body></body></html>")
}

func TestParseRecipeImportHTML(t *testing.T) {
	t.Run("reads a recipe node", func(t *testing.T) {
		body := recipePage(`{
			"@context": "https://schema.org",
			"@type": "Recipe",
			"name": "Pancakes",
			"description": "Fluffy pancakes",
			"recipeYield": "4 servings",
			"image": "https://example.test/pancakes.jpg",
			"recipeIngredient": ["200 g flour", "2 eggs"],
			"recipeInstructions": "Mix and fry."
		}`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/pancakes")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Name != "Pancakes" || draft.Description != "Fluffy pancakes" {
			t.Errorf("draft = %+v, want Pancakes with a description", draft)
		}
		if draft.Servings != 4 {
			t.Errorf("servings = %d, want 4", draft.Servings)
		}
		if draft.Instructions != "Mix and fry." {
			t.Errorf("instructions = %q, want %q", draft.Instructions, "Mix and fry.")
		}
		if draft.ImageURL != "https://example.test/pancakes.jpg" {
			t.Errorf("imageUrl = %q, want the image of the page", draft.ImageURL)
		}
		if draft.SourceURL != "https://example.test/pancakes" {
			t.Errorf("sourceUrl = %q, want the page the recipe came from", draft.SourceURL)
		}
		if len(draft.Ingredients) != 2 {
			t.Fatalf("ingredients = %d, want 2", len(draft.Ingredients))
		}
		if draft.Ingredients[0].Name != "flour" || draft.Ingredients[0].Portion != "200 g" {
			t.Errorf("first ingredient = %+v, want flour with the portion 200 g", draft.Ingredients[0])
		}
	})

	t.Run("reads a recipe node from a list", func(t *testing.T) {
		body := recipePage(`[{"@type": "WebPage"}, {"@type": "https://schema.org/Recipe", "name": "Soup", "recipeIngredient": ["1 onion"]}]`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/soup")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Name != "Soup" {
			t.Errorf("name = %q, want Soup", draft.Name)
		}
	})

	t.Run("reads a recipe node from a graph", func(t *testing.T) {
		body := recipePage(`{"@context": "https://schema.org", "@graph": [{"@type": "WebSite"}, {"@type": "Recipe", "name": "Stew", "recipeIngredient": ["2 carrots"]}]}`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/stew")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Name != "Stew" {
			t.Errorf("name = %q, want Stew", draft.Name)
		}
	})

	t.Run("reads a negative number of servings as none", func(t *testing.T) {
		body := recipePage(`{"@type": "Recipe", "name": "Dish", "recipeServings": -4}`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Servings != 0 {
			t.Errorf("servings = %d, want 0 — a negative number would be refused by the save", draft.Servings)
		}
	})

	t.Run("caps the number of servings", func(t *testing.T) {
		body := recipePage(`{"@type": "Recipe", "name": "Dish", "recipeYield": "99999999 servings"}`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Servings != util.RecipeImportMaxServings {
			t.Errorf("servings = %d, want %d", draft.Servings, util.RecipeImportMaxServings)
		}
	})

	t.Run("keeps the credentials out of the source URL", func(t *testing.T) {
		body := recipePage(`{"@type": "Recipe", "name": "Dish"}`)

		draft, err := parseRecipeImportHTML(body, "https://user:token@example.test/dish?key=secret")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.SourceURL != "https://example.test/dish?key=secret" {
			t.Errorf("sourceUrl = %q, want the URL without its credentials", draft.SourceURL)
		}
	})

	t.Run("reads a script whose type carries parameters", func(t *testing.T) {
		body := []byte("<html><head><script type=\"application/ld+json; charset=utf-8\">{\"@type\": \"Recipe\", \"name\": \"Dish\"}</script></head></html>")

		draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Name != "Dish" {
			t.Errorf("name = %q, want Dish", draft.Name)
		}
	})

	t.Run("reads a block that is wrapped in an HTML comment", func(t *testing.T) {
		body := recipePage("<!--" + `{"@type": "Recipe", "name": "Dish"}` + "-->")

		draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if draft.Name != "Dish" {
			t.Errorf("name = %q, want Dish", draft.Name)
		}
	})

	t.Run("reads the instruction shapes", func(t *testing.T) {
		tests := []struct {
			name         string
			instructions string
			want         string
		}{
			{"steps as a list of texts", `["Chop.", "Fry."]`, "Chop.\nFry."},
			{"steps as objects", `[{"@type": "HowToStep", "text": "Chop."}, {"@type": "HowToStep", "text": "Fry."}]`, "Chop.\nFry."},
			{"sections of steps", `[{"@type": "HowToSection", "name": "Sauce", "itemListElement": [{"@type": "HowToStep", "text": "Stir."}]}]`, "Sauce\nStir."},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				body := recipePage(`{"@type": "Recipe", "name": "Dish", "recipeInstructions": ` + tt.instructions + `}`)

				draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
				if err != nil {
					t.Fatalf("parseRecipeImportHTML() error = %v", err)
				}
				if draft.Instructions != tt.want {
					t.Errorf("instructions = %q, want %q", draft.Instructions, tt.want)
				}
			})
		}
	})

	t.Run("reads the image shapes", func(t *testing.T) {
		tests := []struct {
			name  string
			image string
			want  string
		}{
			{"a single url", `"https://example.test/a.jpg"`, "https://example.test/a.jpg"},
			{"a list of urls", `["https://example.test/b.jpg"]`, "https://example.test/b.jpg"},
			{"an image object", `{"@type": "ImageObject", "url": "https://example.test/c.jpg"}`, "https://example.test/c.jpg"},
			{"a scheme that is no web url", `"javascript:alert(1)"`, ""},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				body := recipePage(`{"@type": "Recipe", "name": "Dish", "image": ` + tt.image + `}`)

				draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
				if err != nil {
					t.Fatalf("parseRecipeImportHTML() error = %v", err)
				}
				if draft.ImageURL != tt.want {
					t.Errorf("imageUrl = %q, want %q", draft.ImageURL, tt.want)
				}
			})
		}
	})

	t.Run("clamps the draft to the bounds of a saved recipe", func(t *testing.T) {
		longName := strings.Repeat("a", util.RecipeImportMaxNameRunes+50)
		longQuantity := strings.Repeat("9", util.RecipeImportMaxPortionRunes+50)
		lines := make([]string, 0, util.RecipeImportMaxIngredients+10)
		for range util.RecipeImportMaxIngredients + 10 {
			lines = append(lines, longQuantity+" "+longName)
		}
		ingredientsJSON, marshalErr := json.Marshal(lines)
		if marshalErr != nil {
			t.Fatalf("marshal ingredients: %v", marshalErr)
		}
		body := recipePage(`{"@type": "Recipe", "name": "` + longName + `", "recipeIngredient": ` + string(ingredientsJSON) + `}`)

		draft, err := parseRecipeImportHTML(body, "https://example.test/dish")
		if err != nil {
			t.Fatalf("parseRecipeImportHTML() error = %v", err)
		}
		if len([]rune(draft.Name)) != util.RecipeImportMaxNameRunes {
			t.Errorf("name has %d runes, want %d", len([]rune(draft.Name)), util.RecipeImportMaxNameRunes)
		}
		if len(draft.Ingredients) != util.RecipeImportMaxIngredients {
			t.Errorf("ingredients = %d, want %d", len(draft.Ingredients), util.RecipeImportMaxIngredients)
		}
		if len([]rune(draft.Ingredients[0].Name)) != util.RecipeImportMaxNameRunes {
			t.Errorf("ingredient name has %d runes, want %d", len([]rune(draft.Ingredients[0].Name)), util.RecipeImportMaxNameRunes)
		}
		if len([]rune(draft.Ingredients[0].Portion)) != util.RecipeImportMaxPortionRunes {
			t.Errorf("portion has %d runes, want %d", len([]rune(draft.Ingredients[0].Portion)), util.RecipeImportMaxPortionRunes)
		}
	})

	t.Run("reports a page without a recipe", func(t *testing.T) {
		tests := []struct {
			name string
			body []byte
		}{
			{"no json-ld at all", []byte("<html><body><p>Nothing here</p></body></html>")},
			{"broken json-ld", recipePage(`{"@type": "Recipe", "name":`)},
			{"no recipe node", recipePage(`{"@type": "WebPage", "name": "A page"}`)},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := parseRecipeImportHTML(tt.body, "https://example.test/dish"); err != errors.ErrRecipeImportNoRecipe {
					t.Errorf("error = %v, want %v", err, errors.ErrRecipeImportNoRecipe)
				}
			})
		}
	})
}

func TestRecipeImporterImport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(recipePage(`{"@type": "Recipe", "name": "Pancakes", "recipeIngredient": ["200 g flour"], "recipeInstructions": ["Mix."]}`))
	}))
	defer server.Close()

	draft, err := NewRecipeImporter(server.Client()).Import(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if draft.Name != "Pancakes" {
		t.Errorf("name = %q, want Pancakes", draft.Name)
	}
	if draft.SourceURL != server.URL {
		t.Errorf("sourceUrl = %q, want %q", draft.SourceURL, server.URL)
	}
}

func TestRecipeImporterImportRefuses(t *testing.T) {
	t.Run("an importer without a client", func(t *testing.T) {
		// The client carries the guard that refuses internal addresses, so an
		// importer without one is a wiring mistake, not an upstream failure.
		_, err := NewRecipeImporter(nil).Import(context.Background(), "http://example.test/recipe")
		if err != errors.ErrInternalServer {
			t.Errorf("error = %v, want %v", err, errors.ErrInternalServer)
		}
	})

	t.Run("a page that answers with an error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()

		_, err := NewRecipeImporter(server.Client()).Import(context.Background(), server.URL)
		if err != errors.ErrRecipeImportFetchFailed {
			t.Errorf("error = %v, want %v", err, errors.ErrRecipeImportFetchFailed)
		}
	})

	t.Run("a page that is no HTML", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.4"))
		}))
		defer server.Close()

		_, err := NewRecipeImporter(server.Client()).Import(context.Background(), server.URL)
		if err != errors.ErrRecipeImportNotHTML {
			t.Errorf("error = %v, want %v", err, errors.ErrRecipeImportNotHTML)
		}
	})

	t.Run("a page that is too large", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(strings.Repeat("a", util.RecipeImportMaxResponseBytes+1)))
		}))
		defer server.Close()

		_, err := NewRecipeImporter(server.Client()).Import(context.Background(), server.URL)
		if err != errors.ErrRecipeImportTooLarge {
			t.Errorf("error = %v, want %v", err, errors.ErrRecipeImportTooLarge)
		}
	})

	t.Run("a page without a recipe", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body><p>Nothing here</p></body></html>"))
		}))
		defer server.Close()

		_, err := NewRecipeImporter(server.Client()).Import(context.Background(), server.URL)
		if err != errors.ErrRecipeImportNoRecipe {
			t.Errorf("error = %v, want %v", err, errors.ErrRecipeImportNoRecipe)
		}
	})
}
