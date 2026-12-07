package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Isotop7/proviant/i18n"
	"github.com/Isotop7/proviant/models/configuration"
	"github.com/Isotop7/proviant/models/configuration/static"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/testutil"
	repomocks "github.com/Isotop7/proviant/testutil/mocks"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
)

// pageRequest describes the request a page is rendered with.
type pageRequest struct {
	userID         uint
	target         string
	params         gin.Params
	cfg            *configuration.ProviantConfiguration
	language       string
	acceptLanguage string
}

// pageCase is one server-rendered page and the fixture it needs.
type pageCase struct {
	name    string
	handler func(*gin.Context)
	prepare func(t *testing.T, env *handlerEnv) pageRequest
	// standalone marks the pages that render their own document without the
	// app shell. They carry no client-side language to keep in sync.
	standalone bool
}

// contractPages lists every page the server renders, with the fixture each of
// them needs. The pages behind the JWT middleware need a session, the public
// flow pages need none.
func contractPages(env *handlerEnv) []pageCase {
	return []pageCase{
		{
			name:    "home",
			handler: env.frontend.Root,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				_, user := seedHouseholdUser(t, env.db)
				return pageRequest{userID: user.ID, target: "/web"}
			},
		},
		{
			name:    "auth",
			handler: env.frontend.Auth,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/auth"}
			},
		},
		{
			name:    "user",
			handler: env.frontend.User,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/user"}
			},
		},
		{
			name:    "licenses",
			handler: env.frontend.Licenses,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/licenses"}
			},
		},
		{
			name:    "user settings",
			handler: env.frontend.UserSettings,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				_, user := seedHouseholdUser(t, env.db)
				return pageRequest{userID: user.ID, target: "/web/user/settings"}
			},
		},
		{
			name:    "products",
			handler: env.frontend.Products,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				household, user := seedHouseholdUser(t, env.db)
				testutil.CreateTestProduct(env.db, household.ID, user.ID)
				return pageRequest{
					userID: user.ID,
					target: "/web/products",
					cfg:    &configuration.ProviantConfiguration{},
				}
			},
		},
		{
			name:    "products scan",
			handler: env.frontend.ProductsScan,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				_, user := seedHouseholdUser(t, env.db)
				return pageRequest{userID: user.ID, target: "/web/products/scan"}
			},
		},
		{
			name:    "products scan receipt",
			handler: env.frontend.ProductsScanReceipt,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				household, user := seedHouseholdUser(t, env.db)
				testutil.CreateTestStorageLocation(env.db, household.ID)
				cfg := &configuration.ProviantConfiguration{}
				cfg.OCR.Receipt.Enabled = true
				cfg.OCR.Receipt.Model = "vision-model"
				return pageRequest{userID: user.ID, target: "/web/products/scan-receipt", cfg: cfg}
			},
		},
		{
			name:    "product edit",
			handler: env.frontend.ProductsEdit,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				household, user := seedHouseholdUser(t, env.db)
				product := testutil.CreateTestProduct(env.db, household.ID, user.ID)
				id := fmtUint(product.ID)
				return pageRequest{
					userID: user.ID,
					target: "/web/products/" + id + "/edit",
					params: gin.Params{{Key: "id", Value: id}},
				}
			},
		},
		{
			name:    "invite accept",
			handler: env.frontend.AcceptInvite,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				household := testutil.CreateTestHousehold(env.db, 0)
				invitation := testutil.CreateTestInvitation(env.db, household.ID, 0, "guest@example.com")
				invitation.ExpiresAt = time.Now().Add(24 * time.Hour)
				if err := env.db.Save(invitation).Error; err != nil {
					t.Fatalf("failed to save invitation: %v", err)
				}
				return pageRequest{target: "/web/invite/accept?token=" + invitation.Token}
			},
		},
		{
			name:    "verify email",
			handler: env.frontend.VerifyEmail,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/verify-email?token=abc"}
			},
		},
		{
			name:    "onboarding",
			handler: env.frontend.Onboarding,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				user := testutil.CreateTestUser(env.db, 0)
				return pageRequest{userID: user.ID, target: "/web/onboarding"}
			},
		},
		{
			name:    "recipes",
			handler: env.frontend.Recipes,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				user := testutil.CreateTestUser(env.db, 0)
				return pageRequest{userID: user.ID, target: "/web/recipes"}
			},
		},
		{
			name:    "meal plan",
			handler: env.frontend.MealPlan,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				user := testutil.CreateTestUser(env.db, 0)
				return pageRequest{userID: user.ID, target: "/web/mealplan"}
			},
		},
		{
			name:    "waste analytics",
			handler: env.frontend.WasteAnalytics,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				_, user := seedHouseholdUser(t, env.db)
				return pageRequest{userID: user.ID, target: "/web/waste-analytics"}
			},
		},
		{
			name:    "shopping list",
			handler: env.frontend.ShoppingList,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				_, user := seedHouseholdUser(t, env.db)
				return pageRequest{userID: user.ID, target: "/web/shopping-list"}
			},
		},
		{
			name:    "unsubscribe",
			handler: env.frontend.Unsubscribe,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				user := testutil.CreateTestUser(env.db, 0)
				token := dbModel.MailDigestUnsubscribeToken{
					MailDigestToken: fmt.Sprintf("contract-unsubscribe-%d", user.ID),
					UserID:          user.ID,
					CreatedAt:       time.Now(),
				}
				if err := env.db.Create(&token).Error; err != nil {
					t.Fatalf("failed to create unsubscribe token: %v", err)
				}
				return pageRequest{target: "/web/unsubscribe?token=" + token.MailDigestToken}
			},
		},
		{
			name:    "forgot password",
			handler: env.frontend.ForgotPassword,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/forgot-password"}
			},
		},
		{
			name:    "reset password",
			handler: env.frontend.ResetPassword,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/web/reset-password"}
			},
		},
		{
			name:       "offline",
			handler:    env.frontend.Offline,
			standalone: true,
			prepare: func(t *testing.T, env *handlerEnv) pageRequest {
				return pageRequest{target: "/offline"}
			},
		},
	}
}

