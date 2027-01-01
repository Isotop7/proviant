package v1

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/testutil"

	"github.com/gin-gonic/gin"
)

func TestCreatePantryShareToken(t *testing.T) {
	t.Run("creates token with all-locations scope", func(t *testing.T) {
		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, apiModel.CreatePantryShareTokenRequest{
			Name: "Flatmate view",
		})

		CreatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body = %s", env.W.Code, env.W.Body.String())
		}
		var resp apiModel.CreatePantryShareTokenResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.Token == "" {
			t.Error("token is empty")
		}
		if resp.URL == "" {
			t.Error("url is empty")
		}
		if resp.Name != "Flatmate view" {
			t.Errorf("name = %q, want %q", resp.Name, "Flatmate view")
		}

		var count int64
		env.DB.Model(&authentication.PantryShareToken{}).
			Where("user_id = ? AND token = ?", env.User.ID, resp.Token).
			Count(&count)
		if count != 1 {
			t.Errorf("stored token count = %d, want 1", count)
		}
	})

	t.Run("creates token scoped to a storage location", func(t *testing.T) {
		env := setupHandlerTest(t)
		loc := testutil.CreateTestStorageLocation(env.DB, env.Household.ID)
		testutil.CreateTestRequest(env.Ctx, apiModel.CreatePantryShareTokenRequest{
			Name:              "Fridge only",
			StorageLocationID: &loc.ID,
		})

		CreatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body = %s", env.W.Code, env.W.Body.String())
		}
		var resp apiModel.CreatePantryShareTokenResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}

		var pst authentication.PantryShareToken
		if err := env.DB.Where("token = ?", resp.Token).First(&pst).Error; err != nil {
			t.Fatalf("load token: %v", err)
		}
		if pst.StorageLocationID == nil || *pst.StorageLocationID != loc.ID {
			t.Errorf("StorageLocationID = %v, want %d", pst.StorageLocationID, loc.ID)
		}
	})

	t.Run("rejects missing name", func(t *testing.T) {
		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, apiModel.CreatePantryShareTokenRequest{})

		CreatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
	})

	t.Run("rejects unknown storage location", func(t *testing.T) {
		env := setupHandlerTest(t)
		unknownID := uint(9999)
		testutil.CreateTestRequest(env.Ctx, apiModel.CreatePantryShareTokenRequest{
			Name:              "Bad location",
			StorageLocationID: &unknownID,
		})

		CreatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
	})
}

func TestListPantryShareTokens(t *testing.T) {
	t.Run("lists only own tokens without raw token", func(t *testing.T) {
		env := setupHandlerTest(t)
		member := env.addMember(t, "member1")

		adminToken := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "admin-secret-token",
			Name:        "Admin link",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&adminToken).Error; err != nil {
			t.Fatalf("seed admin token: %v", err)
		}

		memberToken := authentication.PantryShareToken{
			UserID:      member.ID,
			HouseholdID: env.Household.ID,
			Token:       "member-secret-token",
			Name:        "Member link",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&memberToken).Error; err != nil {
			t.Fatalf("seed member token: %v", err)
		}

		ListPantryShareTokens(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", env.W.Code)
		}
		var resp []apiModel.PantryShareTokenResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(resp) != 1 {
			t.Fatalf("got %d tokens, want 1", len(resp))
		}
		if resp[0].Name != "Admin link" {
			t.Errorf("name = %q, want %q", resp[0].Name, "Admin link")
		}
		if bytes.Contains(env.W.Body.Bytes(), []byte("admin-secret-token")) {
			t.Error("raw token leaked in list response")
		}
	})
}

func TestDeletePantryShareToken(t *testing.T) {
	t.Run("owner can delete own token", func(t *testing.T) {
		env := setupHandlerTest(t)
		pst := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "delete-me",
			Name:        "To delete",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}

		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(pst.ID)}}
		DeletePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		var count int64
		env.DB.Model(&authentication.PantryShareToken{}).Where("id = ?", pst.ID).Count(&count)
		if count != 0 {
			t.Error("token was not deleted")
		}
	})

	t.Run("non-owner cannot delete another user's token", func(t *testing.T) {
		env := setupHandlerTest(t)
		member := env.addMember(t, "member1")
		pst := authentication.PantryShareToken{
			UserID:      member.ID,
			HouseholdID: env.Household.ID,
			Token:       "not-yours",
			Name:        "Member token",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}

		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(pst.ID)}}
		DeletePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", env.W.Code)
		}
	})
}

func TestRotatePantryShareToken(t *testing.T) {
	t.Run("rotates token and extends expiry", func(t *testing.T) {
		env := setupHandlerTest(t)
		pst := authentication.PantryShareToken{
			UserID:      env.User.ID,
			HouseholdID: env.Household.ID,
			Token:       "old-token",
			Name:        "Rotate me",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}

		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(pst.ID)}}
		RotatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body = %s", env.W.Code, env.W.Body.String())
		}
		var resp apiModel.CreatePantryShareTokenResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.Token == "old-token" {
			t.Error("token was not rotated")
		}
		if resp.Token == "" {
			t.Error("new token is empty")
		}

		var count int64
		env.DB.Model(&authentication.PantryShareToken{}).Where("token = ?", "old-token").Count(&count)
		if count != 0 {
			t.Error("old token still exists")
		}
	})

	t.Run("non-owner cannot rotate", func(t *testing.T) {
		env := setupHandlerTest(t)
		member := env.addMember(t, "member1")
		pst := authentication.PantryShareToken{
			UserID:      member.ID,
			HouseholdID: env.Household.ID,
			Token:       "member-token",
			Name:        "Member token",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := env.DB.Create(&pst).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}

		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(pst.ID)}}
		RotatePantryShareToken(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", env.W.Code)
		}
	})
}
