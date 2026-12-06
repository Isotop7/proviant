// E2E seed — writes the template database the browser harness copies per test.
//
// Usage (from src/, the module root):
//
//	go build -o <bin> ../tests/e2e/seed/main.go && <bin>
//
// The file sits outside src/, which is the module root, so it is built by file
// path rather than by package pattern. That also keeps it invisible to
// `go test ./...`, `task vet`, `task check` and `task modernize`, the same way
// the demo seeder at the repository root is.
//
// This is not the demo seed. The demo data belongs to the public demo instance
// and marks its users as not onboarded, so a login there lands on
// /web/onboarding instead of the dashboard. The fixtures here are the ones the
// browser flows assert on, so they carry known ids and absolute dates.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Isotop7/proviant/migrations"
	"github.com/Isotop7/proviant/models/authentication"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/util"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	seedFile = "e2e_seed.db"

	// E2EUsername and E2EPassword are the credentials the sign-in flow types.
	// The password satisfies the strictest reading of the password policy
	// (length, uppercase, digit, special) so a change to the policy defaults or
	// to the config template cannot lock the suite out.
	E2EUsername = "e2e"
	E2EPassword = "E2e-Harness-Pass1!"

	// ManualAddBarcode is the barcode the manual-add flow types. No seeded
	// product may carry it: a create that matches an existing row is answered
	// with a duplicate prompt instead of a new row.
	ManualAddBarcode = "4006381333900"

	// E2EResetToken is the raw token behind the seeded password reset. The
	// reset link only reaches the browser through a mail, which no browser flow
	// can read, so the token is a fixture. It must change together with
	// E2E_RESET_TOKEN in tests/e2e/fixtures.mjs.
	E2EResetToken = "e2e-password-reset-token"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e seed:", err)
		os.Exit(1)
	}
	fmt.Println(seedFile, "created")
}

func run() error {
	if err := os.Remove(seedFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing the previous %s: %w", seedFile, err)
	}

	db, err := gorm.Open(sqlite.Open(seedFile), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("opening %s: %w", seedFile, err)
	}

	// The production migration path, so the fixture database can never drift
	// from the schema the server runs on.
	if err := migrations.AutoMigrateAll(db); err != nil {
		return fmt.Errorf("migrating: %w", err)
	}

	return seedHousehold(db)
}

