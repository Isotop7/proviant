// util contains helper functions and generic vars
package util

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	DefaultDateFormatParseStr       = "2006-01-02"
	DefaultDateFormatMonthStr       = "2006-01"
	RequestHeaderContentType        = "Content-Type"
	RequestHeaderContentDisposition = "Content-Disposition"

	// Gin context keys
	ContextKeyLogger                 = "logger"
	ContextKeyRepos                  = "repos"
	ContextKeyDBHandle               = "dbHandle"
	ContextKeyNotificationController = "notificationController"
	ContextKeyProviantConfig         = "proviantConfig"
	ContextKeyUserID                 = "userID"
	ContextKeyRequestID              = "requestID"
	ContextKeyCSPNonce               = "cspNonce"
	ContextKeyCSRFToken              = "csrfToken"
	ContextKeyHouseholdID            = "householdID"
	ContextKeyLanguage               = "language"

	// Database query wrappers
	QueryId                     = "id = ?"
	QueryHouseholdId            = "household_id = ?"
	QueryUserId                 = "user_id = ?"
	QueryWebhookId              = "webhook_id = ?"
	WhereDeletedIsNotNull       = "deleted_at IS NOT NULL"
	WhereDeletedIsNull          = "deleted_at IS NULL"
	WhereRemovalReasonUnclaimed = "(removal_reason IS NULL OR removal_reason = '')"

	// Mail digest
	LabelMailDigest       = "mailDigest"
	LabelMailDigestDot    = "mail_digest"
	LabelMailDigestPascal = "MailDigest"
	RouteUnsubscribe      = "/web/unsubscribe"
	RoutePantryShareView  = "/web/share/pantry"

	// Password reset
	RouteAuth           = "/web/auth"
	RouteForgotPassword = "/web/forgot-password"
	RouteResetPassword  = "/web/reset-password" //nolint:gosec // G101: route path constant, not a credential

	// Health probes and metrics
	RouteHealth      = "/health"
	RouteHealthReady = "/health/ready"
	RouteMetrics     = "/metrics"

	// Prometheus metric labels. These are the complete label sets of the
	// worker and provider metrics: a value outside these lists would create a
	// new time series, so they live here as constants instead of literals.
	WorkerNotificationDispatch = "notification_dispatch"
	WorkerInvitationRetry      = "invitation_retry"
	WorkerMailDigest           = "mail_digest"
	WorkerMonthlyWasteReport   = "monthly_waste_report"
	WorkerStreakUpdates        = "streak_updates"
	WorkerTelegramPoller       = "telegram_poller"
	WorkerBackup               = "backup"
	WorkerOffDumpImport        = "offdump_import"

	ProviderEmail    = "email"
	ProviderNtfy     = "ntfy"
	ProviderTelegram = "telegram"
	ProviderWebPush  = "webpush"

	// ContentClassTable narrows a page to the measure the screen sheets give
	// the table screens, where the columns need a readable line length.
	ContentClassTable = "app__content--table"

	// Consumption rate estimation
	ConsumptionHistoryWindowDays = 90
	ConsumptionMinSamples        = 2
	// ConsumptionMinSpanDays is the minimum observed time between the
	// first and last consumed sample required to produce a "per week"
	// estimate. Below this, the perWeek denominator (spanDays/7) is
	// not stable enough to label as a weekly rate.
	ConsumptionMinSpanDays    = 7
	ConsumptionSpanFloorDays  = 1
	ConsumptionSourceRate     = "consumption_rate"
	ConsumptionSourceMinStock = "min_stock"
	ConsumptionSourceNone     = "none"

	// UseFirstProductsLimit is how many products the "use me first" list
	// carries. The list answers "what do we eat next" for the whole pantry,
	// so it shows the head of the order, not every row.
	UseFirstProductsLimit = 10

	// FrequentProductMinPurchases is how often a household must have bought a
	// product before it counts as a staple. A product bought once is not a
	// staple, it is a one-off.
	FrequentProductMinPurchases = 2

	// FrequentProductLimit is how many staples the "frequently bought" strip
	// carries. The strip is a row of chips, not a list, so it shows the head
	// of the order.
	FrequentProductLimit = 8

	// MaxProductListOffset bounds the offset a product list may be read at. An
	// offset skips rows the database has to walk past, so a household that
	// holds far more products than any of them is not a thing; the bound keeps
	// a request from asking for a window nobody can reach.
	MaxProductListOffset = 1000000

	// Waste analytics period identifiers
	PeriodValueMonth    = "month"
	PeriodValue3Months  = "3months"
	PeriodValue6Months  = "6months"
	PeriodValue12Months = "12months"

	// CSV import column names. The canonical set mirrors the export header
	// (see api/v1/export.go) so export → import round-trips by construction.
	// The quantity column counts the packs of a product and the pack_size
	// column states the size of one pack.
	CsvColumnName            = "name"
	CsvColumnBarcode         = "barcode"
	CsvColumnQuantity        = "quantity"
	CsvColumnPackSize        = "pack_size"
	CsvColumnCategory        = "category"
	CsvColumnStorageLocation = "storage_location"
	CsvColumnExpiryDate      = "expiry_date"
	CsvColumnAddedAt         = "added_at"

	// CsvImportTemplateFilename is the attachment name of the download template
	CsvImportTemplateFilename = "proviant-import-template.csv"

	// CsvImportMaxRows bounds a single import request. Exceeding it rejects the
	// whole request instead of truncating it silently.
	CsvImportMaxRows = 5000

	// CsvImportMaxNewLocations bounds how many storage locations one import may
	// bring into existence. Storage locations are permanent rows that the
	// products list, home and product-detail renders all load without a LIMIT,
	// so an uncapped import permanently degrades every later page load. A real
	// pantry is a handful of names; this leaves ample headroom.
	CsvImportMaxNewLocations = 50

	// CsvImportMaxBarcodeLength / CsvImportMinBarcodeLength bound accepted
	// barcodes. GTIN-14 is the widest common code; the lower bound rejects
	// obvious junk.
	CsvImportMaxBarcodeLength = 14
	CsvImportMinBarcodeLength = 8

	// CsvImportBarcodePattern restricts an imported barcode to the characters
	// that are safe in a database round-trip and in the path of the outbound
	// Open Food Facts request. It mirrors the sanitisation
	// OpenFoodFactsAPIController.DownloadImage already applies, so a CSV cell
	// cannot steer that request at another endpoint.
	CsvImportBarcodePattern = "^[A-Za-z0-9_-]+$"

	// BulkCreateMaxItems bounds how many products one batch-scan submission may
	// carry. Exceeding it rejects the whole request instead of truncating it
	// silently, mirroring CsvImportMaxRows for the CSV import.
	BulkCreateMaxItems = 100

	// CsvImportMultipartSlackBytes is added to the configured upload cap before
	// the request body is capped with http.MaxBytesReader, so the file part can
	// be exactly MaxUploadSizeMB without the multipart envelope tripping the
	// transport-level limit.
	CsvImportMultipartSlackBytes = 1 << 20

	// CsvImportOpenFoodFactsLookups bounds how many rows of one import may fall
	// back to a live Open Food Facts request. A CSV of barcode-only rows would
	// otherwise fan out into one outbound call per row, serially, and a single
	// upload could pin the request for hours. Rows past the budget are rejected
	// with fmtImportOffBudget instead of being fetched.
	CsvImportOpenFoodFactsLookups = 20

	// CsvImportOpenFoodFactsBudget bounds the wall-clock time one import may
	// spend on live Open Food Facts lookups. Zero means unbounded.
	CsvImportOpenFoodFactsBudget = 10 * time.Second

	// Recipe API providers
	RecipeProviderThemealDB = "themealdb"
	RecipeProviderMealie    = "mealie"
	RecipeProviderTandoor   = "tandoor"

	// Recipe import from a URL. The limits are package constants and not
	// configuration keys: a key that defaults to zero would make
	// ValidateServerConfiguration reject every existing config.yaml that
	// predates it.
	RecipeImportTimeoutSeconds = 20

	// RecipeImportMaxResponseBytes caps the page one import reads. The HTTP
	// timeout bounds the duration of a request, not its size, so a page that
	// streams without an end would otherwise fill memory.
	RecipeImportMaxResponseBytes = 2 << 20

	// RecipeImportMaxIngredients mirrors the binding of
	// apiModel.CreateRecipeRequest.ingredients: a draft with more rows would
	// be refused by the save that follows it.
	RecipeImportMaxIngredients = 100

	// RecipeImportMaxNameRunes and RecipeImportMaxPortionRunes mirror the
	// bindings of apiModel.RecipeIngredientInput.name and .portion.
	RecipeImportMaxNameRunes    = 255
	RecipeImportMaxPortionRunes = 40

	// RecipeImportMaxTextRunes caps the description and the instructions of a
	// draft. Neither field carries a binding limit, so a page with a huge
	// article would otherwise be stored as it stands.
	RecipeImportMaxTextRunes = 8000

	// RecipeImportMaxServings caps the servings a draft may state. A page can
	// carry any number, and a number the editor cannot show is a number the
	// user cannot check.
	RecipeImportMaxServings = 10000

	// RecipeImportMaxRedirects bounds the redirect chain one import follows.
	RecipeImportMaxRedirects = 5

	// RecipeImportUserAgent identifies the server to the pages it imports.
	RecipeImportUserAgent = "Proviant recipe import"

	// DefaultTheMealDBRecipeAPIURL is the public TheMealDB endpoint. It MUST
	// stay in sync with viper.SetDefault("recipe_api.url", …) in
	// src/proviant.go: the recipe URL validator compares a self-hosted
	// provider's configured URL against this host to keep the operator's API
	// key off the public API, and a drifted copy would silently reopen the leak.
	DefaultTheMealDBRecipeAPIURL = "https://www.themealdb.com/api/json/v1/1"

	// RetiredTokenPassword is the tokenPassword value that released config
	// templates used to ship. It is public, so validation refuses to start
	// with it: anyone who knows it can forge a session token for any user.
	RetiredTokenPassword = "secret key" //nolint:gosec // G101: published placeholder being rejected, not a credential

	// TwoFactorEncryptionKeyBytes is the required length of the decoded
	// server.twoFactor.encryptionKey. It matches the AES-256 key size.
	TwoFactorEncryptionKeyBytes = 32

	// RetiredTwoFactorEncryptionKey is the server.twoFactor.encryptionKey value
	// the config templates ship. It is public, so validation refuses to start
	// with it: anyone who knows it could decrypt a TOTP secret from a database
	// dump and mint codes for every enrolled account.
	RetiredTwoFactorEncryptionKey = "cHJvdmlhbnQtZGVmYXVsdC10b3RwLWtleS0wMDAwMDA=" //nolint:gosec // G101: published placeholder being rejected, not a credential

	// PublishedMariaDBUserPassword is the database password the Docker compose
	// file falls back to for the proviant user. It is public, so the server
	// warns about it at startup: anyone who knows it can read and write the
	// household data in the database. It MUST stay in sync with the fallback
	// in docker-compose.mariadb.yaml — a drifted copy would silence the
	// warning.
	PublishedMariaDBUserPassword = "localdev" //nolint:gosec // G101: published placeholder being warned about, not a credential

	// PublishedMariaDBRootPassword is the root password the Docker compose
	// file falls back to. It is public, and it reaches every schema of the
	// server, so the warning names it even though the app never sees it. It
	// MUST stay in sync with the fallback in docker-compose.mariadb.yaml.
	PublishedMariaDBRootPassword = "localdev-root" //nolint:gosec // G101: published placeholder being warned about, not a credential

	// TemplateMariaDBPassword is the database password the MariaDB config
	// template ships. It is public, so the server warns about it at startup for
	// the same reason. It MUST stay in sync with
	// src/config.yaml.mariadb.tmpl.
	TemplateMariaDBPassword = "password" //nolint:gosec // G101: published placeholder being warned about, not a credential

	// MariaDBComposeFile and MariaDBTemplateFile name the files that publish
	// database passwords. The warning quotes them so the operator knows which
	// file to change.
	MariaDBComposeFile  = "docker-compose.mariadb.yaml"
	MariaDBTemplateFile = "src/config.yaml.mariadb.tmpl"

	// DefaultTwoFactorIssuer is the account name prefix shown in the
	// authenticator app when server.twoFactor.issuer is left empty.
	DefaultTwoFactorIssuer = "Proviant"

	// DefaultTwoFactorRecoveryCodeCount is the number of recovery codes issued
	// when server.twoFactor.recoveryCodeCount is left unset.
	DefaultTwoFactorRecoveryCodeCount = 10

	// Route labels for the two-factor authentication endpoints
	RouteUserTOTP        = "/totp"
	RouteUserTOTPConfirm = "/totp/confirm"
	RouteUserTOTPDisable = "/totp/disable"
	RouteAuthTOTPSetup   = "/auth/totp/setup/confirm"

	// Receipt scan (issue #61)
	ReceiptOCRProviderOpenAI  = "openai"
	ContextKeyReceiptCtrl     = "receiptController"
	ReceiptScanDefaultTimeout = 120

	// DefaultMaxUploadSizeMB mirrors the viper default for
	// server.maxUploadSizeMB (proviant.go). Used as a fallback where a zero or
	// negative configured value would otherwise disable the upload size check.
	DefaultMaxUploadSizeMB = 5

	// ReceiptScanMultipartSlackBytes is added to the configured upload cap
	// before the receipt scan request body is capped with http.MaxBytesReader,
	// so the image part can be exactly MaxUploadSizeMB without the multipart
	// envelope tripping the transport-level limit.
	ReceiptScanMultipartSlackBytes = 1 << 20

	// ReceiptBulkMaxItems bounds one bulk-create request. The review UI sends
	// what one receipt photo plausibly contains; a client is never expected to
	// send hundreds of items in a single call.
	ReceiptBulkMaxItems = 100

	// ReceiptBulkMaxBodyBytes caps the JSON body of one bulk-create request
	// with http.MaxBytesReader before binding. Worst-case math per item: the
	// draft field caps sum to 334 bytes (name 200, categories 100, unit 20,
	// barcode 14), but encoding/json escapes `<`, `>`, `&`, `"` and control
	// characters as \uXXXX, turning each such byte into 6 — so a fully-maxed
	// item whose payload is all-escapable expands to ~2.2KB. Budget 4KB per
	// item to cover that expansion plus per-item JSON syntax, and one extra
	// 4KB for the top-level JSON envelope. Without the transport-level cap,
	// 100 items × unbounded string fields are fully buffered in memory
	// before any per-item clamp runs.
	ReceiptBulkMaxBodyBytes = ReceiptBulkMaxItems*4096 + 4096

	// ReceiptScanMaxTokens bounds the VLM completion. 100 items at ~50 tokens
	// each exceed the previous flat 2000, which truncated large receipts
	// mid-array before parsing ever saw the full output.
	ReceiptScanMaxTokens = 5000

	// ReceiptItem limits for VLM output validation
	ReceiptItemMaxNameLength = 200
	// ReceiptItemMaxCategoriesLength bounds the free-text categories field of
	// a bulk-created product. Receipt scans emit short comma lists; the cap
	// exists so a direct API client cannot push an unbounded string to the DB.
	ReceiptItemMaxCategoriesLength = 100
	ReceiptItemMaxPrice            = 100000.0

	// MinProductQuantity is the smallest pack count a product may hold: a
	// product always holds at least one pack.
	MinProductQuantity = 1
	// MaxProductQuantity bounds the pack count of a product, on every path
	// that writes one: a create, a patch, a bulk create and a receipt scan
	// all read the same bound, so a count cannot enter the database from one
	// path that another path would have refused.
	MaxProductQuantity = 999

	// OfflineSyncIDMaxLength bounds both the client sync id that makes a queued
	// create idempotent and the client mutation id that makes a queued amount
	// delta idempotent. Both are indexed columns, and GORM maps an indexed Go
	// string to varchar(191) on MySQL/MariaDB, so an unbounded value overflows
	// the column at insert time and surfaces as a 500 instead of a 400. Clients
	// emit a UUID, which is 36 characters.
	OfflineSyncIDMaxLength = 191

	// OfflineSyncIDEchoLength bounds the client sync id echoed back inside a
	// failed sync result. The failure reason only has to identify the item for
	// a human reading the report, so the full up-to-191-byte id is not needed.
	OfflineSyncIDEchoLength = 64

	// ProductMutationClaimTTL bounds how long an applied clientMutationId is
	// remembered. It has to outlive the window in which the outbox can still
	// replay that delta: a parked change stays retryable until the user clears
	// it, so days rather than the five-attempt ceiling of a live drain.
	ProductMutationClaimTTL = 30 * 24 * time.Hour

	ShoppingListProviderBring              = "bring"
	ShoppingListProviderTodoist            = "todoist"
	ShoppingListProviderNoop               = "noop"
	DefaultShoppingListSyncIntervalMinutes = 15

	// The intervals a recurring shopping list item may carry. The calendar
	// arithmetic that turns one into a date lives in date.go.
	RecurrenceIntervalWeekly      = "weekly"
	RecurrenceIntervalFortnightly = "fortnightly"
	RecurrenceIntervalMonthly     = "monthly"

	// RecurrenceMissLimit is how many cycles in a row may come due without a
	// purchase before the recurrence pauses itself.
	RecurrenceMissLimit = 3

	// Scheduled household backup defaults. The target is a local directory
	// because backup files carry household data in cleartext; the operator is
	// responsible for where it points and who can read it.
	DefaultBackupIntervalHours = 24
	DefaultBackupDirectory     = "data/backups"
	DefaultBackupRetention     = 7

	// DefaultRestoreMaxUploadSizeMB bounds a restore upload. A full household
	// backup is much larger than an ordinary request body, so it must not share
	// server.maxUploadSizeMB (5 MB), which would reject a legitimate restore.
	DefaultRestoreMaxUploadSizeMB = 50

	// BackupFilePrefix is the filename prefix of scheduled backup documents.
	// Retention pruning matches on it, so renaming it orphans old files.
	BackupFilePrefix                      = "proviant-backup-"
	DefaultShoppingListSyncTimeoutSeconds = 15

	// BackupDocumentTimestampLayout is the timestamp a backup document's
	// name carries. The name is the only record of when a document was
	// written that survives a copy of the backup directory, so the drill
	// reads the age from it rather than from the file's modification time.
	BackupDocumentTimestampLayout = "20060102T150405.000Z"
	DefaultTodoistAPIBaseURL      = "https://api.todoist.com/rest/v2"
	DefaultBringAPIBaseURL        = "https://api.getbring.com/rest/v2"
	SyncRefStatusSynced           = "synced"
	SyncRefStatusPending          = "pending"
	SyncRefStatusOrphaned         = "orphaned"

	// BackupRestoreMaxProducts and BackupRestoreMaxStorageLocations bound one
	// restore. The upload cap already bounds bytes, but tiny rows can still fan
	// out into hundreds of thousands of inserts inside one transaction.
	BackupRestoreMaxProducts         = 50000
	BackupRestoreMaxStorageLocations = 5000

	// DefaultBackupStopWaitSeconds bounds Stop(): filesystem writes cannot be
	// canceled reliably, so shutdown waits briefly instead of hanging forever.
	DefaultBackupStopWaitSeconds = 5

	// Archived product retention (issue #455). RetentionDays = 0 keeps every
	// archived product, which is the default and the behaviour before this
	// setting existed. A positive value hard-deletes soft-deleted products
	// older than that many days once per day.
	DefaultProductsRetentionDays = 0

	// MinProductsRetentionDays is the shortest window the purge accepts. It
	// tracks ConsumptionHistoryWindowDays: the consumption-rate estimate reads
	// archived products over that window and the monthly waste report compares
	// against the previous month, so a shorter retention would silently
	// degrade both.
	MinProductsRetentionDays = ConsumptionHistoryWindowDays

	// ProductsPurgeIntervalHours is how often the archived-product purge runs.
	ProductsPurgeIntervalHours = 24

	// BackupDrillCommand is the subcommand that restores the newest backup
	// into a throwaway database and reports whether it still matches.
	BackupDrillCommand = "backup-drill"

	// DefaultBackupDrillTimeoutMinutes bounds the restore of one household.
	// A restore of a large household takes minutes; a restore that hangs
	// forever would block the scheduled job it runs in.
	DefaultBackupDrillTimeoutMinutes = 10

	// BackupDrillScratchPrefix names the temporary directory the drill's
	// scratch database lives in. The drill removes the directory when it is
	// done, on success and on failure.
	BackupDrillScratchPrefix = "proviant-backup-drill-"

	// BackupDrillScratchFilename is the name of the scratch database inside
	// the drill's temporary directory.
	BackupDrillScratchFilename = "drill.db"

	// BackupDrillHouseholdName is the household the drill creates in the
	// scratch database. A document that names its household replaces it.
	BackupDrillHouseholdName = "Backup drill"

	// BackupDrillAdminName and BackupDrillAdminMail are the account the drill
	// falls back to when a document names no members: every restored product
	// then belongs to it.
	BackupDrillAdminName = "backup-drill"
	BackupDrillAdminMail = "backup-drill@example.invalid"

	// OpenFoodFacts bulk dump import (issue #412). The dump is OFF's full
	// nightly JSONL export; deltas are the daily change files OFF publishes for
	// a rolling window. This is distinct from open_food_facts_caches, which
	// caches individual live API responses.
	OpenFoodFactsDumpURL       = "https://static.openfoodfacts.org/data/openfoodfacts-products.jsonl.gz"
	OpenFoodFactsDeltaIndexURL = "https://static.openfoodfacts.org/data/delta/index.txt"
	OpenFoodFactsDeltaBaseURL  = "https://static.openfoodfacts.org/data/delta/"

	// OffDumpDBFilename is the SQLite dump file used when dumpDatabase is empty.
	// It lives beside the main database and is deliberately excluded from
	// household backups, which only carry household data.
	OffDumpDBFilename = "data/off_dump.db"

	// OffDumpDefaultDatabase names the dump store when dumpDatabase is unset: the
	// MariaDB schema, or data/<name>.db on SQLite. It is separate from the main
	// schema so its lifecycle (bulk import, truncate) never touches household
	// data. The app never creates the schema.
	OffDumpDefaultDatabase = "off_dump"

	// OffDumpStagingDir is where the full dump is staged before import, so an
	// interrupted import resumes from disk instead of re-downloading. It holds
	// the multi-gigabyte .part/.ready file and must sit on a volume with room
	// for both the staging file and the growing dump store.
	OffDumpStagingDir = "data"

	// OffDumpStagingSuffix is appended to the dump store's name for the staged
	// download; the in-progress download gets a .part suffix and the completed
	// one a .ready suffix.
	OffDumpStagingSuffix = ".jsonl.gz"

	// OffDumpStagingPartSuffix marks an in-progress staging download, resumable
	// from its current size.
	OffDumpStagingPartSuffix = ".part"

	// OffDumpStagingReadySuffix marks a fully staged download awaiting import.
	OffDumpStagingReadySuffix = ".ready"

	// OpenFoodFactsDumpBatchSize is the number of parsed products buffered
	// before one upsert transaction. Large enough to amortize the transaction,
	// small enough to bound memory against multi-megabyte dump lines.
	OpenFoodFactsDumpBatchSize = 1000

	// OpenFoodFactsDumpCheckIntervalHours is how often the worker wakes to
	// decide whether the dump is expired or new deltas exist.
	OpenFoodFactsDumpCheckIntervalHours = 6

	// OpenFoodFactsDumpStopWaitSeconds bounds shutdown while a download or
	// import is in flight.
	OpenFoodFactsDumpStopWaitSeconds = 10

	// DefaultOpenFoodFactsDumpExpiryDays is the full re-download cadence.
	DefaultOpenFoodFactsDumpExpiryDays = 7

	// DefaultOpenFoodFactsDeltaWindowDays bounds how many days of delta files
	// are considered. OFF publishes the previous ~14 days.
	DefaultOpenFoodFactsDeltaWindowDays = 14

	// OffDump state keys.
	OffDumpStateLastFullImport = "last_full_import"
	OffDumpStateLastDeltaEnd   = "last_delta_end_unix"

	// OffDump state keys describing the in-flight full import, so a restart can
	// resume the download and the import instead of starting over.
	OffDumpStateFullImportURL          = "full_import_url"
	OffDumpStateFullImportETag         = "full_import_etag"
	OffDumpStateFullImportLastModified = "full_import_last_modified"
	OffDumpStateFullImportRecords      = "full_import_records"

	// CountModelCutover names the cutover to the count model, the change that
	// replaced the amount and the unit of a product by a count of packs. It
	// marks the savings records written before that change.
	CountModelCutover = "count_model"
)

