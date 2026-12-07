package database

import (
	"time"

	"gorm.io/gorm"
)

// ShoppingListRecurrence is what a household buys on a rhythm. Every cycle
// writes one shopping list item from it and removes the item of the cycle
// before, so a name never exists twice on the list.
//
// The template never leaves the instance: a sync provider only ever sees the
// item of the current cycle. NextDueAt is a day in the container's zone (see
// util/date.go), and a cycle counts as bought when LastPurchasedAt is later
// than the CreatedAt of the item it wrote.
type ShoppingListRecurrence struct {
	gorm.Model
	HouseholdID uint  `gorm:"index;not null"`
	ProductID   *uint `gorm:"index"`
	// CreatedBy is the member who set the recurrence up. Every cycle's item
	// carries it, so a spawned row never claims a creator of zero.
	CreatedBy       uint       `gorm:"not null;default:0"`
	Name            string     `json:"name"`
	Category        string     `json:"category"`
	CategoryKey     *string    `gorm:"index" json:"categoryKey,omitempty"`
	Quantity        int        `json:"quantity"`
	Notes           string     `json:"notes"`
	Interval        string     `gorm:"not null" json:"interval"`
	LastPurchasedAt *time.Time `json:"lastPurchasedAt,omitempty"`
	// CycleStartedAt is when the item of the current cycle was written. A cycle
	// counts as bought when LastPurchasedAt is not earlier than it, so the
	// decision stays on the recurrence instead of on a row that may be gone.
	CycleStartedAt time.Time
	NextDueAt      time.Time `gorm:"index" json:"nextDueAt"`
	MissedCycles   int       `json:"missedCycles"`
	Paused         bool      `gorm:"default:false" json:"paused"`
}
