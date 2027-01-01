package database

import (
	"time"

	"github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/models/authentication"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PantryShareTokenRepositoryInterface interface {
	GetByToken(token string) (authentication.PantryShareToken, error)
	GetByID(id uint, userID uint) (authentication.PantryShareToken, error)
	Create(pst *authentication.PantryShareToken) error
	CreateWithLimitCheck(pst *authentication.PantryShareToken, maxLinks int) error
	Update(pst *authentication.PantryShareToken) error
	RotateToken(id uint, userID uint, oldToken string, newToken string, newExpiry time.Time) (bool, error)
	DeleteByID(id uint, userID uint) error
	ListByUserID(userID uint) ([]authentication.PantryShareToken, error)
	ListByHouseholdID(householdID uint) ([]authentication.PantryShareToken, error)
	CountByHouseholdID(householdID uint) (int64, error)
	DeleteByUserID(userID uint) error
	DeleteByStorageLocationID(storageLocationID uint) error
}

var _ PantryShareTokenRepositoryInterface = (*PantryShareTokenRepository)(nil)

type PantryShareTokenRepository struct {
	DB *gorm.DB
}

func NewPantryShareTokenRepository(db *gorm.DB) *PantryShareTokenRepository {
	return &PantryShareTokenRepository{DB: db}
}

func (r *PantryShareTokenRepository) GetByToken(token string) (authentication.PantryShareToken, error) {
	var pst authentication.PantryShareToken
	err := r.DB.Where("token = ?", token).First(&pst).Error
	if err != nil {
		return pst, err
	}
	if pst.ExpiresAt.Before(time.Now()) {
		return pst, errors.ErrPantryShareTokenExpired
	}
	return pst, nil
}

func (r *PantryShareTokenRepository) GetByID(id uint, userID uint) (authentication.PantryShareToken, error) {
	var pst authentication.PantryShareToken
	err := r.DB.Where("id = ? AND user_id = ?", id, userID).First(&pst).Error
	return pst, err
}

func (r *PantryShareTokenRepository) Create(pst *authentication.PantryShareToken) error {
	return r.DB.Create(pst).Error
}

// CreateWithLimitCheck atomically checks the household's active link count and
// creates the token only when below maxLinks. On MariaDB the household row is
// locked first (SELECT ... FOR UPDATE) so concurrent creates serialize per
// household — a plain Count inside the transaction is a non-locking consistent
// read under InnoDB REPEATABLE READ and would let two concurrent creates both
// pass. SQLite strips locking clauses but serializes writers at the database
// level, so a concurrent create fails with SQLITE_BUSY rather than racing.
func (r *PantryShareTokenRepository) CreateWithLimitCheck(pst *authentication.PantryShareToken, maxLinks int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var household dbModel.Household
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&household, pst.HouseholdID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&authentication.PantryShareToken{}).
			Where(util.QueryHouseholdId, pst.HouseholdID).
			Where("expires_at > ?", time.Now()).
			Count(&count).Error; err != nil {
			return err
		}
		if int(count) >= maxLinks {
			return errors.ErrPantryShareLimitReached
		}
		return tx.Create(pst).Error
	})
}

func (r *PantryShareTokenRepository) Update(pst *authentication.PantryShareToken) error {
	return r.DB.Save(pst).Error
}

// RotateToken atomically replaces the token only if the current token still
// matches oldToken. Returns false when the row was concurrently modified —
// the caller should treat that as a conflict rather than silently overwriting
// a token another request just rotated.
func (r *PantryShareTokenRepository) RotateToken(id uint, userID uint, oldToken string, newToken string, newExpiry time.Time) (bool, error) {
	result := r.DB.Model(&authentication.PantryShareToken{}).
		Where("id = ? AND user_id = ? AND token = ?", id, userID, oldToken).
		Updates(map[string]any{"token": newToken, "expires_at": newExpiry})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (r *PantryShareTokenRepository) DeleteByID(id uint, userID uint) error {
	return r.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&authentication.PantryShareToken{}).Error
}

func (r *PantryShareTokenRepository) ListByUserID(userID uint) ([]authentication.PantryShareToken, error) {
	var tokens []authentication.PantryShareToken
	err := r.DB.Where(util.QueryUserId, userID).
		Where("expires_at > ?", time.Now()).
		Order("created_at DESC").
		Find(&tokens).Error
	return tokens, err
}

func (r *PantryShareTokenRepository) ListByHouseholdID(householdID uint) ([]authentication.PantryShareToken, error) {
	var tokens []authentication.PantryShareToken
	err := r.DB.Where(util.QueryHouseholdId, householdID).Order("created_at DESC").Find(&tokens).Error
	return tokens, err
}

func (r *PantryShareTokenRepository) CountByHouseholdID(householdID uint) (int64, error) {
	var count int64
	err := r.DB.Model(&authentication.PantryShareToken{}).
		Where(util.QueryHouseholdId, householdID).
		Where("expires_at > ?", time.Now()).
		Count(&count).Error
	return count, err
}

func (r *PantryShareTokenRepository) DeleteByUserID(userID uint) error {
	return r.DB.Where(util.QueryUserId, userID).Delete(&authentication.PantryShareToken{}).Error
}

func (r *PantryShareTokenRepository) DeleteByStorageLocationID(storageLocationID uint) error {
	return r.DB.Where("storage_location_id = ?", storageLocationID).Delete(&authentication.PantryShareToken{}).Error
}
