package mocks

import (
	"time"

	"github.com/Isotop7/proviant/controllers/database"
	"github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/models"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/models/authentication"
	dbModel "github.com/Isotop7/proviant/models/database"

	"gorm.io/gorm"
)

// MockProductRepository is a configurable in-memory stub for the product
// repository interfaces. One type satisfies all of them, so a test picks the
// domain it drives by handing the mock to that domain's field.
type MockProductRepository struct {
	Products      []dbModel.Product
	Product       dbModel.Product
	OFFCache      dbModel.OpenFoodFactsCache
	StatsMonthly  []apiModel.StatsMonthlyCount
	ExpiringProds []apiModel.StatsExpiringProduct
	UseFirstProds []apiModel.StatsUseFirstProduct
	FrequentProds []apiModel.FrequentProduct
	BoolResult    bool
	IntResult     int
	MapResult     map[string]int
	Err           error

	// SyncIDProduct is what GetProductBySyncID resolves to; nil means the sync
	// id is unknown, which is the case every create path hits first.
	SyncIDProduct *dbModel.Product
	// DuplicateProduct is what FindDuplicateProduct resolves to; nil means the
	// draft duplicates nothing, which is the case every create path hits.
	DuplicateProduct *dbModel.Product
	// SyncIDLookups counts GetProductBySyncID calls, so a test can assert a
	// path spent the lookup only when a lost race could explain it.
	SyncIDLookups int
	// CreateErr overrides Err for CreateProduct only, so a test can make the
	// sync id lookup miss while the insert fails.
	CreateErr error
	// DuplicateErr overrides Err for FindDuplicateProduct only, so a failing
	// duplicate lookup does not make every other read fail too.
	DuplicateErr error
	// MutationDeltas records the clientMutationID of every UpdateProductQuantity
	// call, so a test can assert the handler forwarded the idempotency token.
	MutationDeltas []*string

	// ExpiryCounts overrides the pair GetActiveExpiryCounts returns; nil
	// derives them from Products via the same rule the real repository uses,
	// so a mock seeded with Products needs no explicit count.
	ExpiryCounts *[2]int

	// ConsumePartialFullyConsumed overrides the fullyConsumed result of
	// ConsumeProductPartial; nil keeps the default of true on success.
	ConsumePartialFullyConsumed *bool
	// ConsumePartialErr overrides the error returned by ConsumeProductPartial,
	// independent of Err (which GetProductByID also returns); nil falls back
	// to Err.
	ConsumePartialErr         error
	WastePartialErr           error
	WastePartialFullyConsumed *bool
	PartialApplied            *bool
	ConsumePartialMutationIDs []*string
	WastePartialMutationIDs   []*string
	ConsumePartialQuantities  []int
	WastePartialQuantities    []int
	// WastePartialCauses records the cause of every recorded waste.
	WastePartialCauses []string
}