// CsvImportColumnAliases maps an accepted alternative column header to its
// canonical name. The issue's proposed column list used `product_name` and
// `categories`; rather than a second contract, those become aliases of the
// export header's names. `added_at` is listed so it is recognised (and then
// ignored — GORM owns CreatedAt) instead of silently treated as an unknown
// column. A header of the pre-count-model format is not aliased: it is
// rejected by the importer, because its quantity column held a net content
// and would land as a pack count.
var CsvImportColumnAliases = map[string]string{
	"product_name":           CsvColumnName,
	CsvColumnName:            CsvColumnName,
	CsvColumnQuantity:        CsvColumnQuantity,
	CsvColumnPackSize:        CsvColumnPackSize,
	"packsize":               CsvColumnPackSize,
	"categories":             CsvColumnCategory,
	CsvColumnCategory:        CsvColumnCategory,
	"location":               CsvColumnStorageLocation,
	"storage":                CsvColumnStorageLocation,
	CsvColumnStorageLocation: CsvColumnStorageLocation,
	"expiry":                 CsvColumnExpiryDate,
	"expires":                CsvColumnExpiryDate,
	CsvColumnExpiryDate:      CsvColumnExpiryDate,
	CsvColumnBarcode:         CsvColumnBarcode,
	CsvColumnAddedAt:         CsvColumnAddedAt,
}

