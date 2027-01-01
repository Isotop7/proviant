package database

import (
	"fmt"
	"testing"
	"time"

	"github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/testutil"
	"github.com/Isotop7/proviant/util"
)

// The purge must only touch soft-deleted rows past the cutoff. Active products
// and recently archived ones survive.
func TestPurgeArchivedProductsOnlyRemovesOldArchived(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	// Active product — must survive.
	active := testutil.CreateTestProduct(db, household.ID, user.ID)

	// Recently archived — must survive.
	recent := testutil.CreateTestProduct(db, household.ID, user.ID)
	if err := db.Delete(recent).Error; err != nil {
		t.Fatalf("soft-delete recent product: %v", err)
	}

	// Old archived — must be purged.
	old := testutil.CreateTestProduct(db, household.ID, user.ID)
	if err := db.Delete(old).Error; err != nil {
		t.Fatalf("soft-delete old product: %v", err)
	}
	oldDate := time.Now().AddDate(0, 0, -200)
	if err := db.Model(&database.Product{}).Unscoped().
		Where("id = ?", old.ID).
		Update("deleted_at", oldDate).Error; err != nil {
		t.Fatalf("backdate old product: %v", err)
	}

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != 1 {
		t.Errorf("purged = %d, want 1", purged)
	}

	// Active product still there.
	var count int64
	if err := db.Model(&database.Product{}).Where("id = ?", active.ID).Count(&count).Error; err != nil {
		t.Fatalf("count active: %v", err)
	}
	if count != 1 {
		t.Error("active product was purged")
	}

	// Recent archived still there (soft-deleted).
	if err := db.Unscoped().Model(&database.Product{}).Where("id = ?", recent.ID).Count(&count).Error; err != nil {
		t.Fatalf("count recent: %v", err)
	}
	if count != 1 {
		t.Error("recently archived product was purged")
	}

	// Old archived is gone (hard-deleted).
	if err := db.Unscoped().Model(&database.Product{}).Where("id = ?", old.ID).Count(&count).Error; err != nil {
		t.Fatalf("count old: %v", err)
	}
	if count != 0 {
		t.Error("old archived product was not purged")
	}
}

// The purge clears foreign-key references before deleting so dependent rows
// keep their own data and the delete does not fail on a constraint.
func TestPurgeArchivedProductsClearsReferences(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	product := testutil.CreateTestProduct(db, household.ID, user.ID)
	if err := db.Delete(product).Error; err != nil {
		t.Fatalf("soft-delete product: %v", err)
	}
	oldDate := time.Now().AddDate(0, 0, -200)
	if err := db.Model(&database.Product{}).Unscoped().
		Where("id = ?", product.ID).
		Update("deleted_at", oldDate).Error; err != nil {
		t.Fatalf("backdate product: %v", err)
	}

	// SavingsRecord references the product with a non-nullable product_id.
	savings := &database.SavingsRecord{
		HouseholdID: household.ID,
		ProductID:   product.ID,
		ProductName: "Test Product",
		EventType:   database.SavingsEventTypeConsumed,
		PriceEUR:    1.99,
		CO2Kg:       0.5,
		Amount:      1,
	}
	if err := db.Create(savings).Error; err != nil {
		t.Fatalf("create savings record: %v", err)
	}

	// ActivityLog references the product with a non-nullable product_id.
	userID := user.ID
	activity := &database.ActivityLog{
		HouseholdID: household.ID,
		UserID:      &userID,
		UserName:    user.Username,
		ProductID:   product.ID,
		ProductName: product.ProductName,
		Action:      database.ActivityActionConsume,
		Timestamp:   time.Now(),
	}
	if err := db.Create(activity).Error; err != nil {
		t.Fatalf("create activity log: %v", err)
	}

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != 1 {
		t.Errorf("purged = %d, want 1", purged)
	}

	// Savings record survives with product_id zeroed.
	var updatedSavings database.SavingsRecord
	if err := db.First(&updatedSavings, savings.ID).Error; err != nil {
		t.Fatalf("load savings record: %v", err)
	}
	if updatedSavings.ProductID != 0 {
		t.Errorf("savings ProductID = %d, want 0", updatedSavings.ProductID)
	}
	if updatedSavings.ProductName != "Test Product" {
		t.Errorf("savings ProductName = %q, want %q", updatedSavings.ProductName, "Test Product")
	}

	// Activity log survives with product_id zeroed.
	var updatedActivity database.ActivityLog
	if err := db.First(&updatedActivity, activity.ID).Error; err != nil {
		t.Fatalf("load activity log: %v", err)
	}
	if updatedActivity.ProductID != 0 {
		t.Errorf("activity ProductID = %d, want 0", updatedActivity.ProductID)
	}
}

