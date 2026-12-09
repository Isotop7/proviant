package v1

import (
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	apiModel "github.com/Isotop7/proviant/models/api"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/testutil"
	"github.com/Isotop7/proviant/util"
)

// recipeImportPage is a page that carries a recipe in its JSON-LD.
const recipeImportPage = `<html><head><script type="application/ld+json">
{"@context":"https://schema.org","@type":"Recipe","name":"Pancakes","description":"Fluffy pancakes",
"recipeYield":"4 servings","recipeIngredient":["200 g flour","2 eggs"],"recipeInstructions":["Mix.","Fry."]}
</script></head><body></body></html>`

// importRecipeServer serves a page that carries a recipe and lets the test
// swap the answer.
func importRecipeServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

// importRecipeURL names the test server by name instead of by address. The
// import refuses a literal internal address before it fetches anything, so a
// test that wants the fetch to happen has to name the server.
func importRecipeURL(server *httptest.Server) string {
	return strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
}

func TestImportRecipeFromURL(t *testing.T) {
	t.Run("returns a draft and saves nothing", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(recipeImportPage))
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		var draft apiModel.RecipeImportResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &draft); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if draft.Name != "Pancakes" || draft.Servings != 4 {
			t.Errorf("draft = %+v, want Pancakes with 4 servings", draft)
		}
		if draft.Instructions != "Mix.\nFry." {
			t.Errorf("instructions = %q, want the two steps of the page", draft.Instructions)
		}
		if len(draft.Ingredients) != 2 {
			t.Fatalf("ingredients = %d, want 2", len(draft.Ingredients))
		}
		if draft.Ingredients[0].Name != "flour" || draft.Ingredients[0].Portion != "200 g" {
			t.Errorf("first ingredient = %+v, want flour with the portion 200 g", draft.Ingredients[0])
		}

		var recipes int64
		if err := env.DB.Model(&dbModel.Recipe{}).Count(&recipes).Error; err != nil {
			t.Fatalf("count recipes: %v", err)
		}
		if recipes != 0 {
			t.Errorf("the import wrote %d recipes, want none: the draft is saved by the user", recipes)
		}
	})

	t.Run("refuses a URL that is no web URL", func(t *testing.T) {
		for _, rawURL := range []string{"", "ftp://example.test/recipe", "example.test/recipe"} {
			env := setupHandlerTest(t)
			testutil.CreateTestRequest(env.Ctx, map[string]any{"url": rawURL})

			ImportRecipeFromURL(env.Ctx, env.AppCtx)

			if env.W.Code != http.StatusBadRequest {
				t.Errorf("status for %q = %d, want 400", rawURL, env.W.Code)
			}
		}
	})

	t.Run("refuses an internal address", func(t *testing.T) {
		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": "http://127.0.0.1:8080/recipe"})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("refuses a name that resolves to an internal address", func(t *testing.T) {
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(recipeImportPage))
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("refuses a redirect to an internal address", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("reports a page without a recipe", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body><p>Nothing here</p></body></html>"))
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusUnprocessableEntity {
			t.Errorf("status = %d, want 422; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("reports a page that is no HTML", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.4"))
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadGateway {
			t.Errorf("status = %d, want 502; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("reports a page that answers with an error", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadGateway {
			t.Errorf("status = %d, want 502; body = %s", env.W.Code, env.W.Body.String())
		}
	})

	t.Run("reports a page that is too large", func(t *testing.T) {
		setSSRFGuardTransport(t, http.DefaultTransport)
		server := importRecipeServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(strings.Repeat("a", util.RecipeImportMaxResponseBytes+1)))
		})

		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"url": importRecipeURL(server)})

		ImportRecipeFromURL(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadGateway {
			t.Errorf("status = %d, want 502; body = %s", env.W.Code, env.W.Body.String())
		}
	})
}

// The log must not carry the URL a member pasted: it can hold a token.
func TestUrlFreeError(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://user:token@example.test/dish?key=secret", Err: stderrors.New("connection refused")}

	rendered := urlFreeError(err)
	if rendered != "connection refused" {
		t.Errorf("urlFreeError() = %q, want the cause of the failure", rendered)
	}
	if strings.Contains(rendered, "token") || strings.Contains(rendered, "secret") {
		t.Errorf("urlFreeError() = %q, want no URL and no credentials", rendered)
	}
}
