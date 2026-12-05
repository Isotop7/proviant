package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	dbcontroller "github.com/Isotop7/proviant/controllers/database"
	"github.com/Isotop7/proviant/models/configuration"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/templates"
	"github.com/Isotop7/proviant/testutil"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

// frontendEngine builds the engine the frontend routes are registered on.
func frontendEngine(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db := testutil.SetupTestDB(t)

	cfg := &configuration.ProviantConfiguration{}
	cfg.Server.Authentication.TokenPassword = "test-token-password"
	cfg.Server.Authentication.TokenLifetime = 1
	cfg.Server.CORS.AllowAllOrigins = true
	cfg.Server.RateLimit = configuration.RateLimitConfiguration{
		LoginPerMinute:    5,
		SignupPerMinute:   3,
		ExportPerMinute:   1,
		PasswordPerMinute: 3,
		ScanPerMinute:     10,
		RecipesPerMinute:  6,
	}

	templateCache, err := templates.NewTemplateCache()
	if err != nil {
		t.Fatalf("NewTemplateCache() error = %v", err)
	}
	cfg.TemplateCache = templateCache

	// SetupRouter resolves the package-wide rate limiters from the
	// configuration, so the values the other tests in this package rely on are
	// put back afterwards.
	previous := captureRateLimits()
	t.Cleanup(previous.restore)

	logger := zerolog.Nop()
	engine := SetupRouter(&logger, cfg, db, dbcontroller.NewRepositoryContainer(db, &logger), nil, nil, nil)
	return engine, db
}

// rateLimitState is the package-wide rate limiter configuration the engine
// overwrites.
type rateLimitState struct {
	login        rate.Limit
	signup       rate.Limit
	export       rate.Limit
	password     rate.Limit
	scan         rate.Limit
	recipes      rate.Limit
	recipesBurst int
}

// captureRateLimits reads the current limiter configuration.
func captureRateLimits() rateLimitState {
	return rateLimitState{
		login:        loginRate,
		signup:       signupRate,
		export:       exportRate,
		password:     passwordRate,
		scan:         scanRate,
		recipes:      recipesRate,
		recipesBurst: recipesBurst,
	}
}

// restore puts the captured limiter configuration back.
func (state rateLimitState) restore() {
	loginRate = state.login
	signupRate = state.signup
	exportRate = state.export
	passwordRate = state.password
	scanRate = state.scan
	recipesRate = state.recipes
	recipesBurst = state.recipesBurst
}

// TestFrontendPagesAreGated pins which pages need a session: the pages behind
// the JWT middleware send an unauthenticated request to the login page, the
// public flow pages answer it themselves.
func TestFrontendPagesAreGated(t *testing.T) {
	engine, db := frontendEngine(t)

	t.Run("gated pages redirect to the login page", func(t *testing.T) {
		gated := []string{
			"/web/",
			"/web/user",
			"/web/user/settings",
			"/web/products",
			"/web/products/scan",
			"/web/products/scan-receipt",
			"/web/onboarding",
			"/web/recipes",
			"/web/mealplan",
			"/web/waste-analytics",
			"/web/shopping-list",
			"/web/licenses",
			"/web/products/1/edit",
		}

		for _, path := range gated {
			t.Run(path, func(t *testing.T) {
				w := httptest.NewRecorder()
				engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusTemporaryRedirect {
					t.Errorf("GET %s = %d, want %d", path, w.Code, http.StatusTemporaryRedirect)
				}
				if location := w.Header().Get("Location"); location != "/web/auth" {
					t.Errorf("GET %s Location = %q, want /web/auth", path, location)
				}
			})
		}
	})

	t.Run("public flow pages answer without a session", func(t *testing.T) {
		household := testutil.CreateTestHousehold(db, 0)
		invitation := testutil.CreateTestInvitation(db, household.ID, 0, "guest@example.com")
		invitation.ExpiresAt = time.Now().Add(24 * time.Hour)
		if err := db.Save(invitation).Error; err != nil {
			t.Fatalf("failed to save invitation: %v", err)
		}
		user := testutil.CreateTestUser(db, 0)
		token := dbModel.MailDigestUnsubscribeToken{
			MailDigestToken: "gating-unsubscribe-token",
			UserID:          user.ID,
			CreatedAt:       time.Now(),
		}
		if err := db.Create(&token).Error; err != nil {
			t.Fatalf("failed to create unsubscribe token: %v", err)
		}

		public := []string{
			"/web/auth",
			"/web/forgot-password",
			"/web/reset-password",
			"/web/verify-email?token=abc",
			"/web/invite/accept?token=" + invitation.Token,
			"/web/unsubscribe?token=gating-unsubscribe-token",
			"/offline",
		}

		for _, path := range public {
			t.Run(path, func(t *testing.T) {
				w := httptest.NewRecorder()
				engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusOK {
					t.Errorf("GET %s = %d, want %d", path, w.Code, http.StatusOK)
				}
				if location := w.Header().Get("Location"); location == "/web/auth" {
					t.Errorf("GET %s answered with a redirect to the login page", path)
				}
			})
		}
	})
}