// Nothing to purge is a no-op that returns zero.
func TestPurgeArchivedProductsNoopWhenNothingOld(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	// Only active products, nothing archived.
	testutil.CreateTestProduct(db, household.ID, user.ID)
	testutil.CreateTestProduct(db, household.ID, user.ID)

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != 0 {
		t.Errorf("purged = %d, want 0", purged)
	}
}

// The purge processes products in batches of 500. More than one batch must
// all be purged in a single call.
func TestPurgeArchivedProductsMultipleBatches(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	// Create 501 old archived products — one more than the batch size.
	// Seeded with CreateInBatches so the test setup itself is fast.
	const total = 501
	oldDate := time.Now().AddDate(0, 0, -200)
	products := make([]database.Product, total)
	for i := range products {
		products[i] = database.Product{
			HouseholdID: household.ID,
			UserID:      user.ID,
			ProductName: fmt.Sprintf("Batch Product %d", i),
			Barcode:     fmt.Sprintf("4006381%07d", i),
			Quantity:    1,
		}
	}
	if err := db.CreateInBatches(products, 100).Error; err != nil {
		t.Fatalf("seed products: %v", err)
	}

	// Soft-delete and backdate only the products we just created, scoped by
	// household so a shared test DB cannot leak rows into this test.
	if err := db.Where(util.QueryHouseholdId, household.ID).Delete(&database.Product{}).Error; err != nil {
		t.Fatalf("soft-delete all: %v", err)
	}
	if err := db.Model(&database.Product{}).Unscoped().
		Where(util.QueryHouseholdId, household.ID).
		Where(util.WhereDeletedIsNotNull).
		Update("deleted_at", oldDate).Error; err != nil {
		t.Fatalf("backdate all: %v", err)
	}

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != total {
		t.Errorf("purged = %d, want %d", purged, total)
	}

	// Verify none remain.
	var remaining int64
	if err := db.Unscoped().Model(&database.Product{}).
		Where(util.WhereDeletedIsNotNull).
		Count(&remaining).Error; err != nil {
		t.Fatalf("count remaining: %v", err)
	}
	if remaining != 0 {
		t.Errorf("remaining archived = %d, want 0", remaining)
	}
}

