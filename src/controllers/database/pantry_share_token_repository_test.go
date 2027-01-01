package database

import (
	"testing"
	"time"

	"github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/testutil"
	"gorm.io/gorm"
)

func TestPantryShareTokenRepository(t *testing.T) {
	db := testutil.SetupTestDB(t)
	repo := NewPantryShareTokenRepository(db)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	t.Run("create and get by token", func(t *testing.T) {
		pst := authentication.PantryShareToken{
			UserID:      user.ID,
			HouseholdID: household.ID,
			Token:       "share-token-1",
			Name:        "Flatmate view",
			ExpiresAt:   time.Now().Add(24 * time.Hour),
		}
		if err := repo.Create(&pst); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if pst.ID == 0 {
			t.Error("Create() did not set ID")
		}
		found, err := repo.GetByToken("share-token-1")
		if err != nil {
			t.Fatalf("GetByToken() error = %v", err)
		}
		if found.UserID != user.ID {
			t.Errorf("GetByToken() UserID = %d, want %d", found.UserID, user.ID)
		}
		if found.Name != "Flatmate view" {
			t.Errorf("GetByToken() Name = %q, want %q", found.Name, "Flatmate view")
		}
	})

	t.Run("get by token not found", func(t *testing.T) {
		if _, err := repo.GetByToken("missing"); err != gorm.ErrRecordNotFound {
			t.Errorf("GetByToken() error = %v, want %v", err, gorm.ErrRecordNotFound)
		}
	})

	t.Run("expired token is rejected", func(t *testing.T) {
		expired := authentication.PantryShareToken{
			UserID:      user.ID,
			HouseholdID: household.ID,
			Token:       "share-token-expired",
			Name:        "Expired",
			ExpiresAt:   time.Now().Add(-time.Hour),
		}
		if err := repo.Create(&expired); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if _, err := repo.GetByToken("share-token-expired"); err != errors.ErrPantryShareTokenExpired {
			t.Errorf("GetByToken() error = %v, want %v", err, errors.ErrPantryShareTokenExpired)
		}
	})

	t.Run("get by id scoped to user", func(t *testing.T) {
		otherUser := testutil.CreateTestUser(db, household.ID)
		pst := authentication.PantryShareToken{
			UserID:      otherUser.ID,
			HouseholdID: household.ID,
			Token:       "share-token-other",
			Name:        "Other user token",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := repo.Create(&pst); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		// Owner can get it
		found, err := repo.GetByID(pst.ID, otherUser.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if found.Token != "share-token-other" {
			t.Errorf("GetByID() Token = %q, want %q", found.Token, "share-token-other")
		}

		// Non-owner cannot get it
		if _, err := repo.GetByID(pst.ID, user.ID); err != gorm.ErrRecordNotFound {
			t.Errorf("GetByID(non-owner) error = %v, want %v", err, gorm.ErrRecordNotFound)
		}
	})

	t.Run("list by user id", func(t *testing.T) {
		listUser := testutil.CreateTestUser(db, household.ID)
		for _, name := range []string{"Link A", "Link B"} {
			pst := authentication.PantryShareToken{
				UserID:      listUser.ID,
				HouseholdID: household.ID,
				Token:       "share-list-" + name,
				Name:        name,
				ExpiresAt:   time.Now().Add(time.Hour),
			}
			if err := repo.Create(&pst); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
		}
		tokens, err := repo.ListByUserID(listUser.ID)
		if err != nil {
			t.Fatalf("ListByUserID() error = %v", err)
		}
		if len(tokens) != 2 {
			t.Errorf("ListByUserID() returned %d tokens, want 2", len(tokens))
		}
	})

	t.Run("count by household id", func(t *testing.T) {
		count, err := repo.CountByHouseholdID(household.ID)
		if err != nil {
			t.Fatalf("CountByHouseholdID() error = %v", err)
		}
		if count < 1 {
			t.Errorf("CountByHouseholdID() = %d, want >= 1", count)
		}
	})

	t.Run("delete by id scoped to user", func(t *testing.T) {
		delUser := testutil.CreateTestUser(db, household.ID)
		pst := authentication.PantryShareToken{
			UserID:      delUser.ID,
			HouseholdID: household.ID,
			Token:       "share-token-del",
			Name:        "To delete",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := repo.Create(&pst); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		// Non-owner delete is a no-op
		if err := repo.DeleteByID(pst.ID, user.ID); err != nil {
			t.Fatalf("DeleteByID(non-owner) error = %v", err)
		}
		if _, err := repo.GetByID(pst.ID, delUser.ID); err != nil {
			t.Errorf("token should still exist after non-owner delete: %v", err)
		}

		// Owner delete works
		if err := repo.DeleteByID(pst.ID, delUser.ID); err != nil {
			t.Fatalf("DeleteByID() error = %v", err)
		}
		if _, err := repo.GetByID(pst.ID, delUser.ID); err != gorm.ErrRecordNotFound {
			t.Errorf("GetByID() after delete error = %v, want %v", err, gorm.ErrRecordNotFound)
		}
	})

	t.Run("update persists changes", func(t *testing.T) {
		updateUser := testutil.CreateTestUser(db, household.ID)
		pst := authentication.PantryShareToken{
			UserID:      updateUser.ID,
			HouseholdID: household.ID,
			Token:       "share-token-update",
			Name:        "To update",
			ExpiresAt:   time.Now().Add(time.Hour),
		}
		if err := repo.Create(&pst); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		pst.Token = "share-token-rotated"
		pst.ExpiresAt = time.Now().Add(48 * time.Hour)
		if err := repo.Update(&pst); err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		found, err := repo.GetByToken("share-token-rotated")
		if err != nil {
			t.Fatalf("GetByToken() after update error = %v", err)
		}
		if found.ID != pst.ID {
			t.Errorf("Update() changed ID: got %d, want %d", found.ID, pst.ID)
		}
	})

	t.Run("delete by user id removes all user tokens", func(t *testing.T) {
		delAllUser := testutil.CreateTestUser(db, household.ID)
		for _, name := range []string{"X", "Y"} {
			pst := authentication.PantryShareToken{
				UserID:      delAllUser.ID,
				HouseholdID: household.ID,
				Token:       "share-delall-" + name,
				Name:        name,
				ExpiresAt:   time.Now().Add(time.Hour),
			}
			if err := repo.Create(&pst); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
		}
		if err := repo.DeleteByUserID(delAllUser.ID); err != nil {
			t.Fatalf("DeleteByUserID() error = %v", err)
		}
		tokens, err := repo.ListByUserID(delAllUser.ID)
		if err != nil {
			t.Fatalf("ListByUserID() error = %v", err)
		}
		if len(tokens) != 0 {
			t.Errorf("ListByUserID() after delete returned %d tokens, want 0", len(tokens))
		}
	})
}