func (m *MockProductRepository) GetUserProductsBulk(userID uint, limit int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserProductsBulkSorted(userID uint, limit, offset int, sortValue, orderValue string) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserProductsByIDs(userID uint, ids []uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserArchivedProductsBulk(userID uint, limit, offset int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetActiveProductProjections(userID, locationID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetArchivedProductProjections(userID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserArchivedProductsByIDs(userID uint, ids []uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserProductsBulkByBarcode(userID uint, barcode int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserProductsBulkByBarcodes(userID uint, barcodes []string) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) FindDuplicateProduct(userID uint, draft *dbModel.Product) (dbModel.Product, bool, error) {
	if m.DuplicateErr != nil {
		return dbModel.Product{}, false, m.DuplicateErr
	}
	if m.DuplicateProduct == nil {
		return dbModel.Product{}, false, nil
	}
	return *m.DuplicateProduct, true, nil
}
func (m *MockProductRepository) GetProductByID(productID, userID uint) (dbModel.Product, error) {
	return m.Product, m.Err
}
func (m *MockProductRepository) GetProductIdentity(productID, userID uint) (dbModel.Product, error) {
	return m.Product, m.Err
}
func (m *MockProductRepository) GetArchivedProductByID(productID, userID uint) (dbModel.Product, error) {
	return m.Product, m.Err
}
func (m *MockProductRepository) SearchProducts(queryParam database.SearchParameterEnum, queryValue, sortValue, orderValue string, userID uint, limit, offset int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) CountSearchProducts(queryParam database.SearchParameterEnum, queryValue string, userID uint) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) SearchProductProjections(queryParam database.SearchParameterEnum, queryValue, sortValue, orderValue string, userID, locationID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) CreateProduct(userID uint, product *dbModel.Product) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	return m.Err
}
func (m *MockProductRepository) GetProductBySyncID(userID uint, clientSyncID string) (dbModel.Product, error) {
	m.SyncIDLookups++
	if m.Err != nil {
		return dbModel.Product{}, m.Err
	}
	// A miss is the overwhelmingly common case, so it is the default. Returning
	// a zero-valued product with a nil error would make every handler test that
	// carries a clientSyncId report an idempotent replay of product 0.
	if m.SyncIDProduct == nil {
		return dbModel.Product{}, gorm.ErrRecordNotFound
	}
	return *m.SyncIDProduct, nil
}
func (m *MockProductRepository) CreateProductsBulk(userID uint, rows []database.ImportedProduct) ([]string, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return nil, nil
}
func (m *MockProductRepository) UpdateProduct(productID uint, userID uint, product *dbModel.ProductDTOPatch) error {
	return m.Err
}
func (m *MockProductRepository) UpdateProductQuantity(productID uint, userID uint, delta int, mutationID *string) (bool, bool, error) {
	m.MutationDeltas = append(m.MutationDeltas, mutationID)
	return m.BoolResult, true, m.Err
}
func (m *MockProductRepository) ListProductsWithoutPackSize(afterID uint, limit int) ([]dbModel.Product, error) {
	return nil, m.Err
}
func (m *MockProductRepository) SetProductPackSize(productID uint, packSize string) error {
	return m.Err
}
func (m *MockProductRepository) DeleteProduct(productID uint, userID uint, archiveOnly bool) error {
	return m.Err
}
func (m *MockProductRepository) RestoreProduct(productID, userID uint) error { return m.Err }
func (m *MockProductRepository) BulkRestoreProducts(productIDs []uint, userID uint) []database.BulkOperationError {
	if m.Err == nil {
		return nil
	}
	errs := make([]database.BulkOperationError, 0, len(productIDs))
	for _, productID := range productIDs {
		errs = append(errs, database.NewBulkOperationError(productID, m.Err))
	}
	return errs
}
func (m *MockProductRepository) SetProductExpireAt(productID uint, userID uint, expireAt dbModel.Timestamp) error {
	return m.Err
}
func (m *MockProductRepository) SetProductNotifiedAt(productID uint) error { return m.Err }
func (m *MockProductRepository) GetProductsExpired(userID uint) ([]*dbModel.Product, error) {
	ptrs := make([]*dbModel.Product, len(m.Products))
	for i := range m.Products {
		ptrs[i] = &m.Products[i]
	}
	return ptrs, m.Err
}
func (m *MockProductRepository) GetExpiredProductsCount(userID uint, now time.Time) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetArchivedProductsCount(userID uint) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetUniqueArchivedProductsCount(userID uint) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetFrequentlyBoughtProducts(userID uint, limit int) ([]apiModel.FrequentProduct, error) {
	return m.FrequentProds, m.Err
}
func (m *MockProductRepository) GetActiveProductsCount(userID uint) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetProductCategoryBreakdown(userID uint) (map[string]int, error) {
	return m.MapResult, m.Err
}
func (m *MockProductRepository) GetExpiryTrend(userID uint, now time.Time) ([]apiModel.StatsMonthlyCount, error) {
	return m.StatsMonthly, m.Err
}
func (m *MockProductRepository) GetExpiringSoonProducts(userID uint, days int, now time.Time) ([]apiModel.StatsExpiringProduct, error) {
	return m.ExpiringProds, m.Err
}
func (m *MockProductRepository) GetUseFirstProducts(userID uint, limit int) ([]apiModel.StatsUseFirstProduct, error) {
	return m.UseFirstProds, m.Err
}
func (m *MockProductRepository) GetLastNotifiedProduct(householdID uint) (dbModel.Product, error) {
	return m.Product, m.Err
}
func (m *MockProductRepository) GetExpiringInDays(userID uint, days int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetLastInsertedProduct(householdID uint) (dbModel.Product, error) {
	return m.Product, m.Err
}
func (m *MockProductRepository) UserHasProductAccess(userID uint, productID int) bool {
	return m.BoolResult
}
func (m *MockProductRepository) GetOpenFoodFactsCacheByBarcode(barcode string) (dbModel.OpenFoodFactsCache, error) {
	return m.OFFCache, m.Err
}
func (m *MockProductRepository) GetOpenFoodFactsCachesByBarcodes(barcodes []string) ([]dbModel.OpenFoodFactsCache, error) {
	return []dbModel.OpenFoodFactsCache{m.OFFCache}, m.Err
}
func (m *MockProductRepository) CreateOpenFoodFactsCache(entry *dbModel.OpenFoodFactsCache) error {
	return m.Err
}
func (m *MockProductRepository) UpdateOpenFoodFactsCacheImageURL(barcode, imageURL string) error {
	return m.Err
}
func (m *MockProductRepository) GetOpenFoodFactsCacheWithoutStorageHint() ([]dbModel.OpenFoodFactsCache, error) {
	return nil, m.Err
}
func (m *MockProductRepository) UpdateOpenFoodFactsCacheStorageHint(barcode, storageHint string) error {
	return m.Err
}
func (m *MockProductRepository) GetOpenFoodFactsCacheWithRemoteImageURL() ([]dbModel.OpenFoodFactsCache, error) {
	return nil, m.Err
}
func (m *MockProductRepository) GetUserActiveProductsFiltered(userID uint, from, to *time.Time) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetUserArchivedProductsFiltered(userID uint, from, to *time.Time) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetHouseholdProductsForBackup(householdID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetHouseholdArchivedProductsForBackup(householdID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetMatchableProductsByHousehold(householdID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetProductSetFingerprint(householdID uint) (string, error) {
	return "", m.Err
}
func (m *MockProductRepository) GetExpiringSoonCount(userID uint, days int, now time.Time) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetActiveExpiryCounts(userID uint, now time.Time, criticalDays int) (int, int, error) {
	if m.Err != nil {
		return 0, 0, m.Err
	}
	if m.ExpiryCounts != nil {
		return m.ExpiryCounts[0], m.ExpiryCounts[1], nil
	}
	if m.IntResult != 0 {
		return m.IntResult, m.IntResult, nil
	}
	// Mirror the real classification so a test that only seeds Products still
	// gets a badge consistent with the rows it rendered.
	criticalBefore := now.AddDate(0, 0, criticalDays)
	expired, critical := 0, 0
	for i := range m.Products {
		effective := m.Products[i].EffectiveExpireAt()
		if effective.IsZero() {
			continue
		}
		if effective.Before(now) {
			expired++
		} else if effective.Before(criticalBefore) {
			critical++
		}
	}
	return expired, critical, nil
}
func (m *MockProductRepository) GetWasteThisMonth(userID uint, now time.Time) (int, error) {
	return m.IntResult, m.Err
}
func (m *MockProductRepository) GetExpiringProductsByHousehold(householdID uint, daysAhead int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetProductsByHousehold(householdID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetSharedProductsByHousehold(householdID uint, storageLocationID *uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetSubThresholdProducts(userID uint) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockProductRepository) GetExpiringProductsForMailDigest(householdID uint) (database.MailDigestProductGroup, error) {
	return database.MailDigestProductGroup{}, m.Err
}
func (m *MockProductRepository) GetConsumedSamples(householdID, userID uint, barcode, name string, since time.Time) ([]dbModel.Product, error) {
	return nil, m.Err
}
func (m *MockProductRepository) ConsumeProduct(productID, userID uint) error { return m.Err }
func (m *MockProductRepository) ConsumeProductPartial(product *dbModel.Product, amount int, mutationID *string) (int, bool, bool, error) {
	m.ConsumePartialMutationIDs = append(m.ConsumePartialMutationIDs, mutationID)
	m.ConsumePartialQuantities = append(m.ConsumePartialQuantities, amount)
	if m.ConsumePartialErr != nil {
		return 0, false, false, m.ConsumePartialErr
	}
	if m.Err != nil {
		return 0, false, false, m.Err
	}
	fullyConsumed := true
	if m.ConsumePartialFullyConsumed != nil {
		fullyConsumed = *m.ConsumePartialFullyConsumed
	}
	applied := true
	if m.PartialApplied != nil {
		applied = *m.PartialApplied
	}
	return amount, fullyConsumed, applied, nil
}
func (m *MockProductRepository) WasteProduct(productID, userID uint, cause string) error {
	return m.Err
}
func (m *MockProductRepository) WasteProductPartial(product *dbModel.Product, amount int, mutationID *string, cause string) (int, bool, bool, error) {
	m.WastePartialMutationIDs = append(m.WastePartialMutationIDs, mutationID)
	m.WastePartialQuantities = append(m.WastePartialQuantities, amount)
	m.WastePartialCauses = append(m.WastePartialCauses, cause)
	if m.WastePartialErr != nil {
		return 0, false, false, m.WastePartialErr
	}
	if m.Err != nil {
		return 0, false, false, m.Err
	}
	fullyWasted := true
	if m.WastePartialFullyConsumed != nil {
		fullyWasted = *m.WastePartialFullyConsumed
	}
	applied := true
	if m.PartialApplied != nil {
		applied = *m.PartialApplied
	}
	return amount, fullyWasted, applied, nil
}
func (m *MockProductRepository) MarkProductOpened(productID, userID uint, openedAt time.Time, force bool) (dbModel.Product, *time.Time, bool, error) {
	previous := m.Product.OpenedAt
	if previous != nil && !force {
		return m.Product, previous, false, m.Err
	}
	m.Product.OpenedAt = &openedAt
	return m.Product, previous, true, m.Err
}
func (m *MockProductRepository) BulkConsumeProducts(productIDs []uint, userID uint) []database.BulkOperationError {
	return nil
}
func (m *MockProductRepository) BulkWasteProducts(productIDs []uint, userID uint, cause string) []database.BulkOperationError {
	return nil
}
func (m *MockProductRepository) PurgeArchivedProducts(olderThan time.Time) (int64, error) {
	return 0, m.Err
}

var _ database.ProductRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductListRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductStockRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductSearchRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductStatsRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductHouseholdRepositoryInterface = (*MockProductRepository)(nil)
var _ database.ProductDigestRepositoryInterface = (*MockProductRepository)(nil)
var _ database.OpenFoodFactsCacheRepositoryInterface = (*MockProductRepository)(nil)

// MockUserRepository is a configurable in-memory stub for UserRepositoryInterface.
type MockUserRepository struct {
	User                    authentication.User
	Users                   []authentication.User
	Household               dbModel.Household
	OnboardingState         dbModel.OnboardingState
	EmailVerification       dbModel.EmailVerification
	PasswordReset           dbModel.PasswordReset
	HouseholdID             uint
	UsernameExistsResult    bool
	MailAddressExistsResult bool
	LockDuration            time.Duration
	IsLocked                bool
	PasswordValid           bool
	RecoveryCodeConsumable  bool
	Err                     error
}

func (m *MockUserRepository) GetUserByUsername(username string) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockUserRepository) GetUserByID(userID uint) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockUserRepository) GetUserHouseholdByID(userID uint) (uint, error) {
	return m.HouseholdID, m.Err
}
func (m *MockUserRepository) GetUserDisplayPreferencesByID(userID uint) (string, string, error) {
	return m.User.Language, "", m.Err
}
func (m *MockUserRepository) GetUserHouseholdRole(userID uint) (string, error) {
	return m.User.Role, m.Err
}
func (m *MockUserRepository) UpdateUserHouseholdRole(userID, householdID uint, role string) error {
	return m.Err
}
func (m *MockUserRepository) UserExistsByUsername(user *authentication.User) bool {
	return m.UsernameExistsResult
}
func (m *MockUserRepository) UserExistsByMailAddress(user *authentication.User) bool {
	return m.MailAddressExistsResult
}
func (m *MockUserRepository) CreateUser(user *authentication.User) error { return m.Err }
func (m *MockUserRepository) UpdateUser(userID uint, user *authentication.User) error {
	return m.Err
}
func (m *MockUserRepository) UpdateUserReceiptScanSettings(userID uint, prefs authentication.ReceiptScanPreferences, apiKey *string) error {
	return m.Err
}
func (m *MockUserRepository) UpdateUserDashboardLayout(userID uint, layout string) error {
	return m.Err
}
func (m *MockUserRepository) UpdateAdminUserFields(userID uint, username, mailAddress string) error {
	return m.Err
}
func (m *MockUserRepository) UpdateDisplayName(userID uint, displayName string) error { return m.Err }
func (m *MockUserRepository) UpdateUserPassword(userID uint, login *authentication.Login) error {
	return m.Err
}
func (m *MockUserRepository) VerifyPassword(userID uint, password string) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	return m.PasswordValid, nil
}
func (m *MockUserRepository) EnableTwoFactor(userID uint, encryptedSecret string) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	if m.User.TwoFactorEnabled {
		return false, nil
	}
	m.User.TwoFactorEnabled = true
	m.User.TwoFactorSecret = encryptedSecret
	return true, nil
}
func (m *MockUserRepository) DisableTwoFactor(userID uint) error {
	if m.Err != nil {
		return m.Err
	}
	m.User.TwoFactorEnabled = false
	m.User.TwoFactorSecret = ""
	m.User.TwoFactorLastUsedStep = 0
	m.User.TwoFactorPendingSecret = ""
	m.User.TwoFactorPendingExpiry = nil
	return nil
}
func (m *MockUserRepository) SetTwoFactorPendingSecret(userID uint, encryptedSecret string, expiry time.Time) error {
	if m.Err != nil {
		return m.Err
	}
	m.User.TwoFactorPendingSecret = encryptedSecret
	m.User.TwoFactorPendingExpiry = &expiry
	return nil
}
func (m *MockUserRepository) ClearTwoFactorPendingSecret(userID uint) error {
	if m.Err != nil {
		return m.Err
	}
	m.User.TwoFactorPendingSecret = ""
	m.User.TwoFactorPendingExpiry = nil
	return nil
}
func (m *MockUserRepository) AdvanceTwoFactorStep(userID uint, step int64) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	if m.User.TwoFactorLastUsedStep >= step {
		return false, nil
	}
	m.User.TwoFactorLastUsedStep = step
	return true, nil
}
func (m *MockUserRepository) ConsumeRecoveryCodeAndDisable(userID uint, codeHash string, usedAt time.Time) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	if !m.RecoveryCodeConsumable {
		return false, nil
	}
	m.RecoveryCodeConsumable = false
	m.User.TwoFactorEnabled = false
	m.User.TwoFactorSecret = ""
	m.User.TwoFactorLastUsedStep = 0
	return true, nil
}
func (m *MockUserRepository) IsAccountLocked(userID uint, maxLoginAttempts int, lockoutDurationMins int) (bool, time.Duration) {
	return m.IsLocked, m.LockDuration
}
func (m *MockUserRepository) RecordFailedLoginAttempt(userID uint, maxLoginAttempts int, lockoutDurationMins int) error {
	return m.Err
}
func (m *MockUserRepository) ResetFailedLoginAttempts(userID uint) error { return m.Err }
func (m *MockUserRepository) CreateEmailVerification(userID uint, token string, expiresAt time.Time) error {
	return m.Err
}
func (m *MockUserRepository) GetEmailVerificationByToken(token string) (dbModel.EmailVerification, error) {
	return m.EmailVerification, m.Err
}
func (m *MockUserRepository) UpdateUserEmailVerified(userID uint, verifiedAt time.Time) error {
	return m.Err
}
func (m *MockUserRepository) UpdateEmailVerification(userID uint, verifiedAt *time.Time) error {
	return m.Err
}
func (m *MockUserRepository) UpdateEmailVerificationStatus(token, status string) error {
	return m.Err
}
func (m *MockUserRepository) GetUserByMailAddress(mailAddress string) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockUserRepository) CreatePasswordReset(userID uint, token string, expiresAt time.Time, ipAddress string) error {
	return m.Err
}
func (m *MockUserRepository) GetPasswordResetByToken(token string) (dbModel.PasswordReset, error) {
	return m.PasswordReset, m.Err
}
func (m *MockUserRepository) MarkPasswordResetUsed(resetID uint, usedAt time.Time) error {
	return m.Err
}
func (m *MockUserRepository) ConsumePasswordReset(tokenHash string, usedAt time.Time) (bool, error) {
	return true, m.Err
}
func (m *MockUserRepository) ApplyPasswordReset(userID uint, tokenHash, hashedPassword string, usedAt time.Time) (bool, error) {
	return true, m.Err
}
func (m *MockUserRepository) DeleteExpiredPasswordResets(before time.Time) error {
	return m.Err
}
func (m *MockUserRepository) InvalidatePendingPasswordResetsForUser(userID uint) error {
	return m.Err
}
func (m *MockUserRepository) SetUserPasswordHash(userID uint, hashedPassword string) error {
	return m.Err
}
func (m *MockUserRepository) GetOnboardingState(userID uint) (dbModel.OnboardingState, error) {
	return m.OnboardingState, m.Err
}
func (m *MockUserRepository) MarkNotificationsSetup(userID uint) error          { return m.Err }
func (m *MockUserRepository) UpdateUsername(userID uint, username string) error { return m.Err }
func (m *MockUserRepository) MarkProfileStepDone(userID uint) error             { return m.Err }
func (m *MockUserRepository) MarkHouseholdStepDone(userID uint) error           { return m.Err }
func (m *MockUserRepository) MarkOnboardingComplete(userID uint) error          { return m.Err }
func (m *MockUserRepository) EnsureOnboardingState(userID uint) error           { return m.Err }
func (m *MockUserRepository) GetHouseholdByID(householdID uint) (dbModel.Household, error) {
	return m.Household, m.Err
}
func (m *MockUserRepository) GetUsersByHouseholdID(householdID uint) ([]authentication.User, error) {
	return m.Users, m.Err
}
func (m *MockUserRepository) DeleteUser(userID uint) error { return m.Err }

var _ database.UserRepositoryInterface = (*MockUserRepository)(nil)

// MockHouseholdRepository is a configurable in-memory stub for HouseholdRepositoryInterface.
type MockHouseholdRepository struct {
	Household    dbModel.Household
	Households   []dbModel.HouseholdWithMemberCount
	Users        []authentication.User
	Applications []dbModel.HouseholdApplication
	MemberCount  int64
	Err          error
}

func (m *MockHouseholdRepository) GetHouseholdByID(householdID uint) (dbModel.Household, error) {
	return m.Household, m.Err
}
func (m *MockHouseholdRepository) GetHouseholdMemberCount(householdID uint) (int64, error) {
	return m.MemberCount, m.Err
}
func (m *MockHouseholdRepository) GetHouseholdMembers(householdID uint) ([]authentication.User, error) {
	return m.Users, m.Err
}
func (m *MockHouseholdRepository) LeaveHousehold(userID uint) error { return m.Err }
func (m *MockHouseholdRepository) CreateAndSwitchHousehold(userID uint, name string) error {
	return m.Err
}
func (m *MockHouseholdRepository) ApplyForHousehold(applicantID, householdID uint) error {
	return m.Err
}
func (m *MockHouseholdRepository) GetPendingApplicationsForAdmin(adminUserID uint) ([]dbModel.HouseholdApplication, error) {
	return m.Applications, m.Err
}
func (m *MockHouseholdRepository) ApproveApplication(applicationID, adminUserID uint) error {
	return m.Err
}
func (m *MockHouseholdRepository) RejectApplication(applicationID, adminUserID uint) error {
	return m.Err
}
func (m *MockHouseholdRepository) GetPendingApplicationsForApplicant(applicantUserID uint) ([]dbModel.HouseholdApplication, error) {
	return m.Applications, m.Err
}
func (m *MockHouseholdRepository) CancelApplication(applicationID, applicantUserID uint) error {
	return m.Err
}
func (m *MockHouseholdRepository) UpdateHouseholdName(householdID, adminUserID uint, name string) error {
	return m.Err
}
func (m *MockHouseholdRepository) UpdateHouseholdSettings(householdID, adminUserID uint, settings database.HouseholdSettings) error {
	return m.Err
}
func (m *MockHouseholdRepository) UpdateHouseholdTwoFactorPolicy(householdID, adminUserID uint, requireTwoFactor bool) error {
	return m.Err
}
func (m *MockHouseholdRepository) RemoveMemberFromHousehold(memberUserID, adminUserID uint) error {
	return m.Err
}
func (m *MockHouseholdRepository) SetHouseholdMemberRole(memberUserID, adminUserID uint, role string) error {
	return m.Err
}
func (m *MockHouseholdRepository) GetPublicHouseholds(excludeHouseholdID uint) ([]dbModel.HouseholdWithMemberCount, error) {
	return m.Households, m.Err
}

var _ database.HouseholdRepositoryInterface = (*MockHouseholdRepository)(nil)

// MockInvitationRepository is a configurable in-memory stub for InvitationRepositoryInterface.
type MockInvitationRepository struct {
	Invitation  dbModel.HouseholdInvitation
	Invitations []dbModel.HouseholdInvitation
	Err         error
}

func (m *MockInvitationRepository) CreateInvitation(householdID, inviterID uint, email string) (dbModel.HouseholdInvitation, error) {
	return m.Invitation, m.Err
}
func (m *MockInvitationRepository) CreateInvitationTx(tx *gorm.DB, householdID, inviterID uint, email string) (dbModel.HouseholdInvitation, error) {
	return m.Invitation, m.Err
}
func (m *MockInvitationRepository) GetInvitationsForHousehold(householdID, inviterID uint) ([]dbModel.HouseholdInvitation, error) {
	return m.Invitations, m.Err
}
func (m *MockInvitationRepository) GetPendingInvitationsForHousehold(householdID uint) ([]dbModel.HouseholdInvitation, error) {
	return m.Invitations, m.Err
}
func (m *MockInvitationRepository) GetInvitationByToken(token string) (dbModel.HouseholdInvitation, error) {
	return m.Invitation, m.Err
}
func (m *MockInvitationRepository) AcceptInvitation(token, email string, userID uint) error {
	return m.Err
}
func (m *MockInvitationRepository) CancelInvitation(invitationID, userID uint) error { return m.Err }
func (m *MockInvitationRepository) GetPendingInvitationsNotSent(retryInterval time.Duration) ([]dbModel.HouseholdInvitation, error) {
	return m.Invitations, m.Err
}
func (m *MockInvitationRepository) MarkInvitationSent(invitationID uint) error { return m.Err }
func (m *MockInvitationRepository) MarkInvitationSentTx(tx *gorm.DB, invitationID uint) error {
	return m.Err
}
func (m *MockInvitationRepository) MarkInvitationSendFailed(invitationID uint) error { return m.Err }
func (m *MockInvitationRepository) MarkInvitationExpired(invitationID uint) error    { return m.Err }

var _ database.InvitationRepositoryInterface = (*MockInvitationRepository)(nil)

// MockStorageLocationRepository is a configurable in-memory stub for StorageLocationRepositoryInterface.
type MockStorageLocationRepository struct {
	Location  dbModel.StorageLocation
	Locations []dbModel.StorageLocation
	Err       error
}

func (m *MockStorageLocationRepository) GetByHousehold(userID uint) ([]dbModel.StorageLocation, error) {
	return m.Locations, m.Err
}
func (m *MockStorageLocationRepository) GetByHouseholdID(householdID uint) ([]dbModel.StorageLocation, error) {
	return m.Locations, m.Err
}
func (m *MockStorageLocationRepository) GetByID(locationID, userID uint) (dbModel.StorageLocation, error) {
	return m.Location, m.Err
}
func (m *MockStorageLocationRepository) Create(userID uint, name, icon string, sortOrder int) (dbModel.StorageLocation, error) {
	return m.Location, m.Err
}
func (m *MockStorageLocationRepository) Update(locationID, userID uint, name, icon string, sortOrder int) (dbModel.StorageLocation, error) {
	return m.Location, m.Err
}
func (m *MockStorageLocationRepository) Delete(locationID, userID uint) error { return m.Err }

var _ database.StorageLocationRepositoryInterface = (*MockStorageLocationRepository)(nil)

// MockWebhookRepository is a configurable in-memory stub for WebhookRepositoryInterface.
type MockWebhookRepository struct {
	Webhook  dbModel.Webhook
	Webhooks []dbModel.Webhook
	Logs     []dbModel.WebhookDeliveryLog
	Err      error
}

func (m *MockWebhookRepository) CreateWebhook(webhook *dbModel.Webhook) error { return m.Err }
func (m *MockWebhookRepository) GetWebhooksByUserID(userID uint) ([]dbModel.Webhook, error) {
	return m.Webhooks, m.Err
}
func (m *MockWebhookRepository) GetWebhookByID(webhookID uint) (dbModel.Webhook, error) {
	return m.Webhook, m.Err
}
func (m *MockWebhookRepository) GetActiveWebhooksByEvent(event string) ([]dbModel.Webhook, error) {
	return m.Webhooks, m.Err
}
func (m *MockWebhookRepository) UpdateWebhook(webhook *dbModel.Webhook) error { return m.Err }
func (m *MockWebhookRepository) DeleteWebhook(webhookID uint) error           { return m.Err }
func (m *MockWebhookRepository) CreateDeliveryLog(log *dbModel.WebhookDeliveryLog) error {
	return m.Err
}
func (m *MockWebhookRepository) GetDeliveryLogs(webhookID uint, limit int) ([]dbModel.WebhookDeliveryLog, error) {
	return m.Logs, m.Err
}
func (m *MockWebhookRepository) TrimDeliveryLogs(webhookID uint, keep int) error { return m.Err }
func (m *MockWebhookRepository) CheckOwnership(webhookID, userID uint) error     { return m.Err }

var _ database.WebhookRepositoryInterface = (*MockWebhookRepository)(nil)

// MockPATRepository is a configurable in-memory stub for PATRepositoryInterface.
type MockPATRepository struct {
	PAT  *authentication.PersonalAccessToken
	PATs []authentication.PersonalAccessToken
	Err  error
}

func (m *MockPATRepository) CreatePAT(userID uint, name, tokenHash string, expiresAt *time.Time, scopes string) (*authentication.PersonalAccessToken, error) {
	return m.PAT, m.Err
}
func (m *MockPATRepository) GetPATByTokenHash(tokenHash string) (*authentication.PersonalAccessToken, error) {
	return m.PAT, m.Err
}
func (m *MockPATRepository) GetPATsByUserID(userID uint) ([]authentication.PersonalAccessToken, error) {
	return m.PATs, m.Err
}
func (m *MockPATRepository) GetPATByID(patID uint) (*authentication.PersonalAccessToken, error) {
	return m.PAT, m.Err
}
func (m *MockPATRepository) DeletePAT(patID, userID uint) error { return m.Err }
func (m *MockPATRepository) UpdateLastUsed(patID uint) error    { return m.Err }

var _ database.PATRepositoryInterface = (*MockPATRepository)(nil)

// MockTOTPRepository is a configurable in-memory stub for TOTPRepositoryInterface.
type MockTOTPRepository struct {
	Codes       []dbModel.TwoFactorRecoveryCode
	UnusedCount int64
	Consumed    bool
	Err         error
}

func (m *MockTOTPRepository) CreateRecoveryCodes(userID uint, codeHashes []string) error {
	if m.Err != nil {
		return m.Err
	}
	for _, codeHash := range codeHashes {
		m.Codes = append(m.Codes, dbModel.TwoFactorRecoveryCode{UserID: userID, CodeHash: codeHash})
	}
	m.UnusedCount += int64(len(codeHashes))
	return nil
}
func (m *MockTOTPRepository) ReplaceRecoveryCodes(userID uint, codeHashes []string) error {
	if m.Err != nil {
		return m.Err
	}
	m.Codes = nil
	m.UnusedCount = 0
	return m.CreateRecoveryCodes(userID, codeHashes)
}
func (m *MockTOTPRepository) GetRecoveryCodesByUserID(userID uint) ([]dbModel.TwoFactorRecoveryCode, error) {
	return m.Codes, m.Err
}
func (m *MockTOTPRepository) CountUnusedRecoveryCodes(userID uint) (int64, error) {
	return m.UnusedCount, m.Err
}
func (m *MockTOTPRepository) ConsumeRecoveryCode(userID uint, codeHash string, usedAt time.Time) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	return m.Consumed, nil
}

var _ database.TOTPRepositoryInterface = (*MockTOTPRepository)(nil)

// MockSavingsRepository is a configurable in-memory stub for SavingsRepositoryInterface.
type MockSavingsRepository struct {
	SavingsStats apiModel.SavingsStatsResponse
	// SavingsCauses records the cause of every recorded savings event.
	SavingsCauses []string
	Err           error
}

func (m *MockSavingsRepository) LoadCategoryResolver() (*database.CategoryResolver, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return database.NewCategoryResolver([]dbModel.ProductCategoryPrice{}), nil
}
func (m *MockSavingsRepository) RecordSavingsEvent(householdID uint, product *dbModel.Product, eventType string, cause string, resolver *database.CategoryResolver) error {
	m.SavingsCauses = append(m.SavingsCauses, cause)
	return m.Err
}
func (m *MockSavingsRepository) GetSavingsStats(householdID uint) (apiModel.SavingsStatsResponse, error) {
	return m.SavingsStats, m.Err
}

var _ database.SavingsRepositoryInterface = (*MockSavingsRepository)(nil)

// MockHouseholdCategoryRepository is a configurable in-memory stub for
// HouseholdCategoryRepositoryInterface.
type MockHouseholdCategoryRepository struct {
	Categories       []dbModel.HouseholdCategoryView
	CategoryDefaults map[string]database.HouseholdCategoryDefaults
	Err              error
}

func (m *MockHouseholdCategoryRepository) List(householdID uint) ([]dbModel.HouseholdCategoryView, error) {
	return m.Categories, m.Err
}

func (m *MockHouseholdCategoryRepository) ListByUser(userID uint) ([]dbModel.HouseholdCategoryView, error) {
	return m.Categories, m.Err
}

func (m *MockHouseholdCategoryRepository) Upsert(householdID uint, categoryKey string, override database.HouseholdCategoryOverride) (dbModel.HouseholdCategoryView, error) {
	return dbModel.HouseholdCategoryView{CategoryKey: categoryKey}, m.Err
}

func (m *MockHouseholdCategoryRepository) Reorder(householdID uint, categoryKeys []string) error {
	return m.Err
}

func (m *MockHouseholdCategoryRepository) Defaults(householdID uint) (map[string]database.HouseholdCategoryDefaults, error) {
	return m.CategoryDefaults, m.Err
}

var _ database.HouseholdCategoryRepositoryInterface = (*MockHouseholdCategoryRepository)(nil)

// MockRecipeCacheRepository is a configurable in-memory stub for RecipeCacheRepositoryInterface.
type MockRecipeCacheRepository struct {
	Cache dbModel.RecipeCache
	Err   error
	// PopulatedCache is what HasPopulatedCache reports; its zero value means
	// "no populated entry", which is the safe default for a store-on-miss test.
	PopulatedCache bool
	// CacheWrites records every cache the controller stored, so tests can
	// assert that a degraded run did NOT replace an existing good entry.
	CacheWrites []dbModel.RecipeCache
}

func (m *MockRecipeCacheRepository) GetCacheByQueryHash(hash string) (dbModel.RecipeCache, error) {
	return m.Cache, m.Err
}
func (m *MockRecipeCacheRepository) CreateCache(cache *dbModel.RecipeCache) error {
	m.CacheWrites = append(m.CacheWrites, *cache)
	return m.Err
}
func (m *MockRecipeCacheRepository) HasPopulatedCache(hash string) (bool, error) {
	return m.PopulatedCache, m.Err
}
func (m *MockRecipeCacheRepository) UpdateCacheHit(hash string) error { return m.Err }
func (m *MockRecipeCacheRepository) CleanupExpiredCaches() error      { return m.Err }

var _ database.RecipeCacheRepositoryInterface = (*MockRecipeCacheRepository)(nil)

// MockRecipeRepository is a configurable in-memory stub for RecipeRepositoryInterface.
type MockRecipeRepository struct {
	Recipe  *dbModel.Recipe
	Recipes []dbModel.Recipe
	Err     error
}

func (m *MockRecipeRepository) Create(recipe *dbModel.Recipe) error { return m.Err }
func (m *MockRecipeRepository) GetByID(id, householdID uint) (*dbModel.Recipe, error) {
	return m.Recipe, m.Err
}
func (m *MockRecipeRepository) ListByHousehold(householdID uint) ([]dbModel.Recipe, error) {
	return m.Recipes, m.Err
}
func (m *MockRecipeRepository) Update(recipe *dbModel.Recipe) error { return m.Err }
func (m *MockRecipeRepository) Delete(id, householdID uint) error   { return m.Err }

var _ database.RecipeRepositoryInterface = (*MockRecipeRepository)(nil)

// MockMealPlanRepository is a configurable in-memory stub for MealPlanRepositoryInterface.
type MockMealPlanRepository struct {
	Entry   *dbModel.MealPlanEntry
	Entries []dbModel.MealPlanEntry
	Err     error
}

func (m *MockMealPlanRepository) Create(entry *dbModel.MealPlanEntry) error { return m.Err }
func (m *MockMealPlanRepository) GetByID(id, householdID uint) (*dbModel.MealPlanEntry, error) {
	return m.Entry, m.Err
}
func (m *MockMealPlanRepository) ListByRange(householdID uint, from, to time.Time) ([]dbModel.MealPlanEntry, error) {
	return m.Entries, m.Err
}
func (m *MockMealPlanRepository) Update(entry *dbModel.MealPlanEntry) error { return m.Err }
func (m *MockMealPlanRepository) Delete(id, householdID uint) error         { return m.Err }

var _ database.MealPlanRepositoryInterface = (*MockMealPlanRepository)(nil)

// MockNotificationRepository is a configurable in-memory stub for NotificationRepositoryInterface.
type MockNotificationRepository struct {
	Products            []dbModel.Product
	User                authentication.User
	Users               []authentication.User
	Household           dbModel.Household
	HouseholdTargets    []models.HouseholdReportTarget
	NotifRecipients     []models.NotificationRecipientInfo
	MailAddresses       []string
	Invitation          dbModel.HouseholdInvitation
	Invitations         []dbModel.HouseholdInvitation
	OnboardingState     dbModel.OnboardingState
	HouseholdsWithCount []dbModel.HouseholdWithMemberCount
	WasteStats          models.WasteStats
	MaxThresholdDays    int
	Err                 error
}

func (m *MockNotificationRepository) GetProductsExpiredAndNotificationPending(sleepInterval time.Duration, maxLookAheadDays int) ([]dbModel.Product, error) {
	return m.Products, m.Err
}
func (m *MockNotificationRepository) GetMaxNotificationThresholdDays() int { return m.MaxThresholdDays }
func (m *MockNotificationRepository) GetHouseholdMembersMailAddressesByID(householdID uint) ([]string, error) {
	return m.MailAddresses, m.Err
}
func (m *MockNotificationRepository) GetHouseholdMembersNotificationPreferences(householdID uint) ([]models.NotificationRecipientInfo, error) {
	return m.NotifRecipients, m.Err
}
func (m *MockNotificationRepository) SetProductNotifiedAt(productID uint) error { return m.Err }
func (m *MockNotificationRepository) CreateInvitation(householdID, inviterID uint, email string) (dbModel.HouseholdInvitation, error) {
	return m.Invitation, m.Err
}
func (m *MockNotificationRepository) GetInvitationsForHousehold(householdID, inviterID uint) ([]dbModel.HouseholdInvitation, error) {
	return m.Invitations, m.Err
}
func (m *MockNotificationRepository) GetInvitationByToken(token string) (dbModel.HouseholdInvitation, error) {
	return m.Invitation, m.Err
}
func (m *MockNotificationRepository) AcceptInvitation(token, email string, userID uint) error {
	return m.Err
}
func (m *MockNotificationRepository) CancelInvitation(invitationID, userID uint) error {
	return m.Err
}
func (m *MockNotificationRepository) GetUserByID(userID uint) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockNotificationRepository) GetHouseholdByID(householdID uint) (dbModel.Household, error) {
	return m.Household, m.Err
}
func (m *MockNotificationRepository) GetPendingInvitationsNotSent(retryInterval time.Duration) ([]dbModel.HouseholdInvitation, error) {
	return m.Invitations, m.Err
}
func (m *MockNotificationRepository) MarkInvitationSent(invitationID uint) error { return m.Err }
func (m *MockNotificationRepository) MarkInvitationSentTx(tx *gorm.DB, invitationID uint) error {
	return m.Err
}
func (m *MockNotificationRepository) MarkInvitationSendFailed(invitationID uint) error {
	return m.Err
}
func (m *MockNotificationRepository) GetHouseholdsWithMonthlyWasteReportEnabled() ([]models.HouseholdReportTarget, error) {
	return m.HouseholdTargets, m.Err
}
func (m *MockNotificationRepository) GetWasteStatsForHousehold(householdID uint, month time.Time) (models.WasteStats, error) {
	return m.WasteStats, m.Err
}
func (m *MockNotificationRepository) GetOnboardingState(userID uint) (dbModel.OnboardingState, error) {
	return m.OnboardingState, m.Err
}
func (m *MockNotificationRepository) MarkNotificationsSetup(userID uint) error { return m.Err }
func (m *MockNotificationRepository) MarkHouseholdStepDone(userID uint) error  { return m.Err }
func (m *MockNotificationRepository) MarkOnboardingComplete(userID uint) error { return m.Err }
func (m *MockNotificationRepository) GetPublicHouseholds(excludeHouseholdID uint) ([]dbModel.HouseholdWithMemberCount, error) {
	return m.HouseholdsWithCount, m.Err
}
func (m *MockNotificationRepository) FindUserByTelegramLinkToken(token string) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockNotificationRepository) SetTelegramChatID(userID uint, chatID string) error {
	return m.Err
}
func (m *MockNotificationRepository) SetTelegramLinkToken(userID uint, token string) error {
	return m.Err
}
func (m *MockNotificationRepository) SetTelegramBotUsername(userID uint, username string) error {
	return m.Err
}
func (m *MockNotificationRepository) GetAllUsersWithTelegramBotToken() ([]authentication.User, error) {
	return m.Users, m.Err
}
func (m *MockNotificationRepository) SaveWebPushSubscription(userID uint, subscriptionJSON string) error {
	return m.Err
}
func (m *MockNotificationRepository) DeleteWebPushSubscription(userID uint) error {
	return m.Err
}
func (m *MockNotificationRepository) GetVAPIDKeys() (publicKey, privateKey string, err error) {
	return "", "", m.Err
}
func (m *MockNotificationRepository) GenerateMailDigestUnsubscribeToken(userID uint) (string, error) {
	return "", m.Err
}
func (m *MockNotificationRepository) GetUserByMailDigestUnsubscribeToken(token string) (authentication.User, error) {
	return m.User, m.Err
}
func (m *MockNotificationRepository) DeleteMailDigestUnsubscribeToken(token string) error {
	return m.Err
}
func (m *MockNotificationRepository) GetHouseholdsWithMailDigestEnabled() ([]models.HouseholdMailDigestTarget, error) {
	return nil, m.Err
}