// The purge clears nullable product_id references before deleting.
func TestPurgeArchivedProductsClearsNullableReferences(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	product := testutil.CreateTestProduct(db, household.ID, user.ID)
	if err := db.Delete(product).Error; err != nil {
		t.Fatalf("soft-delete product: %v", err)
	}
	oldDate := time.Now().AddDate(0, 0, -200)
	if err := db.Model(&database.Product{}).Unscoped().
		Where("id = ?", product.ID).
		Update("deleted_at", oldDate).Error; err != nil {
		t.Fatalf("backdate product: %v", err)
	}

	productID := product.ID

	// ShoppingListItem with nullable product_id.
	item := &database.ShoppingListItem{
		HouseholdID: household.ID,
		ProductID:   &productID,
		Name:        "Test Item",
		CreatedBy:   user.ID,
	}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("create shopping list item: %v", err)
	}

	// ExpiryScan with nullable product_id.
	scan := &database.ExpiryScan{
		ProductID:    &productID,
		UserID:       user.ID,
		ScannedAt:    time.Now(),
		DetectedDate: time.Now(),
		Confidence:   0.95,
		RawText:      "test",
	}
	if err := db.Create(scan).Error; err != nil {
		t.Fatalf("create expiry scan: %v", err)
	}

	// ShoppingListRecurrence with nullable product_id.
	recurrence := &database.ShoppingListRecurrence{
		HouseholdID: household.ID,
		ProductID:   &productID,
		CreatedBy:   user.ID,
		Name:        "Test Recurrence",
		Interval:    "weekly",
		NextDueAt:   time.Now(),
	}
	if err := db.Create(recurrence).Error; err != nil {
		t.Fatalf("create shopping list recurrence: %v", err)
	}

	// Recipe + RecipeIngredient with nullable product_id.
	recipe := &database.Recipe{
		HouseholdID: household.ID,
		Name:        "Test Recipe",
		CreatedBy:   user.ID,
	}
	if err := db.Create(recipe).Error; err != nil {
		t.Fatalf("create recipe: %v", err)
	}
	ingredient := &database.RecipeIngredient{
		RecipeID:  recipe.ID,
		ProductID: &productID,
		Name:      "Test Ingredient",
	}
	if err := db.Create(ingredient).Error; err != nil {
		t.Fatalf("create recipe ingredient: %v", err)
	}

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != 1 {
		t.Errorf("purged = %d, want 1", purged)
	}

	// Shopping list item survives with product_id nilled.
	var updatedItem database.ShoppingListItem
	if err := db.First(&updatedItem, item.ID).Error; err != nil {
		t.Fatalf("load shopping list item: %v", err)
	}
	if updatedItem.ProductID != nil {
		t.Errorf("item ProductID = %v, want nil", *updatedItem.ProductID)
	}

	// Expiry scan survives with product_id nilled.
	var updatedScan database.ExpiryScan
	if err := db.First(&updatedScan, scan.ID).Error; err != nil {
		t.Fatalf("load expiry scan: %v", err)
	}
	if updatedScan.ProductID != nil {
		t.Errorf("scan ProductID = %v, want nil", *updatedScan.ProductID)
	}

	// Shopping list recurrence survives with product_id nilled.
	var updatedRecurrence database.ShoppingListRecurrence
	if err := db.First(&updatedRecurrence, recurrence.ID).Error; err != nil {
		t.Fatalf("load shopping list recurrence: %v", err)
	}
	if updatedRecurrence.ProductID != nil {
		t.Errorf("recurrence ProductID = %v, want nil", *updatedRecurrence.ProductID)
	}

	// Recipe ingredient survives with product_id nilled.
	var updatedIngredient database.RecipeIngredient
	if err := db.First(&updatedIngredient, ingredient.ID).Error; err != nil {
		t.Fatalf("load recipe ingredient: %v", err)
	}
	if updatedIngredient.ProductID != nil {
		t.Errorf("ingredient ProductID = %v, want nil", *updatedIngredient.ProductID)
	}
}

// The purge deletes ProductMutationClaim rows for purged products.
func TestPurgeArchivedProductsDeletesMutationClaims(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	user := testutil.CreateTestUser(db, household.ID)

	product := testutil.CreateTestProduct(db, household.ID, user.ID)
	if err := db.Delete(product).Error; err != nil {
		t.Fatalf("soft-delete product: %v", err)
	}
	oldDate := time.Now().AddDate(0, 0, -200)
	if err := db.Model(&database.Product{}).Unscoped().
		Where("id = ?", product.ID).
		Update("deleted_at", oldDate).Error; err != nil {
		t.Fatalf("backdate product: %v", err)
	}

	claim := &database.ProductMutationClaim{
		ProductID:  product.ID,
		MutationID: "test-mutation-id",
	}
	if err := db.Create(claim).Error; err != nil {
		t.Fatalf("create mutation claim: %v", err)
	}

	repo := NewProductRepository(db)
	cutoff := time.Now().AddDate(0, 0, -90)
	purged, err := repo.PurgeArchivedProducts(cutoff)
	if err != nil {
		t.Fatalf("PurgeArchivedProducts() error = %v", err)
	}
	if purged != 1 {
		t.Errorf("purged = %d, want 1", purged)
	}

	// Mutation claim is gone.
	var count int64
	if err := db.Model(&database.ProductMutationClaim{}).
		Where("id = ?", claim.ID).
		Count(&count).Error; err != nil {
		t.Fatalf("count mutation claim: %v", err)
	}
	if count != 0 {
		t.Error("mutation claim was not deleted")
	}
}
