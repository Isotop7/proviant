package authentication

import (
	"time"

	"gorm.io/gorm"
)

// PantryShareToken is a revocable, expiring token that grants read-only access
// to a scoped slice of a household's pantry via a public share link. The scope
// is a single storage location (nil means all locations). Only non-private
// products are ever visible through a share token.
type PantryShareToken struct {
	gorm.Model
	UserID            uint      `gorm:"index, not null"`
	HouseholdID       uint      `gorm:"index, not null"`
	Token             string    `gorm:"uniqueIndex, not null"`
	Name              string    `gorm:"not null"`
	StorageLocationID *uint     `gorm:"index"`
	ExpiresAt         time.Time `gorm:"index, not null"`
}
