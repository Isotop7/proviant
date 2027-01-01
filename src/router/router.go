// router contains the gin router definitions and maps requests to handlers
package router

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Isotop7/proviant/api"
	"github.com/Isotop7/proviant/api/auth"
	"github.com/Isotop7/proviant/api/common"
	"github.com/Isotop7/proviant/api/onboarding"
	v1 "github.com/Isotop7/proviant/api/v1"
	"github.com/Isotop7/proviant/assets"
	"github.com/Isotop7/proviant/controllers"
	dbcontroller "github.com/Isotop7/proviant/controllers/database"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/models/configuration"
	"github.com/Isotop7/proviant/templates"
	"github.com/Isotop7/proviant/util"
	"github.com/Isotop7/proviant/web"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

type zerologWriter struct {
	logger *zerolog.Logger
	level  zerolog.Level
}

func (w zerologWriter) Write(p []byte) (n int, err error) {
	msg := strings.TrimRight(string(p), "\n")
	w.logger.WithLevel(w.level).Msg(msg)
	return len(p), nil
}

// mustInitJWT creates and fully initializes a GinJWTMiddleware; panics on any error.
func mustInitJWT(
	logger *zerolog.Logger,
	config *configuration.ProviantConfiguration,
	db *gorm.DB,
	repos *dbcontroller.RepositoryContainer,
	authorizatorFunc func(data any, ctx *gin.Context) bool,
	unauthorizedFunc func(ctx *gin.Context, code int, message string),
) *jwt.GinJWTMiddleware {
	middleware, err := JWTMiddleware(config, db, repos, authorizatorFunc, unauthorizedFunc)
	if err != nil {
		logger.Error().Msg(err.Error())
		panic(err.Error())
	}
	if err := middleware.MiddlewareInit(); err != nil {
		logger.Error().Msg(err.Error())
		panic(err.Error())
	}
	return middleware
}