var _ database.NotificationRepositoryInterface = (*MockNotificationRepository)(nil)

// MockStreakRepository is a configurable in-memory stub for StreakRepositoryInterface.
type MockStreakRepository struct {
	Streak  *dbModel.WasteStreak
	Streaks []dbModel.WasteStreak
	Err     error
}

func (m *MockStreakRepository) GetOrCreateStreakForHousehold(householdID uint) (*dbModel.WasteStreak, error) {
	return m.Streak, m.Err
}
func (m *MockStreakRepository) RecordWasteEvent(householdID uint) error        { return m.Err }
func (m *MockStreakRepository) UpdateStreak(streak *dbModel.WasteStreak) error { return m.Err }
func (m *MockStreakRepository) GetAllStreaks() ([]dbModel.WasteStreak, error) {
	return m.Streaks, m.Err
}

var _ database.StreakRepositoryInterface = (*MockStreakRepository)(nil)

// MockExpiryScanRepository is a configurable in-memory stub for ExpiryScanRepositoryInterface.
type MockExpiryScanRepository struct {
	Scans []dbModel.ExpiryScan
	Err   error
}

func (m *MockExpiryScanRepository) Create(scan *dbModel.ExpiryScan) error { return m.Err }
func (m *MockExpiryScanRepository) GetByUser(userID uint, limit int) ([]dbModel.ExpiryScan, error) {
	return m.Scans, m.Err
}