func seedHousehold(db *gorm.DB) error {
	now := time.Now().UTC().Truncate(time.Second)
	verifiedAt := now.Add(-time.Hour)

	// Written first: the rows below are in the count model, so the cutover has
	// already happened. Without the marker the server treats them as legacy and
	// leaves the waste rate empty.
	if err := db.Create(&dbModel.ModelCutover{
		Name:      util.CountModelCutover,
		CutoverAt: now,
	}).Error; err != nil {
		return fmt.Errorf("model cutover: %w", err)
	}

	household := dbModel.Household{
		Model:   gorm.Model{ID: 1},
		Name:    "E2E Household",
		AdminID: 1,
	}
	if err := db.Create(&household).Error; err != nil {
		return fmt.Errorf("household: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(E2EPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hashing the password: %w", err)
	}

	// User declares its own ID, which shadows the embedded gorm.Model.ID, so
	// both are set: the outer one is the persisted primary key.
	user := authentication.User{
		Model:           gorm.Model{ID: 1},
		ID:              1,
		Username:        E2EUsername,
		DisplayName:     "E2E User",
		MailAddress:     "e2e@proviant.test",
		Password:        string(hash),
		EmailVerifiedAt: &verifiedAt,
		HouseholdID:     1,
		Role:            authentication.RoleAdmin,
	}
	if err := db.Create(&user).Error; err != nil {
		return fmt.Errorf("user: %w", err)
	}

	// OnboardingCompleted keeps the login redirect on /web rather than sending
	// the flow to /web/onboarding.
	onboarding := dbModel.OnboardingState{
		Model:               gorm.Model{ID: 1},
		UserID:              1,
		ProfileStepDone:     true,
		NotificationsSetup:  true,
		HouseholdStepDone:   true,
		OnboardingCompleted: true,
	}
	if err := db.Create(&onboarding).Error; err != nil {
		return fmt.Errorf("onboarding state: %w", err)
	}

	// A pending reset for the seeded user, stored the way the production path
	// stores it: only the SHA-256 digest of the raw token is persisted.
	//
	// The expiry is written in local time, exactly as
	// controllers.GeneratePasswordResetToken writes it. ApplyPasswordReset
	// compares expires_at against a local time inside SQL, which under the
	// sqlite driver is a string comparison — a UTC expiry here reads as expired
	// on any machine whose zone is not UTC.
	//
	// The window is a day rather than the production hour: the template is
	// written once per run and copied into every test, so an hour would expire
	// mid-run on a slow machine.
	reset := dbModel.PasswordReset{
		Model:     gorm.Model{ID: 1},
		UserID:    1,
		TokenHash: dbModel.HashPasswordResetToken(E2EResetToken),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}
	if err := db.Create(&reset).Error; err != nil {
		return fmt.Errorf("password reset: %w", err)
	}

	locations := []dbModel.StorageLocation{
		{Model: gorm.Model{ID: 1}, HouseholdID: 1, Name: "Fridge", Icon: "🧊", SortOrder: 0},
		{Model: gorm.Model{ID: 2}, HouseholdID: 1, Name: "Pantry", Icon: "🏪", SortOrder: 1},
	}
	if err := db.Create(&locations).Error; err != nil {
		return fmt.Errorf("storage locations: %w", err)
	}

	// Every product carries a pack size. The server's pack-size backfill walks
	// the rows whose pack size is empty and looks each barcode up against the
	// live Open Food Facts API on boot, so an empty pack size would put an
	// outbound request in front of every test.
	products := []dbModel.Product{
		{
			Model:             gorm.Model{ID: 1},
			ProductName:       "E2E Milk",
			Barcode:           "4006381333917",
			HouseholdID:       1,
			UserID:            1,
			StorageLocationID: uintPtr(1),
			ExpireAt:          now.AddDate(0, 0, 5),
			ScannedAt:         now.AddDate(0, 0, -2),
			Quantity:          2,
			PackSize:          "1 L",
			Categories:        "en:dairy-products,en:milk",
		},
		{
			Model:             gorm.Model{ID: 2},
			ProductName:       "E2E Rice",
			Barcode:           "4006381333924",
			HouseholdID:       1,
			UserID:            1,
			StorageLocationID: uintPtr(2),
			ExpireAt:          now.AddDate(0, 1, 0),
			ScannedAt:         now.AddDate(0, 0, -9),
			Quantity:          1,
			PackSize:          "1 kg",
			Categories:        "en:cereals-and-potatoes,en:rice",
		},
		{
			Model:             gorm.Model{ID: 3},
			ProductName:       "E2E Yoghurt",
			Barcode:           "4006381333931",
			HouseholdID:       1,
			UserID:            1,
			StorageLocationID: uintPtr(1),
			ExpireAt:          now.AddDate(0, 0, 2),
			ScannedAt:         now.AddDate(0, 0, -1),
			Quantity:          4,
			PackSize:          "500 g",
			Categories:        "en:dairy-products,en:yoghurts",
		},
	}
	if err := db.Create(&products).Error; err != nil {
		return fmt.Errorf("products: %w", err)
	}

	// The second list item is the current cycle of a recurrence that has come
	// due, so the first read of the list writes the next cycle: the seeded row
	// goes and a new one takes its place. A browser flow cannot wait a week for
	// a due date, so the fixture is what proves a cycle reappears.
	recurrence := dbModel.ShoppingListRecurrence{
		Model:          gorm.Model{ID: 1},
		HouseholdID:    1,
		CreatedBy:      1,
		Name:           "E2E Butter",
		Category:       "Dairy",
		Quantity:       2,
		Interval:       util.RecurrenceIntervalWeekly,
		CycleStartedAt: now,
		NextDueAt:      now.AddDate(0, 0, -1),
	}
	if err := db.Create(&recurrence).Error; err != nil {
		return fmt.Errorf("shopping list recurrence: %w", err)
	}

	// The shopping list page renders its container only when the household has
	// items, so the check-an-item flow needs a list that is not empty.
	items := []dbModel.ShoppingListItem{
		{
			Model:       gorm.Model{ID: 1},
			HouseholdID: 1,
			Name:        "E2E Bread",
			Category:    "Bakery",
			Quantity:    1,
			CreatedBy:   1,
		},
		{
			Model:           gorm.Model{ID: 2},
			HouseholdID:     1,
			RecurringItemID: uintPtr(1),
			Name:            "E2E Butter",
			Category:        "Dairy",
			Quantity:        2,
			CreatedBy:       1,
		},
	}
	if err := db.Create(&items).Error; err != nil {
		return fmt.Errorf("shopping list items: %w", err)
	}

	return nil
}

func uintPtr(value uint) *uint {
	return &value
}