// SetupRouter creates the gin engine and associated middleware
func SetupRouter(logger *zerolog.Logger, proviantConfiguration *configuration.ProviantConfiguration, dbHandle *gorm.DB, repos *dbcontroller.RepositoryContainer, offacntrl *controllers.OpenFoodFactsAPIController, notificationController *controllers.NotificationController, ocrController *controllers.OCRControllerImpl) *gin.Engine {
	InitRateLimits(proviantConfiguration.Server.RateLimit)

	if proviantConfiguration.Server.Debug {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	gin.DefaultWriter = zerologWriter{logger: logger, level: zerolog.DebugLevel}
	gin.DefaultErrorWriter = zerologWriter{logger: logger, level: zerolog.WarnLevel}

	// Generate new gin instance
	engine := gin.New()

	if len(proviantConfiguration.Server.TrustedProxies) > 0 {
		if err := engine.SetTrustedProxies(proviantConfiguration.Server.TrustedProxies); err != nil {
			logger.Fatal().Err(err).Msg("Failed to set trusted proxies")
		}
	} else {
		if err := engine.SetTrustedProxies(nil); err != nil {
			logger.Fatal().Err(err).Msg("Failed to set trusted proxies")
		}
	}

	if proviantConfiguration.Server.MetricsEnabled {
		engine.Use(MetricsMiddleware())
		RegisterDatabaseCollector(dbHandle, logger)
	}

	engine.Use(ZerologMiddleware(logger), gin.Recovery())

	// Setup cors
	corsConfig := cors.DefaultConfig()
	// Check if any origin is allowed or set list
	if proviantConfiguration.Server.CORS.AllowAllOrigins {
		corsConfig.AllowAllOrigins = true
		logger.Info().Msg("Allowed all CORS origins")
	} else {
		corsConfig.AllowAllOrigins = false
		corsConfig.AllowOrigins = proviantConfiguration.Server.CORS.AllowedOrigins
		logger.Info().Msgf("Allowed CORS origins: %s", strings.Join(proviantConfiguration.Server.CORS.AllowedOrigins, "; "))
	}
	corsConfig.AllowCredentials = true
	engine.Use(cors.New(corsConfig))

	// Setup security headers
	engine.Use(SecurityHeadersMiddleware(proviantConfiguration))

	// CSRF protection: double-submit cookie pattern for browser clients
	engine.Use(CSRFMiddleware(proviantConfiguration))

	// RequestID middleware - must run before other context injectors
	engine.Use(RequestIDMiddleware(logger))

	// Database
	engine.Use(func(ctx *gin.Context) {
		ctx.Set(util.ContextKeyDBHandle, dbHandle)
		ctx.Next()
	})

	// Repository container
	engine.Use(func(ctx *gin.Context) {
		ctx.Set(util.ContextKeyRepos, repos)
		ctx.Next()
	})

	// OpenFoodFactsAPI Controller
	engine.Use(func(ctx *gin.Context) {
		ctx.Set("offacntrl", offacntrl)
		ctx.Next()
	})

	// Template cache
	engine.Use(func(ctx *gin.Context) {
		ctx.Set("templateCache", proviantConfiguration.TemplateCache)
		ctx.Next()
	})

	// Notification controller for invitation emails
	engine.Use(func(ctx *gin.Context) {
		ctx.Set(util.ContextKeyNotificationController, notificationController)
		ctx.Next()
	})

	// OCR controller for expiry date detection
	engine.Use(func(ctx *gin.Context) {
		ctx.Set("ocrController", ocrController)
		ctx.Next()
	})

	// Receipt scan controller for receipt photo line item extraction
	receiptCtrl := controllers.NewReceiptScanController(logger, &proviantConfiguration.OCR.Receipt)
	engine.Use(func(ctx *gin.Context) {
		ctx.Set(util.ContextKeyReceiptCtrl, receiptCtrl)
		ctx.Next()
	})

	// Proviant configuration for access in handlers
	engine.Use(func(ctx *gin.Context) {
		ctx.Set(util.ContextKeyProviantConfig, proviantConfiguration)
		ctx.Next()
	})

	// Recipe controller for recipe suggestions
	engine.Use(func(ctx *gin.Context) {
		recipeCtrl := controllers.NewRecipeController(
			proviantConfiguration.RecipeAPI,
			logger,
			dbHandle,
			proviantConfiguration.RecipeAPIDisabled,
		)
		ctx.Set("recipeController", recipeCtrl)
		ctx.Next()
	})

	jwtAPIMiddleware := mustInitJWT(logger, proviantConfiguration, dbHandle, repos, AuthorizatorNotUserAware, UnauthorizedAPIFunc)
	jwtAPIUserAwareMiddleware := mustInitJWT(logger, proviantConfiguration, dbHandle, repos, AuthorizatorUserAware, UnauthorizedAPIFunc)
	jwtFrontendMiddleware := mustInitJWT(logger, proviantConfiguration, dbHandle, repos, AuthorizatorNotUserAware, UnauthorizedFrontendFunc)
	jwtFrontendUserAwareMiddleware := mustInitJWT(logger, proviantConfiguration, dbHandle, repos, AuthorizatorUserAware, UnauthorizedFrontendFunc)

	// Wrap JWT middlewares with PAT support
	jwtAPIMiddlewareWithPAT := PATMiddleware(jwtAPIMiddleware)
	jwtAPIUserAwareMiddlewareWithPAT := PATMiddleware(jwtAPIUserAwareMiddleware)
	jwtAPIShoppingListAwareMiddlewareWithPAT := PATMiddleware(
		mustInitJWT(logger, proviantConfiguration, dbHandle, repos, AuthorizatorShoppingListItem, UnauthorizedAPIFunc),
	)

	// Map routes to handlers
	// /health is liveness, /health/ready is readiness — a database outage must
	// withdraw traffic, not trigger a restart loop.
	engine.GET(util.RouteHealth, common.GetHealth)
	engine.GET(util.RouteHealthReady, common.GetReadiness)

	if proviantConfiguration.Server.MetricsEnabled {
		logger.Warn().Str("path", util.RouteMetrics).Msg("Prometheus metrics are exposed without authentication; restrict network access to trusted scrapers")
		engine.GET(util.RouteMetrics, MetricsHandler(logger))
		logger.Info().Str("path", util.RouteMetrics).Msg("Prometheus metrics enabled")
	}

	// Favicon redirect
	engine.GET("/favicon.ico", func(ctx *gin.Context) {
		ctx.Redirect(http.StatusPermanentRedirect, "/assets/icons/favicon.ico")
	})

	// Authentication routes
	engine.POST("/auth/login", loginRateLimitMiddleware, jwtAPIMiddleware.LoginHandler)

	// Two-factor setup for a member of a household that requires a second
	// factor. The member has no session yet, so the password confirms the
	// request. It shares the login rate limiter, so the setup cannot be
	// brute-forced either.
	engine.POST(util.RouteAuthTOTPSetup, loginRateLimitMiddleware, auth.ConfirmTwoFactorSetup)

	// Signup routes
	engine.POST("/auth/signup", signupRateLimitMiddleware, auth.Signup)
	engine.POST("/auth/verify-email", auth.VerifyEmail)
	engine.POST("/auth/invite/accept", auth.AcceptInvitation)
	engine.POST("/auth/forgot-password", publicPasswordRateLimitMiddleware, auth.ForgotPassword)
	engine.POST("/auth/reset-password", publicPasswordRateLimitMiddleware, auth.ResetPassword)
	engine.GET("/auth/refresh_token", jwtAPIMiddleware.RefreshHandler)

	// Logout route (requires authentication)
	logoutAuth := engine.Group("/auth")
	logoutAuth.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware())
	logoutAuth.POST("/logout", auth.Logout)

	// Public product routes
	publicProductAPI := engine.Group("/api/v1/products")
	publicProductAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	publicProductAPI.GET("", v1.WrapHandler(v1.GetProducts))
	publicProductAPI.GET("/archived", v1.WrapHandler(v1.GetArchivedProducts))
	publicProductAPI.GET("/expired", v1.WrapHandler(v1.GetExpired))
	publicProductMemberAPI := publicProductAPI.Group("")
	publicProductMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	publicProductMemberAPI.POST("", v1.WrapHandler(v1.CreateProduct))
	publicProductMemberAPI.POST("/bulkRestore", v1.WrapHandler(v1.BulkRestoreProducts))
	publicProductMemberAPI.POST("/bulkConsume", v1.WrapHandler(v1.BulkConsumeProducts))
	publicProductMemberAPI.POST("/bulkWaste", v1.WrapHandler(v1.BulkWasteProducts))
	publicProductMemberAPI.POST("/cook", v1.WrapHandler(v1.CookProducts))
	// Import is a write, so it inherits the household-role gate above. It must
	// not move to protectedProductAPI, which shares the path prefix. The rate
	// limiter keeps one upload from repeating its bounded Open Food Facts
	// lookups and full row insert back to back.
	publicProductMemberAPI.POST("/import", importRateLimitMiddleware, v1.WrapHandler(v1.ImportProducts))
	// Receipt scan sends the photo to an external vision endpoint and gets its
	// own limiter — cheap local expiry scans must not consume its budget.
	// Member-gated like the create path it feeds.
	publicProductMemberAPI.POST("/scan-receipt", receiptRateLimitMiddleware, v1.WrapHandler(v1.ScanReceipt))
	// Bulk create backs the receipt review UI: per-item processing, partial
	// success allowed. Do not confuse with the CSV import path above. Rate
	// limited: one call inserts up to util.ReceiptBulkMaxItems products.
	publicProductMemberAPI.POST("/bulk", bulkRateLimitMiddleware, v1.WrapHandler(v1.BulkCreateProducts))
	publicProductMemberAPI.POST("/sync-offline", offlineSyncRateLimitMiddleware, v1.WrapHandler(v1.SyncOfflineProducts))
	publicProductAPI.POST("/scan", scanRateLimitMiddleware, v1.WrapHandler(v1.ScanProduct))
	publicProductAPI.POST("/scan-date", v1.WrapHandler(v1.ScanExpiryDate))
	publicProductAPI.GET("/byBarcode/:barcode", v1.WrapHandler(v1.GetProductsByBarcode))
	publicProductAPI.GET("/openfoodfacts/:barcode", v1.WrapHandler(v1.GetOpenFoodFactsData))
	publicProductAPI.GET("/search", v1.WrapHandler(v1.SearchProducts))
	publicProductAPI.GET("/stats", v1.WrapHandler(v1.GetProductStats))
	publicProductAPI.GET("/summary", v1.WrapHandler(v1.GetProductSummary))
	publicProductAPI.GET("/frequently-bought", v1.WrapHandler(v1.GetFrequentlyBoughtProducts))
	publicProductAPI.GET("/export/products.csv", exportRateLimitMiddleware, v1.WrapHandler(v1.ExportProductsCSV))
	publicProductAPI.GET("/export/products.json", exportRateLimitMiddleware, v1.WrapHandler(v1.ExportProductsJSON))
	publicProductAPI.GET("/export/archive.csv", exportRateLimitMiddleware, v1.WrapHandler(v1.ExportArchiveCSV))
	publicProductAPI.GET("/export/full.json", exportRateLimitMiddleware, v1.WrapHandler(v1.ExportFullJSON))
	publicProductAPI.GET("/import/template.csv", v1.WrapHandler(v1.ImportTemplateCSV))
	// Full JSON restore replaces the household inventory, so it is admin-gated
	// even though it lives next to the member-level CSV import.
	restoreAdminAPI := publicProductAPI.Group("")
	restoreAdminAPI.Use(RequireHouseholdAdmin())
	restoreAdminAPI.POST("/restore/full.json", importRateLimitMiddleware, v1.WrapHandler(v1.RestoreFullJSON))

	// Protected user routes
	protectedUserAPI := engine.Group("/api/v1/user")
	protectedUserAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	protectedUserAPI.PATCH("", v1.WrapHandler(v1.UpdateUser))

	protectedUserAPI.POST("/password", passwordRateLimitMiddleware, v1.WrapHandler(v1.UpdateUserPassword))
	protectedUserAPI.GET("/notification-preferences", v1.WrapHandler(v1.GetUserNotificationPreferences))
	protectedUserAPI.POST("/notification-preferences", v1.WrapHandler(v1.UpdateUserNotificationPreferences))
	protectedUserAPI.GET("/receipt-scan-settings", v1.WrapHandler(v1.GetUserReceiptScanSettings))
	protectedUserAPI.POST("/receipt-scan-settings", v1.WrapHandler(v1.UpdateUserReceiptScanSettings))
	protectedUserAPI.GET("/dashboard-layout", v1.WrapHandler(v1.GetUserDashboardLayout))
	protectedUserAPI.PUT("/dashboard-layout", v1.WrapHandler(v1.UpdateUserDashboardLayout))
	protectedUserAPI.POST("/telegram-link-token", v1.WrapHandler(v1.GenerateTelegramLinkToken))
	protectedUserAPI.POST("/household/leave", v1.WrapHandler(v1.LeaveHousehold))
	protectedUserAPI.POST("/household/create", v1.WrapHandler(v1.CreateHousehold))
	protectedUserAPI.POST("/tokens", v1.WrapHandler(v1.CreateUserToken))
	protectedUserAPI.GET("/tokens", v1.WrapHandler(v1.ListUserTokens))
	protectedUserAPI.DELETE("/tokens/:id", v1.WrapHandler(v1.DeleteUserToken))

	// Two-factor authentication. The limiter keys on the user id, so a wrong
	// enrolment code cannot be sprayed across accounts from one address.
	protectedUserAPI.GET(util.RouteUserTOTP, v1.WrapHandler(v1.GetTOTPStatus))
	protectedUserAPI.POST(util.RouteUserTOTP, passwordRateLimitMiddleware, v1.WrapHandler(v1.StartTOTPEnrolment))
	protectedUserAPI.POST(util.RouteUserTOTPConfirm, passwordRateLimitMiddleware, v1.WrapHandler(v1.ConfirmTOTPEnrolment))
	protectedUserAPI.POST(util.RouteUserTOTPDisable, passwordRateLimitMiddleware, v1.WrapHandler(v1.DisableTOTP))

	// Onboarding routes (require authentication)
	onboardingAPI := engine.Group("/api/v1/onboarding")
	onboardingAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware())
	onboardingAPI.GET("/state", onboarding.GetOnboardingState)
	onboardingAPI.GET("/households", onboarding.GetAvailableHouseholds)
	onboardingAPI.PATCH("/profile", onboarding.UpdateOnboardingProfile)
	onboardingAPI.POST("/apply-household", onboarding.ApplyForHousehold)
	onboardingAPI.POST("/create-household", onboarding.CreateOnboardingHousehold)
	onboardingAPI.POST("/join-invite", onboarding.JoinOnboardingByInvite)
	onboardingAPI.POST("/complete", onboarding.CompleteOnboarding)

	// Streak routes
	streakAPI := engine.Group("/api/v1/streak")
	streakAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	streakAPI.GET("", v1.WrapHandler(v1.GetStreak))

	// Savings routes
	savingsAPI := engine.Group("/api/v1/savings")
	savingsAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	savingsAPI.GET("/stats", v1.WrapHandler(v1.GetSavingsStats))

	// Waste analytics routes
	wasteAPI := engine.Group("/api/v1/stats/waste")
	wasteAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	wasteAPI.GET("", v1.WrapHandler(v1.GetWasteAnalytics))

	// Recipe suggestion and saved recipe routes
	recipeAPI := engine.Group("/api/v1/recipes")
	recipeAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	recipeAPI.GET("/suggestions", recipesRateLimitMiddleware, v1.WrapHandler(v1.GetRecipeSuggestions))
	recipeAPI.GET("", v1.WrapHandler(v1.ListRecipes))
	recipeAPI.GET("/:id", v1.WrapHandler(v1.GetRecipe))
	recipeMemberAPI := recipeAPI.Group("")
	recipeMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	// The import route is static and registered before the /:id routes: it
	// shares the prefix with them and must not be read as an id.
	recipeMemberAPI.POST("/import", recipeImportRateLimitMiddleware, v1.WrapHandler(v1.ImportRecipeFromURL))
	recipeMemberAPI.POST("", v1.WrapHandler(v1.CreateRecipe))
	recipeMemberAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateRecipe))
	recipeMemberAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteRecipe))
	recipeMemberAPI.POST("/:id/cook", v1.WrapHandler(v1.CookRecipe))

	// Meal plan routes
	mealPlanAPI := engine.Group("/api/v1/mealplans")
	mealPlanAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	mealPlanAPI.GET("", v1.WrapHandler(v1.ListMealPlanEntries))
	mealPlanMemberAPI := mealPlanAPI.Group("")
	mealPlanMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	mealPlanMemberAPI.POST("", v1.WrapHandler(v1.CreateMealPlanEntry))
	mealPlanMemberAPI.POST("/shopping-list", v1.WrapHandler(v1.GenerateMealPlanShoppingList))
	mealPlanMemberAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateMealPlanEntry))
	mealPlanMemberAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteMealPlanEntry))

	// Notification routes
	notificationAPI := engine.Group("/api/v1/notifications")
	notificationAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	notificationAPI.GET("", v1.WrapHandler(v1.GetNotifications))
	notificationAPI.GET("/push/vapidPublicKey", v1.WrapHandler(v1.GetWebPushVAPIDPublicKey))
	notificationAPI.POST("/push/subscribe", v1.WrapHandler(v1.SubscribeWebPushNotifications))
	notificationAPI.DELETE("/push/subscribe", v1.WrapHandler(v1.UnsubscribeWebPushNotifications))

	// Household application routes
	householdAPI := engine.Group("/api/v1/household")
	householdAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	householdAPI.POST("/:id/apply", v1.WrapHandler(v1.ApplyForHousehold))
	householdAPI.GET("/applications", v1.WrapHandler(v1.GetHouseholdApplications))
	householdAPI.GET("/activity", v1.WrapHandler(v1.GetHouseholdActivity))
	householdAPI.GET("/settings", v1.WrapHandler(v1.GetHouseholdSettings))

	householdAdminAPI := householdAPI.Group("")
	householdAdminAPI.Use(RequireHouseholdAdmin())
	householdAdminAPI.POST("/applications/:id/approve", v1.WrapHandler(v1.ApproveHouseholdApplication))
	householdAdminAPI.POST("/applications/:id/reject", v1.WrapHandler(v1.RejectHouseholdApplication))
	householdAdminAPI.DELETE("/applications/:id", v1.WrapHandler(v1.CancelHouseholdApplication))
	householdAdminAPI.PATCH("/name", v1.WrapHandler(v1.UpdateHouseholdName))
	householdAdminAPI.PATCH("/settings", v1.WrapHandler(v1.UpdateHouseholdSettings))
	householdAdminAPI.PATCH("/two-factor", v1.WrapHandler(v1.UpdateHouseholdTwoFactorPolicy))
	householdAdminAPI.DELETE("/members/:userId", v1.WrapHandler(v1.RemoveHouseholdMember))
	householdAdminAPI.PATCH("/members/:userId/role", v1.WrapHandler(v1.UpdateHouseholdMemberRole))
	householdAdminAPI.POST("/invitations", v1.WrapHandler(v1.CreateInvitation))
	householdAdminAPI.GET("/invitations", v1.WrapHandler(v1.GetInvitations))
	householdAdminAPI.DELETE("/invitations/:id", v1.WrapHandler(v1.CancelInvitation))
	householdAdminAPI.GET("/integrations", v1.WrapHandler(v1.ListHouseholdIntegrations))
	householdAdminAPI.POST("/integrations/:provider", v1.WrapHandler(v1.CreateHouseholdIntegration))
	householdAdminAPI.PATCH("/integrations/:provider", v1.WrapHandler(v1.UpdateHouseholdIntegration))
	householdAdminAPI.DELETE("/integrations/:provider", v1.WrapHandler(v1.DeleteHouseholdIntegration))
	householdAdminAPI.POST("/integrations/:provider/test", v1.WrapHandler(v1.TestHouseholdIntegration))
	householdAdminAPI.POST("/integrations/:provider/sync", v1.WrapHandler(v1.SyncHouseholdIntegrationNow))

	// Storage location routes
	householdAPI.GET("/storage-locations", v1.WrapHandler(v1.ListStorageLocations))
	householdMemberAPI := householdAPI.Group("")
	householdMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	householdMemberAPI.POST("/storage-locations", v1.WrapHandler(v1.CreateStorageLocation))
	householdMemberAPI.PATCH("/storage-locations/:id", v1.WrapHandler(v1.UpdateStorageLocation))
	householdMemberAPI.DELETE("/storage-locations/:id", v1.WrapHandler(v1.DeleteStorageLocation))

	// Household category routes. The read is open to every member, the
	// writes to the admins and the members — the same split the storage
	// locations use.
	householdAPI.GET("/categories", v1.WrapHandler(v1.ListHouseholdCategories))
	householdMemberAPI.PATCH("/categories/:categoryKey", v1.WrapHandler(v1.UpdateHouseholdCategory))
	householdMemberAPI.PUT("/categories/order", v1.WrapHandler(v1.ReorderHouseholdCategories))

	// Admin user management routes
	adminAPI := engine.Group("/api/v1/admin/users")
	adminAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware(), RequireHouseholdAdmin())
	adminAPI.GET("", v1.WrapHandler(v1.GetHouseholdUsers))
	adminAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateHouseholdUser))
	adminAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteHouseholdUser))
	adminAPI.POST("/:id/reset-password", v1.WrapHandler(v1.AdminResetUserPassword))
	adminAPI.POST("/:id/reset-two-factor", v1.WrapHandler(v1.AdminResetUserTwoFactor))

	// Admin audit log route. RequireHouseholdAdmin gates the route and stamps
	// ContextKeyHouseholdID, which the handler passes to the repository so the
	// query is scoped to the caller's household.
	engine.GET("/api/v1/admin/audit-log", jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware(), RequireHouseholdAdmin(), v1.WrapHandler(v1.GetAuditLogs))

	// Protected product routes
	protectedProductAPI := engine.Group("/api/v1/products")
	protectedProductAPI.Use(jwtAPIUserAwareMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	protectedProductAPI.GET("/:id", v1.WrapHandler(v1.GetProduct))
	protectedProductAPI.GET("/:id/consumption-rate", v1.WrapHandler(v1.GetConsumptionRate))
	protectedProductAPI.GET("/:id/restock-suggestion", v1.WrapHandler(v1.GetRestockSuggestion))
	protectedProductMemberAPI := protectedProductAPI.Group("")
	protectedProductMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	protectedProductMemberAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateProduct))
	// PATCH merges the fields the request carries, PUT replaces the whole
	// product. A client that has not migrated sends a full body and expects
	// the absent fields to be cleared, so the old contract keeps a verb.
	protectedProductMemberAPI.PUT("/:id", v1.WrapHandler(v1.UpdateProductReplace))
	protectedProductMemberAPI.PATCH("/:id/quantity", v1.WrapHandler(v1.UpdateProductQuantity))
	// The endpoint moved from /amount to /quantity. The old path stays as an
	// alias so a client that has not migrated keeps working.
	protectedProductMemberAPI.PATCH("/:id/amount", v1.WrapHandler(v1.UpdateProductAmount)) //nolint:staticcheck // the alias is the point of the deprecated handler
	protectedProductMemberAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteProduct))
	protectedProductMemberAPI.POST("/:id/restore", v1.WrapHandler(v1.RestoreProduct))
	protectedProductMemberAPI.POST("/:id/expire", v1.WrapHandler(v1.SetExpireAt))
	protectedProductMemberAPI.POST("/:id/consume", v1.WrapHandler(v1.ConsumeProduct))
	protectedProductMemberAPI.POST("/:id/waste", v1.WrapHandler(v1.WasteProduct))
	protectedProductMemberAPI.POST("/:id/open", v1.WrapHandler(v1.OpenProduct))

	// Webhook routes
	webhookAPI := engine.Group("/api/v1/webhooks")
	webhookAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	webhookAPI.POST("", v1.WrapHandler(v1.CreateWebhook))
	webhookAPI.GET("", v1.WrapHandler(v1.ListWebhooks))
	webhookAPI.GET("/:id", v1.WrapHandler(v1.GetWebhook))
	webhookAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateWebhook))
	webhookAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteWebhook))
	webhookAPI.GET("/:id/deliveries", v1.WrapHandler(v1.GetWebhookDeliveries))

	// Calendar routes (export uses token query param, token management uses JWT)
	calendarAPI := engine.Group("/api/v1/calendar")
	calendarAPI.GET("/export.ics", v1.ExportICalendar)
	calendarAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	calendarAPI.POST("/token", v1.WrapHandler(v1.CreateCalendarToken))
	calendarAPI.POST("/token/rotate", v1.WrapHandler(v1.RotateCalendarToken))
	calendarAPI.DELETE("/token", v1.WrapHandler(v1.DeleteCalendarToken))
	calendarAPI.GET("/token", v1.WrapHandler(v1.GetCalendarTokenStatus))

	// Pantry share routes (public view uses token query param, token management uses JWT)
	pantryShareAPI := engine.Group("/api/v1/pantry-share")
	pantryShareAPI.GET("/view", v1.GetPantryShareView)
	pantryShareAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	pantryShareAPI.POST("/tokens", v1.WrapHandler(v1.CreatePantryShareToken))
	pantryShareAPI.GET("/tokens", v1.WrapHandler(v1.ListPantryShareTokens))
	pantryShareAPI.DELETE("/tokens/:id", v1.WrapHandler(v1.DeletePantryShareToken))
	pantryShareAPI.POST("/tokens/:id/rotate", v1.WrapHandler(v1.RotatePantryShareToken))

	// Auto shopping list routes
	shoppingListAPI := engine.Group("/api/v1/shopping-list")
	shoppingListAPI.Use(jwtAPIMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	shoppingListAPI.GET("/auto", v1.WrapHandler(v1.GetAutoShoppingList))
	shoppingListMemberAPI := shoppingListAPI.Group("")
	shoppingListMemberAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	shoppingListMemberAPI.POST("", v1.WrapHandler(v1.CreateShoppingListItem))
	shoppingListMemberAPI.POST("/import-auto", v1.WrapHandler(v1.ImportAutoListToShoppingList))
	shoppingListAPI.GET("", v1.WrapHandler(v1.ListShoppingListItems))

	shoppingListItemAPI := engine.Group("/api/v1/shopping-list")
	shoppingListItemAPI.Use(jwtAPIShoppingListAwareMiddlewareWithPAT, UserContextLoggerMiddleware(), v1.AppContextMiddleware())
	shoppingListMemberItemAPI := shoppingListItemAPI.Group("")
	shoppingListMemberItemAPI.Use(RequireHouseholdRole(authentication.RoleAdmin, authentication.RoleMember))
	shoppingListMemberItemAPI.PATCH("/:id", v1.WrapHandler(v1.UpdateShoppingListItem))
	shoppingListMemberItemAPI.DELETE("/:id", v1.WrapHandler(v1.DeleteShoppingListItem))
	shoppingListMemberItemAPI.POST("/:id/toggle", v1.WrapHandler(v1.ToggleShoppingListItem))
	shoppingListMemberItemAPI.POST("/:id/purchase", v1.WrapHandler(v1.PurchaseShoppingListItem))

	// PWA — serve manifest and service worker at root scope (no auth required)
	engine.GET("/manifest.json", func(ctx *gin.Context) {
		content, readErr := assets.AssetFiles.ReadFile("manifest.json")
		if readErr != nil {
			ctx.Status(http.StatusNotFound)
			return
		}
		ctx.Data(http.StatusOK, "application/manifest+json", content)
	})
	engine.GET("/sw.js", func(ctx *gin.Context) {
		content, readErr := assets.AssetFiles.ReadFile("js/sw.js")
		if readErr != nil {
			ctx.Status(http.StatusNotFound)
			return
		}
		ctx.Header("Service-Worker-Allowed", "/")
		ctx.Data(http.StatusOK, "application/javascript", content)
	})

	// Web frontend routes
	// Serve asset files
	engine.StaticFS("/assets", http.FS(assets.AssetFiles))
	if proviantConfiguration.OpenFoodFacts.ImageCacheEnabled {
		productImages := engine.Group("/product-images")
		productImages.Use(func(c *gin.Context) {
			c.Header("Cache-Control", "public, max-age=31536000")
		})
		productImages.Static("/", proviantConfiguration.OpenFoodFacts.ImageCachePath)
	}
	// Create frontend handler with template cache
	webFrontendHandler := web.Frontend{TemplateCache: proviantConfiguration.TemplateCache}
	webFrontend := engine.Group("/web")
	webFrontend.GET("/auth", LanguageMiddleware(), webFrontendHandler.Auth)

	// Public web frontend routes
	publicWebFrontend := engine.Group("/web")
	publicWebFrontend.Use(jwtFrontendMiddleware.MiddlewareFunc(), UserContextLoggerMiddleware(), LanguageMiddleware())
	publicWebFrontend.GET("/", webFrontendHandler.Root)
	publicWebFrontend.GET("/user", webFrontendHandler.User)
	publicWebFrontend.GET("/user/settings", webFrontendHandler.UserSettings)
	publicWebFrontend.GET("/products", webFrontendHandler.Products)
	publicWebFrontend.GET("/products/scan", webFrontendHandler.ProductsScan)
	publicWebFrontend.GET("/products/scan-receipt", webFrontendHandler.ProductsScanReceipt)
	publicWebFrontend.GET("/onboarding", webFrontendHandler.Onboarding)
	publicWebFrontend.GET("/recipes", webFrontendHandler.Recipes)
	publicWebFrontend.GET("/mealplan", webFrontendHandler.MealPlan)
	publicWebFrontend.GET("/waste-analytics", webFrontendHandler.WasteAnalytics)
	publicWebFrontend.GET("/shopping-list", webFrontendHandler.ShoppingList)
	publicWebFrontend.GET("/licenses", webFrontendHandler.Licenses)

	// Public invite acceptance page (no auth required)
	engine.GET("/web/invite/accept", LanguageMiddleware(), webFrontendHandler.AcceptInvite)

	// Public email verification page (no auth required)
	engine.GET("/web/verify-email", LanguageMiddleware(), webFrontendHandler.VerifyEmail)

	// Public forgot-password page (no auth required)
	engine.GET("/web/forgot-password", LanguageMiddleware(), webFrontendHandler.ForgotPassword)

	// Public password reset page (no auth required)
	engine.GET("/web/reset-password", LanguageMiddleware(), webFrontendHandler.ResetPassword)

	// Public unsubscribe page (no auth required)
	engine.GET("/web/unsubscribe", LanguageMiddleware(), webFrontendHandler.Unsubscribe)

	// Public pantry share view page (no auth required, token query param)
	engine.GET(util.RoutePantryShareView, LanguageMiddleware(), webFrontendHandler.PantryShareView)

	// Public offline fallback page (no auth required) — the service worker
	// precaches it and serves it when a navigation cannot reach the network.
	engine.GET("/offline", LanguageMiddleware(), webFrontendHandler.Offline)

	// Protected web frontend routes
	protectedWebFrontend := engine.Group("/web")
	protectedWebFrontend.Use(jwtFrontendUserAwareMiddleware.MiddlewareFunc(), UserContextLoggerMiddleware(), LanguageMiddleware())
	protectedWebFrontend.GET("/products/:id/edit", webFrontendHandler.ProductsEdit)

	// Static redirects
	engine.GET("/", func(ctx *gin.Context) {
		ctx.Redirect(http.StatusPermanentRedirect, "/web")
	})

	// Catch-All handler
	engine.NoRoute(func(ctx *gin.Context) {
		logger.Error().Msgf("NoRoute ('%s')", ctx.Request.RequestURI)

		if strings.HasPrefix(ctx.Request.URL.Path, "/web") {
			templates.RenderError(ctx, webFrontendHandler.TemplateCache, http.StatusNotFound, "Page not found")
		} else {
			api.RespondError(ctx, http.StatusNotFound, errors.New("page not found"))
		}
	})

	// Return engine to caller
	return engine
}
