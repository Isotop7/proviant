package database

import (
	"time"

	"github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/util"

	"gorm.io/gorm"
)

// ShoppingListRecurrenceRepository is the household's view of what it buys on
// a rhythm: the templates the list is written from, and the pass that turns a
// due template into the item of its next cycle.
type ShoppingListRecurrenceRepository interface {
	Create(recurrence *database.ShoppingListRecurrence) error
	CreateWithItem(recurrence *database.ShoppingListRecurrence, item *database.ShoppingListItem) error
	SaveItemWithRecurrence(item *database.ShoppingListItem, recurrence *database.ShoppingListRecurrence, stop bool) error
	GetByID(id, householdID uint) (*database.ShoppingListRecurrence, error)
	ListByHousehold(householdID uint) ([]database.ShoppingListRecurrence, error)
	MaterializeDue(householdID uint, now time.Time) (int, error)
}

var _ ShoppingListRecurrenceRepository = (*ShoppingListRecurrenceRepositoryImpl)(nil)

type ShoppingListRecurrenceRepositoryImpl struct {
	DB *gorm.DB
}

func NewShoppingListRecurrenceRepository(db *gorm.DB) *ShoppingListRecurrenceRepositoryImpl {
	return &ShoppingListRecurrenceRepositoryImpl{DB: db}
}

func (r *ShoppingListRecurrenceRepositoryImpl) Create(recurrence *database.ShoppingListRecurrence) error {
	return r.DB.Create(recurrence).Error
}

// CreateWithItem writes a recurrence and the item of its first cycle together:
// a template without an item would come due before anything is on the list.
func (r *ShoppingListRecurrenceRepositoryImpl) CreateWithItem(recurrence *database.ShoppingListRecurrence, item *database.ShoppingListItem) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(recurrence).Error; err != nil {
			return err
		}
		item.RecurringItemID = &recurrence.ID
		return tx.Create(item).Error
	})
}

// SaveItemWithRecurrence writes the item and the recurrence it belongs to in
// one transaction: the row and the template that writes its next cycles must
// not disagree.
//
// A recurrence without an id is created and linked to the item, a recurrence
// with an id is saved, and with stop set the recurrence is deleted and the item
// is unlinked instead. A nil recurrence only writes the item.
//
// Both writes carry the columns this path owns: a purchase that lands between
// the read and the write keeps its own product link and stamp, and a row that
// was deleted in the meantime is answered as gone instead of being written back.
func (r *ShoppingListRecurrenceRepositoryImpl) SaveItemWithRecurrence(item *database.ShoppingListItem, recurrence *database.ShoppingListRecurrence, stop bool) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		switch {
		case stop:
			if recurrence != nil {
				if err := tx.Where("id = ? AND household_id = ?", recurrence.ID, recurrence.HouseholdID).
					Delete(&database.ShoppingListRecurrence{}).Error; err != nil {
					return err
				}
			}
			item.RecurringItemID = nil
		case recurrence != nil && recurrence.ID == 0:
			if err := tx.Create(recurrence).Error; err != nil {
				return err
			}
			item.RecurringItemID = &recurrence.ID
		case recurrence != nil:
			result := tx.Model(&database.ShoppingListRecurrence{}).
				Where("id = ? AND household_id = ?", recurrence.ID, recurrence.HouseholdID).
				Updates(map[string]any{
					"name":          recurrence.Name,
					"category":      recurrence.Category,
					"category_key":  recurrence.CategoryKey,
					"quantity":      recurrence.Quantity,
					"notes":         recurrence.Notes,
					"interval":      recurrence.Interval,
					"next_due_at":   recurrence.NextDueAt,
					"missed_cycles": recurrence.MissedCycles,
					"paused":        recurrence.Paused,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				exists, err := recurrenceExists(tx, recurrence.ID, recurrence.HouseholdID)
				if err != nil {
					return err
				}
				if !exists {
					return errors.ErrShoppingListRecurrenceNotFound
				}
			}
		}

		itemResult := tx.Model(&database.ShoppingListItem{}).
			Where("id = ? AND household_id = ?", item.ID, item.HouseholdID).
			Updates(map[string]any{
				"name":              item.Name,
				"category":          item.Category,
				"category_key":      item.CategoryKey,
				"quantity":          item.Quantity,
				"checked":           item.Checked,
				"notes":             item.Notes,
				"recurring_item_id": item.RecurringItemID,
			})
		if itemResult.Error != nil {
			return itemResult.Error
		}
		if itemResult.RowsAffected == 0 {
			exists, err := itemExists(tx, item.ID, item.HouseholdID)
			if err != nil {
				return err
			}
			if !exists {
				return errors.ErrShoppingListItemNotFound
			}
		}
		return nil
	})
}

func (r *ShoppingListRecurrenceRepositoryImpl) GetByID(id, householdID uint) (*database.ShoppingListRecurrence, error) {
	var recurrence database.ShoppingListRecurrence
	if err := r.DB.Where("id = ? AND household_id = ?", id, householdID).First(&recurrence).Error; err != nil {
		return nil, err
	}
	return &recurrence, nil
}