// CsvLegacyColumnHeaders are the headers of a file written before products
// were counted in packs. Such a file states a net content where the current
// format states a pack count, so the importer refuses it instead of reading a
// net content of 500 as 500 packs.
var CsvLegacyColumnHeaders = []string{"unit", "amount"}

// RecurrenceIntervals are the intervals a recurring shopping list item may
// carry, in the order the UI offers them.
var RecurrenceIntervals = []string{RecurrenceIntervalWeekly, RecurrenceIntervalFortnightly, RecurrenceIntervalMonthly}

// IsRecurrenceInterval reports whether the value names one of them.
func IsRecurrenceInterval(interval string) bool {
	return slices.Contains(RecurrenceIntervals, interval)
}

// OffDumpSQLiteFilename resolves the SQLite dump store for a configured
// dumpDatabase. A bare name lives beside the main database as data/<name>.db;
// a value that names a path is used verbatim, matching database.sqlite.filepath.
// An empty name falls back to OffDumpDBFilename.
func OffDumpSQLiteFilename(databaseName string) string {
	if databaseName == "" {
		return OffDumpDBFilename
	}
	if filepath.Base(databaseName) != databaseName {
		return databaseName
	}
	return filepath.Join(filepath.Dir(OffDumpDBFilename), databaseName+".db")
}