var _ database.ExpiryScanRepositoryInterface = (*MockExpiryScanRepository)(nil)

// MockCalendarTokenRepository is a configurable in-memory stub for CalendarTokenRepositoryInterface.
type MockCalendarTokenRepository struct {
	CalendarToken authentication.CalendarToken
	Err           error
}

func (m *MockCalendarTokenRepository) GetByToken(token string) (authentication.CalendarToken, error) {
	return m.CalendarToken, m.Err
}
func (m *MockCalendarTokenRepository) DeleteByUserID(userID uint) error { return m.Err }
func (m *MockCalendarTokenRepository) GetByUserID(userID uint) (authentication.CalendarToken, error) {
	return m.CalendarToken, m.Err
}
func (m *MockCalendarTokenRepository) Create(ct *authentication.CalendarToken) error { return m.Err }
func (m *MockCalendarTokenRepository) Update(ct *authentication.CalendarToken) error { return m.Err }

var _ database.CalendarTokenRepositoryInterface = (*MockCalendarTokenRepository)(nil)

// MockPantryShareTokenRepository is a configurable in-memory stub for PantryShareTokenRepositoryInterface.
type MockPantryShareTokenRepository struct {
	PantryShareToken  authentication.PantryShareToken
	PantryShareTokens []authentication.PantryShareToken
	Err               error
}