// renderPage runs a page's handler with the given request.
func renderPage(t *testing.T, env *handlerEnv, page pageCase, request pageRequest) *httptest.ResponseRecorder {
	t.Helper()
	ctx, w := repomocks.SetupGinContextWithDB(env.db)
	ctx.Request = httptest.NewRequest(http.MethodGet, request.target, nil)
	if request.acceptLanguage != "" {
		ctx.Request.Header.Set("Accept-Language", request.acceptLanguage)
	}
	ctx.Params = request.params
	testutil.MockJWTClaimsWithKey(ctx, request.userID, static.TokenIdentityKey)
	if request.cfg != nil {
		ctx.Set(util.ContextKeyProviantConfig, request.cfg)
	}
	if request.language != "" {
		ctx.Set(util.ContextKeyLanguage, request.language)
	}
	page.handler(ctx)
	return w
}

// withoutScripts drops the inline script blocks, so a count over the markup
// cannot be thrown off by a catalog string or a snippet inside one.
func withoutScripts(body string) string {
	var markup strings.Builder
	for {
		before, rest, opened := strings.Cut(body, "<script")
		markup.WriteString(before)
		if !opened {
			return markup.String()
		}
		_, after, closed := strings.Cut(rest, "</script>")
		if !closed {
			return markup.String()
		}
		body = after
	}
}

// requireSingleHeading asserts the page carries exactly one h1: the design
// system gives the page its only heading, and a second one — or none — breaks
// the document outline.
func requireSingleHeading(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := strings.Count(withoutScripts(w.Body.String()), "<h1"); got != 1 {
		t.Errorf("h1 count = %d, want 1", got)
	}
}

