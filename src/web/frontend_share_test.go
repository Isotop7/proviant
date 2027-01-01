package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/testutil"
)

func TestPantryShareView(t *testing.T) {
	t.Run("missing token renders error", func(t *testing.T) {
		env := newHandlerEnv(t)
		w := env.run(0, "/web/share/pantry", nil, env.frontend.PantryShareView)
		requireStatus(t, w, http.StatusBadRequest)
	})

	t.Run("invalid token renders not found", func(t *testing.T) {
		env := newHandlerEnv(t)
		w := env.run(0, "/web/share/pantry?token=nonexistent", nil, env.frontend.PantryShareView)
		requireStatus(t, w, http.StatusNotFound)
	})

	t.Run("expired token renders gone", func(t *testing.T) {
		env := newHandlerEnv(t)
		household := testutil.CreateTestHousehold(env.db, 0)
		user := testutil.CreateTestUser(env.db, household.ID)
		pst := authentication.PantryShareToken{
			UserID:      user.ID,
			HouseholdID: household.ID,
			Token:       "expired-share-token",
			Name:        "Expired",
			ExpiresAt:   time.Now().Add(-time.Hour),
		}
		if err := env.db.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}
		w := env.run(0, "/web/share/pantry?token=expired-share-token", nil, env.frontend.PantryShareView)
		requireStatus(t, w, http.StatusGone)
	})

	t.Run("valid token renders share page", func(t *testing.T) {
		env := newHandlerEnv(t)
		household := testutil.CreateTestHousehold(env.db, 0)
		user := testutil.CreateTestUser(env.db, household.ID)

		prod := testutil.CreateTestProduct(env.db, household.ID)
		prod.UserID = user.ID
		prod.IsPrivate = false
		prod.ProductName = "Shared Milk"
		if err := env.db.Save(&prod).Error; err != nil {
			t.Fatalf("save product: %v", err)
		}

		pst := authentication.PantryShareToken{
			UserID:      user.ID,
			HouseholdID: household.ID,
			Token:       "valid-share-token",
			Name:        "Test share",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.db.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}

		w := env.run(0, "/web/share/pantry?token=valid-share-token", nil, env.frontend.PantryShareView)
		requireStatus(t, w, http.StatusOK)
		requireContains(t, w, "Shared Milk")
	})

	t.Run("private products never appear on share page", func(t *testing.T) {
		env := newHandlerEnv(t)
		household := testutil.CreateTestHousehold(env.db, 0)
		user := testutil.CreateTestUser(env.db, household.ID)

		privateProd := testutil.CreateTestProduct(env.db, household.ID)
		privateProd.UserID = user.ID
		privateProd.IsPrivate = true
		privateProd.ProductName = "Secret Snack"
		if err := env.db.Save(&privateProd).Error; err != nil {
			t.Fatalf("save private product: %v", err)
		}

		pst := authentication.PantryShareToken{
			UserID:      user.ID,
			HouseholdID: household.ID,
			Token:       "privacy-token",
			Name:        "Privacy test",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.db.Create(&pst).Error; err != nil {
			t.Fatalf("seed token: %v", err)
		}

		w := env.run(0, "/web/share/pantry?token=privacy-token", nil, env.frontend.PantryShareView)
		requireStatus(t, w, http.StatusOK)
		body := w.Body.String()
		if strings.Contains(body, "Secret Snack") {
			t.Error("PRIVATE product leaked into share page — privacy violation")
		}
	})
}
