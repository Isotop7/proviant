package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apiModel "github.com/Isotop7/proviant/models/api"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/testutil"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
)

func seedRecurrence(t *testing.T, env *handlerTestEnv, item *dbModel.ShoppingListItem, interval string, missed int) *dbModel.ShoppingListRecurrence {
	t.Helper()
	recurrence := &dbModel.ShoppingListRecurrence{
		HouseholdID:    env.Household.ID,
		Name:           item.Name,
		Quantity:       item.Quantity,
		Interval:       interval,
		CycleStartedAt: util.DayStart(time.Now()),
		NextDueAt:      util.NextRecurrenceDate(util.DayStart(time.Now()), interval),
		MissedCycles:   missed,
	}
	if err := env.DB.Create(recurrence).Error; err != nil {
		t.Fatalf("create recurrence: %v", err)
	}
	item.RecurringItemID = &recurrence.ID
	if err := env.DB.Save(item).Error; err != nil {
		t.Fatalf("link item: %v", err)
	}
	return recurrence
}

func seedPlainItem(t *testing.T, env *handlerTestEnv) *dbModel.ShoppingListItem {
	t.Helper()
	item := &dbModel.ShoppingListItem{HouseholdID: env.Household.ID, Name: "Milk", Quantity: 2, CreatedBy: env.User.ID}
	if err := env.DB.Create(item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}
	return item
}

func loadRecurrence(t *testing.T, env *handlerTestEnv, id uint) dbModel.ShoppingListRecurrence {
	t.Helper()
	var recurrence dbModel.ShoppingListRecurrence
	if err := env.DB.First(&recurrence, id).Error; err != nil {
		t.Fatalf("load recurrence: %v", err)
	}
	return recurrence
}

// A create with an interval writes the item and the recurrence that writes its
// next cycles.
func TestCreateShoppingListItemWithARecurrence(t *testing.T) {
	t.Run("marks the item recurring", func(t *testing.T) {
		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{
			"name":               "Milk",
			"quantity":           2,
			"recurrenceInterval": util.RecurrenceIntervalWeekly,
		})

		CreateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body = %s", env.W.Code, env.W.Body.String())
		}
		var item apiModel.ShoppingListItemResponse
		if err := json.Unmarshal(env.W.Body.Bytes(), &item); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if item.RecurringItemID == nil {
			t.Fatal("recurringItemId is nil, want the recurrence of the item")
		}
		if item.RecurrenceInterval != util.RecurrenceIntervalWeekly {
			t.Errorf("recurrenceInterval = %q, want %q", item.RecurrenceInterval, util.RecurrenceIntervalWeekly)
		}

		recurrence := loadRecurrence(t, env, *item.RecurringItemID)
		if recurrence.Name != "Milk" || recurrence.Quantity != 2 {
			t.Errorf("recurrence = %+v, want Milk/2", recurrence)
		}
		if !recurrence.NextDueAt.After(util.DayStart(time.Now())) {
			t.Errorf("nextDueAt = %s, want a day after today", recurrence.NextDueAt)
		}
	})

	t.Run("an unknown interval is refused", func(t *testing.T) {
		env := setupHandlerTest(t)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"name": "Milk", "recurrenceInterval": "daily"})

		CreateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
		var items int64
		env.DB.Model(&dbModel.ShoppingListItem{}).Count(&items)
		if items != 0 {
			t.Errorf("items = %d, want 0", items)
		}
	})
}