// requireLanguage asserts the document announces the resolved language.
func requireLanguage(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	if !strings.Contains(w.Body.String(), `<html lang="`+want+`"`) {
		t.Errorf("the document does not announce lang=%q", want)
	}
}

// requireClientLanguage asserts that the language the client-side script
// reads is the one the document announces, so the two cannot drift apart.
func requireClientLanguage(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	if !strings.Contains(w.Body.String(), `window.proviantLang = "`+want+`"`) {
		t.Errorf("the client-side language is not %q", want)
	}
}

// requirePageContract asserts what every server-rendered page owes its reader:
// the status its route promises, the page's only heading and a document that
// announces the language it is written in.
func requirePageContract(t *testing.T, page pageCase, w *httptest.ResponseRecorder, language string) {
	t.Helper()
	requireStatus(t, w, http.StatusOK)
	requireSingleHeading(t, w)
	requireLanguage(t, w, language)
	if page.standalone {
		return
	}
	requireClientLanguage(t, w, language)
}

// TestPagesFollowTheDocumentContract pins what every server-rendered page
// owes its reader: the status its route promises, the page's only heading and
// a document that announces the language it is written in.
func TestPagesFollowTheDocumentContract(t *testing.T) {
	env := newHandlerEnv(t)

	for _, page := range contractPages(env) {
		t.Run(page.name, func(t *testing.T) {
			t.Run("default language", func(t *testing.T) {
				request := page.prepare(t, env)
				w := renderPage(t, env, page, request)
				requirePageContract(t, page, w, "en")
			})

			t.Run("accept-language header", func(t *testing.T) {
				request := page.prepare(t, env)
				request.acceptLanguage = "de-DE,de;q=0.9"
				w := renderPage(t, env, page, request)
				requirePageContract(t, page, w, "de")
			})

			t.Run("the resolved language beats the browser's", func(t *testing.T) {
				request := page.prepare(t, env)
				request.acceptLanguage = "en-US,en;q=0.9"
				request.language = "de"
				w := renderPage(t, env, page, request)
				requirePageContract(t, page, w, "de")
			})
		})
	}
}

// shoppingListPayload is the shape the shopping list hands its rows to the
// client-side script.
type shoppingListPayload struct {
	Name                string     `json:"name"`
	Quantity            int        `json:"quantity"`
	CategoryKey         *string    `json:"categoryKey"`
	RecurrenceInterval  string     `json:"recurrenceInterval"`
	RecurrenceNextDueAt *time.Time `json:"recurrenceNextDueAt"`
}

// categoryPayload is the shape the shopping list hands the household's
// categories to the client-side script.
type categoryPayload struct {
	CategoryKey string `json:"categoryKey"`
}

// decodeEmbeddedJSON reads the JSON payload the page embeds for the
// client-side script under the given element id. The payload is embedded as a
// JavaScript string, so the script parses it twice — once for the string and
// once for the JSON it holds.
func decodeEmbeddedJSON[T any](t *testing.T, body, id string) []T {
	t.Helper()
	marker := `id="` + id + `"`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("the page does not embed %q", id)
	}
	open := strings.Index(body[start:], ">")
	if open < 0 {
		t.Fatalf("the element carrying %s is incomplete", marker)
	}
	rest := body[start+open+1:]
	before, _, ok := strings.Cut(rest, "</script>")
	if !ok {
		t.Fatalf("the payload of %s is not closed", id)
	}

	payload := strings.TrimSpace(before)
	var wrapper any
	if err := json.Unmarshal([]byte(payload), &wrapper); err != nil {
		t.Fatalf("failed to decode %s: %v", id, err)
	}
	if inner, ok := wrapper.(string); ok {
		payload = inner
	}

	var entries []T
	if err := json.Unmarshal([]byte(payload), &entries); err != nil {
		t.Fatalf("failed to decode the payload of %s: %v", id, err)
	}
	return entries
}