func (m *MockPantryShareTokenRepository) GetByToken(token string) (authentication.PantryShareToken, error) {
	return m.PantryShareToken, m.Err
}
func (m *MockPantryShareTokenRepository) GetByID(id uint, userID uint) (authentication.PantryShareToken, error) {
	return m.PantryShareToken, m.Err
}
func (m *MockPantryShareTokenRepository) Create(pst *authentication.PantryShareToken) error { return m.Err }
func (m *MockPantryShareTokenRepository) CreateWithLimitCheck(pst *authentication.PantryShareToken, maxLinks int) error {
	return m.Err
}
func (m *MockPantryShareTokenRepository) Update(pst *authentication.PantryShareToken) error { return m.Err }
func (m *MockPantryShareTokenRepository) RotateToken(id uint, userID uint, oldToken string, newToken string, newExpiry time.Time) (bool, error) {
	return true, m.Err
}
func (m *MockPantryShareTokenRepository) DeleteByID(id uint, userID uint) error            { return m.Err }
func (m *MockPantryShareTokenRepository) ListByUserID(userID uint) ([]authentication.PantryShareToken, error) {
	return m.PantryShareTokens, m.Err
}
func (m *MockPantryShareTokenRepository) ListByHouseholdID(householdID uint) ([]authentication.PantryShareToken, error) {
	return m.PantryShareTokens, m.Err
}
func (m *MockPantryShareTokenRepository) CountByHouseholdID(householdID uint) (int64, error) {
	return int64(len(m.PantryShareTokens)), m.Err
}
func (m *MockPantryShareTokenRepository) DeleteByUserID(userID uint) error { return m.Err }
func (m *MockPantryShareTokenRepository) DeleteByStorageLocationID(storageLocationID uint) error {
	return m.Err
}

