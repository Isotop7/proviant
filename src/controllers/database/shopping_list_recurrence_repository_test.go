package database

import (
	"testing"
	"time"

	"github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/testutil"
	"github.com/Isotop7/proviant/util"

	"gorm.io/gorm"
)

func newRecurrence(t *testing.T, db *gorm.DB, householdID uint, due time.Time, missed int) *database.ShoppingListRecurrence {
	t.Helper()
	recurrence := &database.ShoppingListRecurrence{
		HouseholdID:    householdID,
		Name:           "Milk",
		Quantity:       2,
		Interval:       util.RecurrenceIntervalWeekly,
		CycleStartedAt: util.DayStart(time.Now()),
		NextDueAt:      due,
		MissedCycles:   missed,
	}
	if err := db.Create(recurrence).Error; err != nil {
		t.Fatalf("create recurrence: %v", err)
	}
	return recurrence
}

func newCycleItem(t *testing.T, db *gorm.DB, recurrence *database.ShoppingListRecurrence) *database.ShoppingListItem {
	t.Helper()
	item := &database.ShoppingListItem{
		HouseholdID:     recurrence.HouseholdID,
		RecurringItemID: &recurrence.ID,
		Name:            recurrence.Name,
		Quantity:        recurrence.Quantity,
	}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}
	return item
}

func loadRecurrence(t *testing.T, db *gorm.DB, id uint) database.ShoppingListRecurrence {
	t.Helper()
	var stored database.ShoppingListRecurrence
	if err := db.First(&stored, id).Error; err != nil {
		t.Fatalf("load recurrence: %v", err)
	}
	return stored
}

func listItems(t *testing.T, db *gorm.DB, householdID uint) []database.ShoppingListItem {
	t.Helper()
	var items []database.ShoppingListItem
	if err := db.Where("household_id = ?", householdID).Find(&items).Error; err != nil {
		t.Fatalf("list items: %v", err)
	}
	return items
}

// A due recurrence writes the item of its next cycle and removes the item of
// the cycle that ended, so a name never exists twice on the list.
func TestMaterializeDueReplacesTheItemOfTheCycleThatEnded(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	old := newCycleItem(t, db, recurrence)

	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawned != 1 {
		t.Fatalf("spawned = %d, want 1", spawned)
	}

	items := listItems(t, db, household.ID)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1 (the cycle that ended is gone)", len(items))
	}
	if items[0].ID == old.ID {
		t.Error("the item of the cycle that ended is still on the list")
	}
	if items[0].RecurringItemID == nil || *items[0].RecurringItemID != recurrence.ID {
		t.Errorf("recurringItemId = %v, want %d", items[0].RecurringItemID, recurrence.ID)
	}
	if items[0].Checked {
		t.Error("the new cycle is checked, want unchecked")
	}

	stored := loadRecurrence(t, db, recurrence.ID)
	if !stored.NextDueAt.After(util.DayStart(now)) {
		t.Errorf("nextDueAt = %s, want a day after today", stored.NextDueAt)
	}
}

// A cycle that came due without a purchase is a missed cycle, however the item
// of that cycle was left behind.
func TestMaterializeDueCountsAMissedCycle(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	newCycleItem(t, db, recurrence)

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}

	if stored := loadRecurrence(t, db, recurrence.ID); stored.MissedCycles != 1 {
		t.Errorf("missedCycles = %d, want 1", stored.MissedCycles)
	}
}

// A cycle the household bought is not a missed cycle: the purchase is not
// earlier than the start of the cycle.
func TestMaterializeDueCountsNoMissWhenTheCycleWasBought(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	newCycleItem(t, db, recurrence)
	purchasedAt := recurrence.CycleStartedAt.Add(time.Minute)
	recurrence.LastPurchasedAt = &purchasedAt
	if err := db.Save(recurrence).Error; err != nil {
		t.Fatalf("save recurrence: %v", err)
	}

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}

	if stored := loadRecurrence(t, db, recurrence.ID); stored.MissedCycles != 0 {
		t.Errorf("missedCycles = %d, want 0", stored.MissedCycles)
	}
}

// Whether a cycle was bought is decided on the recurrence, so a household that
// bought the item and then deleted the row has still bought the cycle.
func TestMaterializeDueCountsNoMissWhenTheBoughtRowIsGone(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	item := newCycleItem(t, db, recurrence)
	purchasedAt := recurrence.CycleStartedAt.Add(time.Minute)
	recurrence.LastPurchasedAt = &purchasedAt
	if err := db.Save(recurrence).Error; err != nil {
		t.Fatalf("save recurrence: %v", err)
	}
	if err := db.Delete(item).Error; err != nil {
		t.Fatalf("delete item: %v", err)
	}

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}

	if stored := loadRecurrence(t, db, recurrence.ID); stored.MissedCycles != 0 {
		t.Errorf("missedCycles = %d, want 0 (the cycle was bought)", stored.MissedCycles)
	}
}

