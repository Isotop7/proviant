package api

import "time"

type CreatePantryShareTokenRequest struct {
	Name              string `json:"name" binding:"required,max=255"`
	StorageLocationID *uint  `json:"storageLocationId"`
	ExpiresInDays     *int   `json:"expiresInDays"`
}

type PantryShareTokenResponse struct {
	ID                uint      `json:"id"`
	Name              string    `json:"name"`
	StorageLocationID *uint     `json:"storageLocationId"`
	StorageLocation   string    `json:"storageLocation"`
	ExpiresAt         time.Time `json:"expiresAt"`
	CreatedAt         time.Time `json:"createdAt"`
}

type CreatePantryShareTokenResponse struct {
	Token     string    `json:"token"`
	URL       string    `json:"url"`
	Name      string    `json:"name"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type PantryShareViewProduct struct {
	ProductName     string  `json:"productName"`
	Quantity        int     `json:"quantity"`
	PackSize        string  `json:"packSize"`
	ExpireAt        *string `json:"expireAt"`
	StorageLocation string  `json:"storageLocation"`
}

type PantryShareViewResponse struct {
	HouseholdName string                   `json:"householdName"`
	ScopeName     string                   `json:"scopeName"`
	Products      []PantryShareViewProduct `json:"products"`
}
