package v1

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/Isotop7/proviant/api"
	"github.com/Isotop7/proviant/audit"
	apperrors "github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/i18n"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/models/configuration"
	dbModel "github.com/Isotop7/proviant/models/database"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	PantryShareTokenLength       = 32
	DefaultPantryShareExpiryDays = 30
	DefaultPantryShareMaxLinks   = 10
	MaxPantryShareExpiryDays     = 365
)

func generatePantryShareToken() (string, error) {
	bytes := make([]byte, PantryShareTokenLength)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func getPantryShareExpiryDays(ctx *gin.Context) int {
	proviantConfig, _ := ctx.MustGet(util.ContextKeyProviantConfig).(*configuration.ProviantConfiguration)
	if proviantConfig != nil && proviantConfig.PantryShare.TokenExpiryDays > 0 {
		return proviantConfig.PantryShare.TokenExpiryDays
	}
	return DefaultPantryShareExpiryDays
}

func getPantryShareMaxLinks(ctx *gin.Context) int {
	proviantConfig, _ := ctx.MustGet(util.ContextKeyProviantConfig).(*configuration.ProviantConfiguration)
	if proviantConfig != nil && proviantConfig.PantryShare.MaxActiveLinks > 0 {
		return proviantConfig.PantryShare.MaxActiveLinks
	}
	return DefaultPantryShareMaxLinks
}

func resolveRequestLanguage(ctx *gin.Context, appCtx *AppContext) string {
	userLanguage, householdLanguage, _ := appCtx.Repos.Users.GetUserDisplayPreferencesByID(appCtx.UserID)
	acceptLanguage := ""
	if ctx.Request != nil {
		acceptLanguage = ctx.GetHeader("Accept-Language")
	}
	return i18n.ResolveLanguage(userLanguage, householdLanguage, acceptLanguage)
}

func buildPantryShareURL(baseURL, token string) string {
	if baseURL == "" {
		baseURL = "/"
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	return baseURL + "web/share/pantry?token=" + token
}

// CreatePantryShareToken creates a new read-only share link for a scoped slice of the pantry
// @Summary      Create pantry share token
// @Description  Creates a revocable, expiring share link scoped to a storage location (or all locations). Only non-private products are visible.
// @Tags         pantry-share
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      201  {object}  apiModel.CreatePantryShareTokenResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      401  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/pantry-share/tokens [post]
func CreatePantryShareToken(ctx *gin.Context, appCtx *AppContext) {
	var req apiModel.CreatePantryShareTokenRequest
	if !bindJSON(ctx, appCtx.Logger, &req) {
		return
	}

	householdID, err := appCtx.Repos.Users.GetUserHouseholdByID(appCtx.UserID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrUserHasNoHousehold)
			return
		}
		appCtx.Logger.Error().Msgf("GetUserHouseholdByID: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	maxLinks := getPantryShareMaxLinks(ctx)

	lang := resolveRequestLanguage(ctx, appCtx)

	var scopeName string
	if req.StorageLocationID != nil {
		loc, locErr := appCtx.Repos.StorageLocations.GetByID(*req.StorageLocationID, appCtx.UserID)
		if locErr != nil {
			switch locErr {
			case apperrors.ErrStorageLocationNotFound:
				api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrStorageLocationNotFound)
			case apperrors.ErrStorageLocationNotOwned:
				api.RespondError(ctx, http.StatusForbidden, apperrors.ErrStorageLocationNotOwned)
			default:
				appCtx.Logger.Error().Msgf("GetByID: %s", locErr)
				api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
			}
			return
		}
		scopeName = loc.Name
	} else {
		scopeName = i18n.T(lang, "pantryShare.scopeAll")
	}

	rawToken, genErr := generatePantryShareToken()
	if genErr != nil {
		appCtx.Logger.Error().Msgf("generatePantryShareToken: %s", genErr)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	expiryDays := getPantryShareExpiryDays(ctx)
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		expiryDays = min(*req.ExpiresInDays, MaxPantryShareExpiryDays)
	}

	pst := &authentication.PantryShareToken{
		UserID:            appCtx.UserID,
		HouseholdID:       householdID,
		Token:             rawToken,
		Name:              req.Name,
		StorageLocationID: req.StorageLocationID,
		ExpiresAt:         time.Now().AddDate(0, 0, expiryDays),
	}
	if createErr := appCtx.Repos.PantryShareTokens.CreateWithLimitCheck(pst, maxLinks); createErr != nil {
		if createErr == apperrors.ErrPantryShareLimitReached {
			api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrPantryShareLimitReached)
			return
		}
		appCtx.Logger.Error().Msgf("CreateWithLimitCheck: %s", createErr)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	go audit.FromGin(ctx).Log(appCtx.UserID, dbModel.AuditActionPantryShareCreated, map[string]any{
		"share_token_id": pst.ID,
		"scope":          scopeName,
	})

	proviantConfig, _ := ctx.MustGet(util.ContextKeyProviantConfig).(*configuration.ProviantConfiguration)
	baseURL := ""
	if proviantConfig != nil {
		baseURL = proviantConfig.Server.BaseURL
	}

	ctx.JSON(http.StatusCreated, apiModel.CreatePantryShareTokenResponse{
		Token:     rawToken,
		URL:       buildPantryShareURL(baseURL, rawToken),
		Name:      req.Name,
		ExpiresAt: pst.ExpiresAt,
	})
}

// ListPantryShareTokens returns the caller's active share links
// @Summary      List pantry share tokens
// @Description  Returns all share links created by the calling user, without the raw token.
// @Tags         pantry-share
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   apiModel.PantryShareTokenResponse
// @Failure      401  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/pantry-share/tokens [get]
func ListPantryShareTokens(ctx *gin.Context, appCtx *AppContext) {
	tokens, err := appCtx.Repos.PantryShareTokens.ListByUserID(appCtx.UserID)
	if err != nil {
		appCtx.Logger.Error().Msgf("ListByUserID: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	lang := resolveRequestLanguage(ctx, appCtx)

	locations, locErr := appCtx.Repos.StorageLocations.GetByHousehold(appCtx.UserID)
	locationNames := make(map[uint]string)
	if locErr == nil {
		for i := range locations {
			locationNames[locations[i].ID] = locations[i].Name
		}
	}

	resp := make([]apiModel.PantryShareTokenResponse, 0, len(tokens))
	for i := range tokens {
		scopeName := i18n.T(lang, "pantryShare.scopeAll")
		if tokens[i].StorageLocationID != nil {
			if name, ok := locationNames[*tokens[i].StorageLocationID]; ok {
				scopeName = name
			}
		}
		resp = append(resp, apiModel.PantryShareTokenResponse{
			ID:                tokens[i].ID,
			Name:              tokens[i].Name,
			StorageLocationID: tokens[i].StorageLocationID,
			StorageLocation:   scopeName,
			ExpiresAt:         tokens[i].ExpiresAt,
			CreatedAt:         tokens[i].CreatedAt,
		})
	}
	ctx.JSON(http.StatusOK, resp)
}

// DeletePantryShareToken revokes a share link owned by the caller
// @Summary      Delete pantry share token
// @Description  Revokes a share link. Only the owner can revoke their own link.
// @Tags         pantry-share
// @Security     BearerAuth
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      401  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/pantry-share/tokens/{id} [delete]
func DeletePantryShareToken(ctx *gin.Context, appCtx *AppContext) {
	tokenID, ok := parseUintPathParam(ctx, appCtx.Logger, "id")
	if !ok {
		return
	}

	pst, err := appCtx.Repos.PantryShareTokens.GetByID(tokenID, appCtx.UserID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			api.RespondError(ctx, http.StatusNotFound, apperrors.ErrPantryShareTokenNotFound)
			return
		}
		appCtx.Logger.Error().Msgf("GetByID: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	if delErr := appCtx.Repos.PantryShareTokens.DeleteByID(tokenID, appCtx.UserID); delErr != nil {
		appCtx.Logger.Error().Msgf("DeleteByID: %s", delErr)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	lang := resolveRequestLanguage(ctx, appCtx)

	scopeName := i18n.T(lang, "pantryShare.scopeAll")
	if pst.StorageLocationID != nil {
		if loc, locErr := appCtx.Repos.StorageLocations.GetByID(*pst.StorageLocationID, appCtx.UserID); locErr == nil {
			scopeName = loc.Name
		}
	}
	go audit.FromGin(ctx).Log(appCtx.UserID, dbModel.AuditActionPantryShareRevoked, map[string]any{
		"share_token_id": pst.ID,
		"scope":          scopeName,
	})
	ctx.JSON(http.StatusOK, api.APIResponse{Message: "Share link revoked"})
}

// RotatePantryShareToken invalidates a share link and issues a new token for the same scope
// @Summary      Rotate pantry share token
// @Description  Invalidates the current token and creates a new one with a fresh expiry for the same scope.
// @Tags         pantry-share
// @Security     BearerAuth
// @Success      201  {object}  apiModel.CreatePantryShareTokenResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      401  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/pantry-share/tokens/{id}/rotate [post]
func RotatePantryShareToken(ctx *gin.Context, appCtx *AppContext) {
	tokenID, ok := parseUintPathParam(ctx, appCtx.Logger, "id")
	if !ok {
		return
	}

	pst, err := appCtx.Repos.PantryShareTokens.GetByID(tokenID, appCtx.UserID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			api.RespondError(ctx, http.StatusNotFound, apperrors.ErrPantryShareTokenNotFound)
			return
		}
		appCtx.Logger.Error().Msgf("GetByID: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	rawToken, genErr := generatePantryShareToken()
	if genErr != nil {
		appCtx.Logger.Error().Msgf("generatePantryShareToken: %s", genErr)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	newExpiry := time.Now().AddDate(0, 0, getPantryShareExpiryDays(ctx))
	ok, rotateErr := appCtx.Repos.PantryShareTokens.RotateToken(tokenID, appCtx.UserID, pst.Token, rawToken, newExpiry)
	if rotateErr != nil {
		appCtx.Logger.Error().Msgf("RotateToken: %s", rotateErr)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}
	if !ok {
		api.RespondError(ctx, http.StatusConflict, apperrors.ErrProductConcurrentModification)
		return
	}
	pst.Token = rawToken
	pst.ExpiresAt = newExpiry

	lang := resolveRequestLanguage(ctx, appCtx)
	scopeName := i18n.T(lang, "pantryShare.scopeAll")
	if pst.StorageLocationID != nil {
		if loc, locErr := appCtx.Repos.StorageLocations.GetByID(*pst.StorageLocationID, appCtx.UserID); locErr == nil {
			scopeName = loc.Name
		}
	}
	go audit.FromGin(ctx).Log(appCtx.UserID, dbModel.AuditActionPantryShareRevoked, map[string]any{
		"share_token_id": pst.ID,
		"scope":          scopeName,
		"rotated":        true,
	})

	proviantConfig, _ := ctx.MustGet(util.ContextKeyProviantConfig).(*configuration.ProviantConfiguration)
	baseURL := ""
	if proviantConfig != nil {
		baseURL = proviantConfig.Server.BaseURL
	}

	ctx.JSON(http.StatusCreated, apiModel.CreatePantryShareTokenResponse{
		Token:     rawToken,
		URL:       buildPantryShareURL(baseURL, rawToken),
		Name:      pst.Name,
		ExpiresAt: pst.ExpiresAt,
	})
}