// OffDumpStagingFilename is the staged download's base name, derived from the
// dump store's name so each store resumes its own .part/.ready files.
func OffDumpStagingFilename(databaseName string) string {
	if databaseName == "" {
		return OffDumpDefaultDatabase + OffDumpStagingSuffix
	}
	return filepath.Base(databaseName) + OffDumpStagingSuffix
}

// IsHTTPSBaseURL reports whether the deployment's public URL is reached over
// TLS. The server itself never terminates TLS — it always listens on plain
// HTTP and a reverse proxy in front of it does the encryption — so the scheme
// of the configured base URL is the only statement about the transport to the
// browser. It decides whether a cookie may carry the Secure attribute: a
// plain-HTTP deployment must not set it, or the browser drops the cookie and
// every state-changing request fails.
func IsHTTPSBaseURL(baseURL string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://")
}

// PublishedMariaDBPasswordSource names the file that publishes the given
// database password, or an empty string when the password is none of the
// published ones. The source tells the operator which file to change. The
// published root password is deliberately absent: the app never authenticates
// with it, so a match on it would name a password the compose file does not
// publish for the app user.
func PublishedMariaDBPasswordSource(password string) string {
	switch password {
	case PublishedMariaDBUserPassword:
		return MariaDBComposeFile
	case TemplateMariaDBPassword:
		return MariaDBTemplateFile
	}
	return ""
}

// StripURLCredentials returns the URL without the credentials it carries. A
// URL a member pasted may hold a password, and such a URL must not reach a
// stored record that every member of the household can read. A URL that does
// not parse is returned unchanged.
func StripURLCredentials(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	parsed.User = nil
	return parsed.String()
}