// A purchase of an earlier cycle is not a purchase of the current one.
func TestMaterializeDueCountsAMissWhenThePurchasePredatesTheCycle(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	newCycleItem(t, db, recurrence)
	purchasedAt := recurrence.CycleStartedAt.Add(-time.Minute)
	recurrence.LastPurchasedAt = &purchasedAt
	if err := db.Save(recurrence).Error; err != nil {
		t.Fatalf("save recurrence: %v", err)
	}

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}

	if stored := loadRecurrence(t, db, recurrence.ID); stored.MissedCycles != 1 {
		t.Errorf("missedCycles = %d, want 1", stored.MissedCycles)
	}
}

// Every item of the cycle that ended goes, so a name never exists twice on the
// list even when a cycle somehow wrote two rows.
func TestMaterializeDueRemovesEveryItemOfTheCycleThatEnded(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	first := newCycleItem(t, db, recurrence)
	second := newCycleItem(t, db, recurrence)

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}

	items := listItems(t, db, household.ID)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if items[0].ID == first.ID || items[0].ID == second.ID {
		t.Error("an item of the cycle that ended is still on the list")
	}
}

// The third missed cycle still reaches the list, and the recurrence pauses
// afterwards instead of writing a fourth one.
func TestMaterializeDuePausesAfterTheThirdMiss(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), util.RecurrenceMissLimit-1)
	newCycleItem(t, db, recurrence)

	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawned != 1 {
		t.Fatalf("spawned = %d, want 1", spawned)
	}

	stored := loadRecurrence(t, db, recurrence.ID)
	if !stored.Paused {
		t.Error("the recurrence is not paused after the third missed cycle")
	}
	if stored.MissedCycles != util.RecurrenceMissLimit {
		t.Errorf("missedCycles = %d, want %d", stored.MissedCycles, util.RecurrenceMissLimit)
	}

	spawnedAgain, err := repo.MaterializeDue(household.ID, now.AddDate(0, 0, 14))
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawnedAgain != 0 {
		t.Errorf("spawned = %d, want 0 while paused", spawnedAgain)
	}
	if items := listItems(t, db, household.ID); len(items) != 1 {
		t.Errorf("items = %d, want 1 (a paused recurrence writes nothing)", len(items))
	}
}

// An instance that was off for weeks catches up in one step: one cycle, one
// miss, and a due date in the future.
func TestMaterializeDueCatchesUpInOneStep(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now).AddDate(0, 0, -21), 0)
	newCycleItem(t, db, recurrence)

	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawned != 1 {
		t.Fatalf("spawned = %d, want 1", spawned)
	}

	stored := loadRecurrence(t, db, recurrence.ID)
	if !stored.NextDueAt.After(util.DayStart(now)) {
		t.Errorf("nextDueAt = %s, want a day after today", stored.NextDueAt)
	}
	if stored.MissedCycles != 1 {
		t.Errorf("missedCycles = %d, want 1 (downtime is not three misses)", stored.MissedCycles)
	}
}

// Two reads of the list at the same time write one cycle: the second pass
// finds the due date already moved.
func TestMaterializeDueWritesOneCycleForTwoPasses(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now), 0)
	newCycleItem(t, db, recurrence)

	if _, err := repo.MaterializeDue(household.ID, now); err != nil {
		t.Fatalf("first MaterializeDue() error = %v", err)
	}
	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("second MaterializeDue() error = %v", err)
	}
	if spawned != 0 {
		t.Errorf("spawned = %d, want 0 on the second pass", spawned)
	}
	if items := listItems(t, db, household.ID); len(items) != 1 {
		t.Errorf("items = %d, want 1", len(items))
	}
}

// A recurrence belongs to its household: the pass of another household leaves
// it and its item alone.
func TestMaterializeDueLeavesAnotherHouseholdAlone(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	other := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, other.ID, util.DayStart(now), 0)
	item := newCycleItem(t, db, recurrence)

	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawned != 0 {
		t.Fatalf("spawned = %d, want 0", spawned)
	}

	items := listItems(t, db, other.ID)
	if len(items) != 1 || items[0].ID != item.ID {
		t.Errorf("items = %+v, want the untouched item %d", items, item.ID)
	}
	if stored := loadRecurrence(t, db, recurrence.ID); stored.MissedCycles != 0 {
		t.Errorf("missedCycles = %d, want 0", stored.MissedCycles)
	}
}

// A recurrence that is not due yet writes nothing.
func TestMaterializeDueLeavesARecurrenceThatIsNotDue(t *testing.T) {
	db := testutil.SetupTestDB(t)
	household := testutil.CreateTestHousehold(db, 0)
	repo := NewShoppingListRecurrenceRepository(db)

	now := time.Now()
	recurrence := newRecurrence(t, db, household.ID, util.DayStart(now).AddDate(0, 0, 7), 0)
	item := newCycleItem(t, db, recurrence)

	spawned, err := repo.MaterializeDue(household.ID, now)
	if err != nil {
		t.Fatalf("MaterializeDue() error = %v", err)
	}
	if spawned != 0 {
		t.Fatalf("spawned = %d, want 0", spawned)
	}
	if items := listItems(t, db, household.ID); len(items) != 1 || items[0].ID != item.ID {
		t.Errorf("items = %+v, want the untouched item %d", items, item.ID)
	}
}