// A PATCH marks a plain item recurring, keeps the recurrence in step with the
// item, pauses and resumes it, and stops it with an empty interval.
func TestUpdateShoppingListItemRecurrence(t *testing.T) {
	t.Run("marks a plain item recurring", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": util.RecurrenceIntervalFortnightly})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		var stored dbModel.ShoppingListItem
		if err := env.DB.First(&stored, item.ID).Error; err != nil {
			t.Fatalf("load item: %v", err)
		}
		if stored.RecurringItemID == nil {
			t.Fatal("recurringItemId is nil, want the new recurrence")
		}
		recurrence := loadRecurrence(t, env, *stored.RecurringItemID)
		if recurrence.Interval != util.RecurrenceIntervalFortnightly {
			t.Errorf("interval = %q, want %q", recurrence.Interval, util.RecurrenceIntervalFortnightly)
		}
		if recurrence.Name != "Milk" || recurrence.Quantity != 2 {
			t.Errorf("recurrence = %+v, want the fields of the item", recurrence)
		}
	})

	t.Run("marking an item recurring and pausing it in one request pauses it", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{
			"recurrenceInterval": util.RecurrenceIntervalWeekly,
			"recurrencePaused":   true,
		})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		var stored dbModel.ShoppingListItem
		if err := env.DB.First(&stored, item.ID).Error; err != nil {
			t.Fatalf("load item: %v", err)
		}
		if stored.RecurringItemID == nil {
			t.Fatal("recurringItemId is nil, want the new recurrence")
		}
		if recurrence := loadRecurrence(t, env, *stored.RecurringItemID); !recurrence.Paused {
			t.Error("the new recurrence is active, want paused")
		}
	})

	t.Run("an edit of the item edits the recurrence", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 0)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"name": "Oat Milk", "quantity": 3, "notes": "organic"})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		stored := loadRecurrence(t, env, recurrence.ID)
		if stored.Name != "Oat Milk" || stored.Quantity != 3 || stored.Notes != "organic" {
			t.Errorf("recurrence = %+v, want the edited fields of the item", stored)
		}
	})

	t.Run("an interval change moves the next due date from the last purchase", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 0)
		purchasedAt := util.DayStart(time.Now()).AddDate(0, 0, -3)
		recurrence.LastPurchasedAt = &purchasedAt
		if err := env.DB.Save(&recurrence).Error; err != nil {
			t.Fatalf("save recurrence: %v", err)
		}
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": util.RecurrenceIntervalMonthly})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		stored := loadRecurrence(t, env, recurrence.ID)
		want := util.NextRecurrenceDate(purchasedAt, util.RecurrenceIntervalMonthly)
		if !stored.NextDueAt.Equal(want) {
			t.Errorf("nextDueAt = %s, want %s", stored.NextDueAt, want)
		}
	})

	t.Run("an interval change neither resumes nor clears the misses", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 2)
		if err := env.DB.Model(&dbModel.ShoppingListRecurrence{}).Where("id = ?", recurrence.ID).Update("paused", true).Error; err != nil {
			t.Fatalf("pause recurrence: %v", err)
		}
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": util.RecurrenceIntervalMonthly})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		stored := loadRecurrence(t, env, recurrence.ID)
		if !stored.Paused {
			t.Error("the recurrence resumed on an interval change, want it paused")
		}
		if stored.MissedCycles != 2 {
			t.Errorf("missedCycles = %d, want 2", stored.MissedCycles)
		}
	})

	t.Run("an empty interval stops the recurrence", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 0)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": ""})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		var recurrences int64
		env.DB.Model(&dbModel.ShoppingListRecurrence{}).Where("id = ?", recurrence.ID).Count(&recurrences)
		if recurrences != 0 {
			t.Errorf("recurrences = %d, want 0", recurrences)
		}
		var stored dbModel.ShoppingListItem
		if err := env.DB.First(&stored, item.ID).Error; err != nil {
			t.Fatalf("load item: %v", err)
		}
		if stored.RecurringItemID != nil {
			t.Errorf("recurringItemId = %v, want nil", stored.RecurringItemID)
		}
	})

	t.Run("pausing and resuming", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 2)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrencePaused": true})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		if stored := loadRecurrence(t, env, recurrence.ID); !stored.Paused {
			t.Error("the recurrence is not paused")
		}

		env.W = httptest.NewRecorder()
		env.Ctx.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/shopping-list/"+itoa(item.ID), nil)
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrencePaused": false})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
		}
		stored := loadRecurrence(t, env, recurrence.ID)
		if stored.Paused {
			t.Error("the recurrence is paused, want resumed")
		}
		if stored.MissedCycles != 0 {
			t.Errorf("missedCycles = %d, want 0 after resuming", stored.MissedCycles)
		}
	})

	t.Run("pausing an item that does not recur is refused", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrencePaused": true})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
	})

	t.Run("stopping and pausing in one request is refused", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 0)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": "", "recurrencePaused": true})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
		var recurrences int64
		env.DB.Model(&dbModel.ShoppingListRecurrence{}).Where("id = ?", recurrence.ID).Count(&recurrences)
		if recurrences != 1 {
			t.Errorf("recurrences = %d, want the recurrence untouched", recurrences)
		}
	})

	t.Run("an unknown interval is refused", func(t *testing.T) {
		env := setupHandlerTest(t)
		item := seedPlainItem(t, env)
		env.Ctx.Params = []gin.Param{{Key: "id", Value: itoa(item.ID)}}
		testutil.CreateTestRequest(env.Ctx, map[string]any{"recurrenceInterval": "daily"})

		UpdateShoppingListItem(env.Ctx, env.AppCtx)

		if env.W.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", env.W.Code)
		}
	})
}

// Reading the list writes the cycle of a recurrence that has come due.
func TestListShoppingListItemsWritesDueRecurrences(t *testing.T) {
	env := setupHandlerTest(t)
	item := seedPlainItem(t, env)
	recurrence := seedRecurrence(t, env, item, util.RecurrenceIntervalWeekly, 0)
	if err := env.DB.Model(&dbModel.ShoppingListRecurrence{}).Where("id = ?", recurrence.ID).
		Update("next_due_at", util.DayStart(time.Now())).Error; err != nil {
		t.Fatalf("make the recurrence due: %v", err)
	}
	env.Ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/shopping-list", nil)

	ListShoppingListItems(env.Ctx, env.AppCtx)

	if env.W.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", env.W.Code, env.W.Body.String())
	}
	var items []apiModel.ShoppingListItemResponse
	if err := json.Unmarshal(env.W.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if items[0].ID == item.ID {
		t.Error("the item of the cycle that ended is still on the list")
	}
	if items[0].RecurrenceInterval != util.RecurrenceIntervalWeekly {
		t.Errorf("recurrenceInterval = %q, want %q", items[0].RecurrenceInterval, util.RecurrenceIntervalWeekly)
	}
}
