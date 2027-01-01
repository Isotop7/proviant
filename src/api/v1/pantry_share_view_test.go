package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Isotop7/proviant/controllers/database"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/models/configuration"
	"github.com/Isotop7/proviant/testutil"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
)

// setupPublicViewTest builds a gin context without JWT claims, wired for the
// public share view endpoint.
func setupPublicViewTest(t *testing.T) (*gin.Context, *httptest.ResponseRecorder, *handlerTestEnv) {
	t.Helper()
	env := setupHandlerTest(t)
	ctx, w := testutil.SetupGinContext(env.DB)
	ctx.Set(util.ContextKeyRepos, database.NewRepositoryContainer(env.DB, nil))
	ctx.Set(util.ContextKeyProviantConfig, &configuration.ProviantConfiguration{})
	return ctx, w, env
}

func TestGetPantryShareView(t *testing.T) {
	t.Run("missing token returns 401", func(t *testing.T) {
		ctx, w, _ := setupPublicViewTest(t)
		GetPantryShareView(ctx)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
	})

	t.Run("invalid token returns 401", func(t *testing.T) {
		ctx, w, _ := setupPublicViewTest(t)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/pantry-share/view?token=nonexistent", nil)
		GetPantryShareView(ctx)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		ctx, w, env := setupPublicViewTest(t)
		pst := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "expired-token",
			Name:        "Expired",
			ExpiresAt:   time.Now().Add(-time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/pantry-share/view?token=expired-token", nil)
		GetPantryShareView(ctx)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
	})

	t.Run("valid token returns only non-private products", func(t *testing.T) {
		ctx, w, env := setupPublicViewTest(t)

		// Shared product
		sharedProd := testutil.CreateTestProduct(env.DB, env.Household.ID)
		sharedProd.UserID = env.User.ID
		sharedProd.IsPrivate = false
		sharedProd.ProductName = "Shared Milk"
		if err := env.DB.Save(&sharedProd).Error; err != nil {
			t.Fatalf("save shared product: %v", err)
		}

		// Private product — must NOT appear
		privateProd := testutil.CreateTestProduct(env.DB, env.Household.ID)
		privateProd.UserID = env.User.ID
		privateProd.IsPrivate = true
		privateProd.ProductName = "Secret Snack"
		if err := env.DB.Save(&privateProd).Error; err != nil {
			t.Fatalf("save private product: %v", err)
		}

		pst := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "valid-token",
			Name:        "Test share",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}

		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/pantry-share/view?token=valid-token", nil)
		GetPantryShareView(ctx)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", w.Code, w.Body.String())
		}

		var resp apiModel.PantryShareViewResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}

		// Shared product must be present
		foundShared := false
		foundPrivate := false
		for _, p := range resp.Products {
			if p.ProductName == "Shared Milk" {
				foundShared = true
			}
			if p.ProductName == "Secret Snack" {
				foundPrivate = true
			}
		}
		if !foundShared {
			t.Error("shared product missing from share view")
		}
		if foundPrivate {
			t.Error("PRIVATE product leaked into share view — privacy violation")
		}
	})

	t.Run("location-scoped token returns only products in that location", func(t *testing.T) {
		ctx, w, env := setupPublicViewTest(t)

		locA := testutil.CreateTestStorageLocation(env.DB, env.Household.ID)
		locA.Name = "Fridge"
		if err := env.DB.Save(&locA).Error; err != nil {
			t.Fatalf("save locA: %v", err)
		}
		locB := testutil.CreateTestStorageLocation(env.DB, env.Household.ID)
		locB.Name = "Pantry"
		if err := env.DB.Save(&locB).Error; err != nil {
			t.Fatalf("save locB: %v", err)
		}

		// Product in Fridge
		prodA := testutil.CreateTestProduct(env.DB, env.Household.ID)
		prodA.UserID = env.User.ID
		prodA.IsPrivate = false
		prodA.ProductName = "Fridge Item"
		prodA.StorageLocationID = &locA.ID
		if err := env.DB.Save(&prodA).Error; err != nil {
			t.Fatalf("save prodA: %v", err)
		}

		// Product in Pantry — must NOT appear in Fridge-scoped share
		prodB := testutil.CreateTestProduct(env.DB, env.Household.ID)
		prodB.UserID = env.User.ID
		prodB.IsPrivate = false
		prodB.ProductName = "Pantry Item"
		prodB.StorageLocationID = &locB.ID
		if err := env.DB.Save(&prodB).Error; err != nil {
			t.Fatalf("save prodB: %v", err)
		}

		pst := authentication.PantryShareToken{
			UserID:            env.User.ID,
			HouseholdID:       env.Household.ID,
			Token:             "fridge-token",
			Name:              "Fridge share",
			StorageLocationID: &locA.ID,
			ExpiresAt:         time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}

		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/pantry-share/view?token=fridge-token", nil)
		GetPantryShareView(ctx)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", w.Code, w.Body.String())
		}

		var resp apiModel.PantryShareViewResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}

		foundFridge := false
		foundPantry := false
		for _, p := range resp.Products {
			if p.ProductName == "Fridge Item" {
				foundFridge = true
			}
			if p.ProductName == "Pantry Item" {
				foundPantry = true
			}
		}
		if !foundFridge {
			t.Error("fridge product missing from fridge-scoped share")
		}
		if foundPantry {
			t.Error("pantry product leaked into fridge-scoped share — scope violation")
		}
		if resp.ScopeName != "Fridge" {
			t.Errorf("ScopeName = %q, want %q", resp.ScopeName, "Fridge")
		}
	})

	t.Run("archived products are excluded", func(t *testing.T) {
		ctx, w, env := setupPublicViewTest(t)

		// Active product
		active := testutil.CreateTestProduct(env.DB, env.Household.ID)
		active.UserID = env.User.ID
		active.IsPrivate = false
		active.ProductName = "Active Item"
		if err := env.DB.Save(&active).Error; err != nil {
			t.Fatalf("save active: %v", err)
		}

		// Archived (soft-deleted) product — must NOT appear
		archived := testutil.CreateTestProduct(env.DB, env.Household.ID)
		archived.UserID = env.User.ID
		archived.IsPrivate = false
		archived.ProductName = "Archived Item"
		if err := env.DB.Save(&archived).Error; err != nil {
			t.Fatalf("save archived: %v", err)
		}
		if err := env.DB.Delete(&archived).Error; err != nil {
			t.Fatalf("soft-delete: %v", err)
		}

		pst := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "archive-token",
			Name:        "Archive test",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}

		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/pantry-share/view?token=archive-token", nil)
		GetPantryShareView(ctx)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}

		var resp apiModel.PantryShareViewResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}

		for _, p := range resp.Products {
			if p.ProductName == "Archived Item" {
				t.Error("archived product leaked into share view")
			}
		}
	})
}