var _ database.PantryShareTokenRepositoryInterface = (*MockPantryShareTokenRepository)(nil)

// MockHouseholdIntegrationRepository mocks HouseholdIntegrationRepository.
type MockHouseholdIntegrationRepository struct {
	Integrations []dbModel.HouseholdIntegration
	Err          error
}

func (m *MockHouseholdIntegrationRepository) GetByHouseholdAndProvider(householdID uint, provider string) (*dbModel.HouseholdIntegration, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	for i := range m.Integrations {
		if m.Integrations[i].HouseholdID == householdID && m.Integrations[i].Provider == provider {
			cp := m.Integrations[i]
			return &cp, nil
		}
	}
	return nil, errors.ErrIntegrationNotFound
}

func (m *MockHouseholdIntegrationRepository) ListByHousehold(householdID uint) ([]dbModel.HouseholdIntegration, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	var out []dbModel.HouseholdIntegration
	for i := range m.Integrations {
		if m.Integrations[i].HouseholdID == householdID {
			out = append(out, m.Integrations[i])
		}
	}
	return out, nil
}

func (m *MockHouseholdIntegrationRepository) ListEnabled() ([]dbModel.HouseholdIntegration, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	var out []dbModel.HouseholdIntegration
	for i := range m.Integrations {
		if m.Integrations[i].Enabled {
			out = append(out, m.Integrations[i])
		}
	}
	return out, nil
}

