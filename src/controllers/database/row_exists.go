package database

import (
	"github.com/Isotop7/proviant/models/database"

	"gorm.io/gorm"
)

// itemExists reports whether the household still owns the shopping list item.
//
// MySQL counts the rows an UPDATE changed and SQLite counts the rows it
// matched, so a write that changes nothing reports zero affected rows on one
// engine and one on the other. A caller that reads zero as "the row is gone"
// answers a valid no-op write as a missing row.
func itemExists(tx *gorm.DB, id, householdID uint) (bool, error) {
	var count int64
	if err := tx.Model(&database.ShoppingListItem{}).
		Where("id = ? AND household_id = ?", id, householdID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// recurrenceExists reports whether the household still owns the recurrence. A
// recurrence that was stopped while its item was on the list is gone here, so a
// write that finds no row must not create it again.
func recurrenceExists(tx *gorm.DB, id, householdID uint) (bool, error) {
	var count int64
	if err := tx.Model(&database.ShoppingListRecurrence{}).
		Where("id = ? AND household_id = ?", id, householdID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// productExists reports whether the household still owns the product. An
// archived product counts as gone, which is what a purchase into it means.
func productExists(tx *gorm.DB, id, householdID uint) (bool, error) {
	var count int64
	if err := tx.Model(&database.Product{}).
		Where("id = ? AND household_id = ?", id, householdID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