func (r *ShoppingListRecurrenceRepositoryImpl) ListByHousehold(householdID uint) ([]database.ShoppingListRecurrence, error) {
	var recurrences []database.ShoppingListRecurrence
	if err := r.DB.Where("household_id = ?", householdID).Order("name ASC").Find(&recurrences).Error; err != nil {
		return nil, err
	}
	return recurrences, nil
}

// MaterializeDue writes the item of the next cycle for every recurrence of the
// household that has come due, and removes the item of the cycle that ended. It
// returns how many cycles were written.
//
// The pass is a write, so it is called by the two paths a human reads the list
// through and never by the sync worker: a cycle nobody has seen yet must not
// reach a provider. A recurrence that fails is left for the next read; the
// first failure is returned so the caller can log it.
func (r *ShoppingListRecurrenceRepositoryImpl) MaterializeDue(householdID uint, now time.Time) (int, error) {
	today := util.DayStart(now)

	var due []database.ShoppingListRecurrence
	if err := r.DB.
		Where("household_id = ? AND paused = ? AND next_due_at <= ?", householdID, false, today).
		Find(&due).Error; err != nil {
		return 0, err
	}

	var spawned int
	var firstErr error
	for i := range due {
		wrote, err := r.materialize(&due[i], today)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if wrote {
			spawned++
		}
	}
	return spawned, firstErr
}

// materialize writes one cycle. The cycle counts as bought when the last
// purchase is not earlier than the start of the cycle; anything else — never
// touched, checked off, or deleted — is a missed cycle.
func (r *ShoppingListRecurrenceRepositoryImpl) materialize(recurrence *database.ShoppingListRecurrence, today time.Time) (bool, error) {
	wrote := false
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		bought := recurrence.LastPurchasedAt != nil && !recurrence.LastPurchasedAt.Before(recurrence.CycleStartedAt)

		missed := recurrence.MissedCycles
		if !bought {
			missed++
		}

		// The conditional update is the guard against two reads writing the
		// same cycle: only the pass that still sees the old due date advances
		// it, and the other one writes nothing.
		result := tx.Model(&database.ShoppingListRecurrence{}).
			Where("id = ? AND household_id = ? AND paused = ? AND next_due_at <= ?", recurrence.ID, recurrence.HouseholdID, false, today).
			Updates(map[string]any{
				"next_due_at":      util.AdvanceRecurrencePast(recurrence.NextDueAt, today, recurrence.Interval),
				"cycle_started_at": today,
				"missed_cycles":    missed,
				"paused":           missed >= util.RecurrenceMissLimit,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}

		// Every item of the cycle that ended goes before the new one is
		// written: two items of the same name on the list collide in a provider
		// that identifies an item by its name.
		if err := tx.Where("household_id = ? AND recurring_item_id = ?", recurrence.HouseholdID, recurrence.ID).
			Delete(&database.ShoppingListItem{}).Error; err != nil {
			return err
		}

		next := &database.ShoppingListItem{
			HouseholdID:     recurrence.HouseholdID,
			ProductID:       recurrence.ProductID,
			RecurringItemID: &recurrence.ID,
			Name:            recurrence.Name,
			Category:        recurrence.Category,
			CategoryKey:     recurrence.CategoryKey,
			Quantity:        max(1, recurrence.Quantity),
			Notes:           recurrence.Notes,
			CreatedBy:       recurrence.CreatedBy,
		}
		if err := tx.Create(next).Error; err != nil {
			return err
		}
		wrote = true
		return nil
	})
	return wrote, err
}

// ApplyPurchaseToRecurrence resets the cycle of the recurrence a purchased
// item belongs to. It runs inside the purchase transaction: a purchase that
// did not reset the cycle, and a cycle reset without the purchase, would both
// be wrong.
//
// The recurrence adopts the product the purchase landed in: the link exists for
// the auto list, and the household has just shown what it buys.
func ApplyPurchaseToRecurrence(tx *gorm.DB, item *database.ShoppingListItem, at time.Time, productID uint) error {
	if item.RecurringItemID == nil {
		return nil
	}

	var recurrence database.ShoppingListRecurrence
	if err := tx.Where("id = ? AND household_id = ?", *item.RecurringItemID, item.HouseholdID).First(&recurrence).Error; err != nil {
		// A recurrence that was stopped while its item was on the list has no
		// cycle left to reset.
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}

	return tx.Model(&database.ShoppingListRecurrence{}).
		Where("id = ? AND household_id = ?", recurrence.ID, recurrence.HouseholdID).
		Updates(map[string]any{
			"product_id":        productID,
			"last_purchased_at": at,
			"next_due_at":       util.NextRecurrenceDate(util.DayStart(at), recurrence.Interval),
			"missed_cycles":     0,
			"paused":            false,
		}).Error
}