func (m *MockHouseholdIntegrationRepository) Create(integration *dbModel.HouseholdIntegration) error {
	if m.Err != nil {
		return m.Err
	}
	m.Integrations = append(m.Integrations, *integration)
	return nil
}

func (m *MockHouseholdIntegrationRepository) Update(integration *dbModel.HouseholdIntegration) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Integrations {
		if m.Integrations[i].HouseholdID == integration.HouseholdID && m.Integrations[i].Provider == integration.Provider {
			m.Integrations[i] = *integration
			return nil
		}
	}
	return nil
}

func (m *MockHouseholdIntegrationRepository) Upsert(integration *dbModel.HouseholdIntegration) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Integrations {
		if m.Integrations[i].HouseholdID == integration.HouseholdID && m.Integrations[i].Provider == integration.Provider {
			m.Integrations[i] = *integration
			return nil
		}
	}
	m.Integrations = append(m.Integrations, *integration)
	return nil
}

func (m *MockHouseholdIntegrationRepository) Delete(householdID uint, provider string) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Integrations {
		if m.Integrations[i].HouseholdID == householdID && m.Integrations[i].Provider == provider {
			m.Integrations = append(m.Integrations[:i], m.Integrations[i+1:]...)
			return nil
		}
	}
	return errors.ErrIntegrationNotFound
}