// TestShoppingListEmbedsItsPayloads pins the payloads the shopping list hands
// to its client-side script: the rows and the household's categories, decoded
// as the data they are and not as markup.
func TestShoppingListEmbedsItsPayloads(t *testing.T) {
	env := newHandlerEnv(t)
	household, user := seedHouseholdUser(t, env.db)

	category := dbModel.ProductCategoryPrice{
		CategoryKey: "dairy",
		DisplayName: "Dairy",
		AvgPriceEUR: 1.5,
		CO2KgPerKg:  0.4,
		WeightGrams: 1000,
	}
	if err := env.db.Create(&category).Error; err != nil {
		t.Fatalf("failed to create canonical category: %v", err)
	}

	categoryKey := category.CategoryKey
	item := dbModel.ShoppingListItem{
		HouseholdID: household.ID,
		Name:        "Milk",
		Quantity:    2,
		CategoryKey: &categoryKey,
		CreatedBy:   user.ID,
	}
	recurrence := dbModel.ShoppingListRecurrence{
		HouseholdID: household.ID,
		Name:        "Milk",
		Quantity:    2,
		Interval:    util.RecurrenceIntervalWeekly,
		NextDueAt:   util.NextRecurrenceDate(util.DayStart(time.Now()), util.RecurrenceIntervalWeekly),
	}
	if err := env.db.Create(&recurrence).Error; err != nil {
		t.Fatalf("failed to create the recurrence of the item: %v", err)
	}
	item.RecurringItemID = &recurrence.ID
	if err := env.db.Create(&item).Error; err != nil {
		t.Fatalf("failed to create shopping list item: %v", err)
	}

	// A recurrence whose item was deleted still belongs to the household, so it
	// reaches the section without an item to act through.
	orphan := dbModel.ShoppingListRecurrence{
		HouseholdID: household.ID,
		Name:        "Oat milk",
		Quantity:    1,
		Interval:    util.RecurrenceIntervalFortnightly,
		NextDueAt:   util.NextRecurrenceDate(util.DayStart(time.Now()), util.RecurrenceIntervalFortnightly),
	}
	if err := env.db.Create(&orphan).Error; err != nil {
		t.Fatalf("failed to create a recurrence without an item: %v", err)
	}

	w := env.run(user.ID, "/web/shopping-list", nil, env.frontend.ShoppingList)
	requireStatus(t, w, http.StatusOK)
	body := w.Body.String()

	items := decodeEmbeddedJSON[shoppingListPayload](t, body, "shoppingListData")
	if len(items) != 1 {
		t.Fatalf("shoppingListData holds %d entries, want 1", len(items))
	}
	if items[0].Name != "Milk" {
		t.Errorf("name = %q, want %q", items[0].Name, "Milk")
	}
	if items[0].Quantity != 2 {
		t.Errorf("quantity = %d, want 2", items[0].Quantity)
	}
	if items[0].CategoryKey == nil || *items[0].CategoryKey != "dairy" {
		t.Errorf("categoryKey = %v, want %q", items[0].CategoryKey, "dairy")
	}
	if items[0].RecurrenceInterval != util.RecurrenceIntervalWeekly {
		t.Errorf("recurrenceInterval = %q, want %q", items[0].RecurrenceInterval, util.RecurrenceIntervalWeekly)
	}
	if items[0].RecurrenceNextDueAt == nil {
		t.Error("recurrenceNextDueAt is nil, want the day the cycle comes due")
	}
	if !strings.Contains(body, `id="shoppingListRecurrences"`) {
		t.Error("the page does not render the recurring items section")
	}
	if !strings.Contains(body, i18n.T(i18n.DefaultLanguage, "shoppingList.recurrenceNotOnList")) {
		t.Error("the section does not mark a recurrence whose item is gone")
	}

	categories := decodeEmbeddedJSON[categoryPayload](t, body, "shoppingListCategories")
	if !slices.ContainsFunc(categories, func(category categoryPayload) bool {
		return category.CategoryKey == "dairy"
	}) {
		t.Errorf("shoppingListCategories does not carry %q; it holds %v", "dairy", categories)
	}
}