var _ database.HouseholdIntegrationRepository = (*MockHouseholdIntegrationRepository)(nil)

// MockShoppingListItemSyncRefRepository mocks ShoppingListItemSyncRefRepository.
type MockShoppingListItemSyncRefRepository struct {
	Refs []dbModel.ShoppingListItemSyncRef
	Err  error
}

func (m *MockShoppingListItemSyncRefRepository) ListByHouseholdAndProvider(householdID uint, provider string) ([]dbModel.ShoppingListItemSyncRef, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	var out []dbModel.ShoppingListItemSyncRef
	for i := range m.Refs {
		if m.Refs[i].HouseholdID == householdID && m.Refs[i].Provider == provider {
			out = append(out, m.Refs[i])
		}
	}
	return out, nil
}

func (m *MockShoppingListItemSyncRefRepository) Upsert(ref *dbModel.ShoppingListItemSyncRef) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Refs {
		if m.Refs[i].HouseholdID == ref.HouseholdID && m.Refs[i].Provider == ref.Provider && m.Refs[i].ExternalID == ref.ExternalID {
			m.Refs[i] = *ref
			return nil
		}
	}
	m.Refs = append(m.Refs, *ref)
	return nil
}

func (m *MockShoppingListItemSyncRefRepository) DeleteByID(id, householdID uint) error {
	return m.Err
}

func (m *MockShoppingListItemSyncRefRepository) DeleteByExternalID(householdID uint, provider, externalID string) error {
	return m.Err
}

func (m *MockShoppingListItemSyncRefRepository) DeleteByHouseholdAndProvider(householdID uint, provider string) error {
	return m.Err
}

var _ database.ShoppingListItemSyncRefRepository = (*MockShoppingListItemSyncRefRepository)(nil)

// MockRepositoryContainer holds mock implementations of all repository interfaces.
//
// Every product domain gets its own mock instance. They share one type, so a
// single mock satisfies every product interface, but they do not share state:
// an error injected into one domain stays in that domain, so a test that
// fails the list query cannot pass because the stats query happened to fail
// too.
type MockRepositoryContainer struct {
	Products              *MockProductRepository
	ProductLists          *MockProductRepository
	ProductStock          *MockProductRepository
	ProductSearch         *MockProductRepository
	ProductStats          *MockProductRepository
	ProductHousehold      *MockProductRepository
	ProductDigest         *MockProductRepository
	OpenFoodFactsCache    *MockProductRepository
	Users                 *MockUserRepository
	Households            *MockHouseholdRepository
	Invitations           *MockInvitationRepository
	StorageLocations      *MockStorageLocationRepository
	HouseholdCategories   *MockHouseholdCategoryRepository
	Webhooks              *MockWebhookRepository
	PATs                  *MockPATRepository
	TOTPs                 *MockTOTPRepository
	Savings               *MockSavingsRepository
	RecipeCaches          *MockRecipeCacheRepository
	Recipes               *MockRecipeRepository
	MealPlans             *MockMealPlanRepository
	Notifications         *MockNotificationRepository
	Streaks               *MockStreakRepository
	ExpiryScan            *MockExpiryScanRepository
	CalendarTokens        *MockCalendarTokenRepository
	PantryShareTokens     *MockPantryShareTokenRepository
	HouseholdIntegrations *MockHouseholdIntegrationRepository
	ShoppingListSyncRefs  *MockShoppingListItemSyncRefRepository
}

// NewMockRepositoryContainer creates a MockRepositoryContainer with all mocks initialised.
//
// Every product domain gets its own mock instance. They share one type, so a
// single mock satisfies every product interface, but they do not share state:
// an error injected into one domain stays in that domain. A shared instance
// would make "the list query fails" indistinguishable from "the stats query
// fails", and a test could pass because an unrelated domain happened to fail
// too.
func NewMockRepositoryContainer() *MockRepositoryContainer {
	return &MockRepositoryContainer{
		Products:              &MockProductRepository{},
		ProductLists:          &MockProductRepository{},
		ProductStock:          &MockProductRepository{},
		ProductSearch:         &MockProductRepository{},
		ProductStats:          &MockProductRepository{},
		ProductHousehold:      &MockProductRepository{},
		ProductDigest:         &MockProductRepository{},
		OpenFoodFactsCache:    &MockProductRepository{},
		Users:                 &MockUserRepository{},
		Households:            &MockHouseholdRepository{},
		Invitations:           &MockInvitationRepository{},
		StorageLocations:      &MockStorageLocationRepository{},
		HouseholdCategories:   &MockHouseholdCategoryRepository{},
		Webhooks:              &MockWebhookRepository{},
		PATs:                  &MockPATRepository{},
		TOTPs:                 &MockTOTPRepository{},
		Savings:               &MockSavingsRepository{},
		RecipeCaches:          &MockRecipeCacheRepository{},
		Recipes:               &MockRecipeRepository{},
		MealPlans:             &MockMealPlanRepository{},
		Notifications:         &MockNotificationRepository{},
		Streaks:               &MockStreakRepository{},
		ExpiryScan:            &MockExpiryScanRepository{},
		CalendarTokens:        &MockCalendarTokenRepository{},
		PantryShareTokens:     &MockPantryShareTokenRepository{},
		HouseholdIntegrations: &MockHouseholdIntegrationRepository{},
		ShoppingListSyncRefs:  &MockShoppingListItemSyncRefRepository{},
	}
}

// ToRepositoryContainer converts the mock container to a database.RepositoryContainer
// suitable for injection into the Gin context via ctx.Set(util.ContextKeyRepos, ...).
func (m *MockRepositoryContainer) ToRepositoryContainer() *database.RepositoryContainer {
	return &database.RepositoryContainer{
		Products:              m.Products,
		ProductLists:          m.ProductLists,
		ProductStock:          m.ProductStock,
		ProductSearch:         m.ProductSearch,
		ProductStats:          m.ProductStats,
		ProductHousehold:      m.ProductHousehold,
		ProductDigest:         m.ProductDigest,
		OpenFoodFactsCache:    m.OpenFoodFactsCache,
		Users:                 m.Users,
		Households:            m.Households,
		Invitations:           m.Invitations,
		StorageLocations:      m.StorageLocations,
		HouseholdCategories:   m.HouseholdCategories,
		Webhooks:              m.Webhooks,
		PATs:                  m.PATs,
		TOTPs:                 m.TOTPs,
		RecipeCaches:          m.RecipeCaches,
		Recipes:               m.Recipes,
		MealPlans:             m.MealPlans,
		Savings:               m.Savings,
		Notifications:         m.Notifications,
		Streaks:               m.Streaks,
		ExpiryScan:            m.ExpiryScan,
		CalendarTokens:        m.CalendarTokens,
		PantryShareTokens:     m.PantryShareTokens,
		HouseholdIntegrations: m.HouseholdIntegrations,
		ShoppingListSyncRefs:  m.ShoppingListSyncRefs,
	}
}
