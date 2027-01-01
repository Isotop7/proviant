package v1

import (
	"net/http"

	"github.com/Isotop7/proviant/api"
	dbRepo "github.com/Isotop7/proviant/controllers/database"
	apperrors "github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/i18n"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// GetPantryShareView returns the read-only share view for a valid token.
// Only non-private products within the token's scope are returned.
// @Summary      Get pantry share view
// @Description  Returns a read-only JSON view of the shared pantry slice. Use the token query parameter for authentication.
// @Tags         pantry-share
// @Produce      json
// @Param        token  query  string  true  "Pantry share token"
// @Success      200  {object}  apiModel.PantryShareViewResponse
// @Failure      401  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/pantry-share/view [get]
func GetPantryShareView(ctx *gin.Context) {
	loggerVal, _ := ctx.Get(util.ContextKeyLogger)
	logger, _ := loggerVal.(*zerolog.Logger)
	reposVal, exists := ctx.Get(util.ContextKeyRepos)
	repos, ok := reposVal.(*dbRepo.RepositoryContainer)
	if !exists || !ok || repos == nil {
		if logger != nil {
			logger.Error().Msg("pantry share view: repository container missing from context")
		}
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrDatabaseContextNotFound)
		return
	}

	token := ctx.Query("token")
	if token == "" {
		api.RespondError(ctx, http.StatusUnauthorized, apperrors.ErrInvalidRequest)
		return
	}

	pst, err := repos.PantryShareTokens.GetByToken(token)
	if err != nil {
		switch {
		case err == apperrors.ErrPantryShareTokenExpired:
			api.RespondError(ctx, http.StatusUnauthorized, apperrors.ErrPantryShareTokenExpired)
		case err == gorm.ErrRecordNotFound:
			api.RespondError(ctx, http.StatusUnauthorized, apperrors.ErrInvalidRequest)
		default:
			if logger != nil {
				logger.Error().Msgf("GetByToken: %s", err)
			}
			api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		}
		return
	}

	household, householdErr := repos.Households.GetHouseholdByID(pst.HouseholdID)
	if householdErr != nil {
		if logger != nil {
			logger.Error().Msgf("GetHouseholdByID: %s", householdErr)
		}
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	products, productsErr := repos.ProductHousehold.GetSharedProductsByHousehold(pst.HouseholdID, pst.StorageLocationID)
	if productsErr != nil {
		if logger != nil {
			logger.Error().Msgf("GetSharedProductsByHousehold: %s", productsErr)
		}
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	acceptLanguage := ""
	if ctx.Request != nil {
		acceptLanguage = ctx.GetHeader("Accept-Language")
	}
	lang := i18n.ResolveLanguage("", household.Language, acceptLanguage)
	scopeName := i18n.T(lang, "pantryShare.scopeAll")
	if pst.StorageLocationID != nil {
		locations, locErr := repos.StorageLocations.GetByHouseholdID(pst.HouseholdID)
		if locErr == nil {
			for i := range locations {
				if locations[i].ID == *pst.StorageLocationID {
					scopeName = locations[i].Name
					break
				}
			}
		}
	}

	resp := apiModel.PantryShareViewResponse{
		HouseholdName: household.Name,
		ScopeName:     scopeName,
		Products:      make([]apiModel.PantryShareViewProduct, 0, len(products)),
	}
	for i := range products {
		p := &products[i]
		var expireAt *string
		if eff := p.EffectiveExpireAt(); !eff.IsZero() {
			formatted := eff.Format("2006-01-02")
			expireAt = &formatted
		}
		locationName := ""
		if p.StorageLocation != nil {
			locationName = p.StorageLocation.Name
		}
		resp.Products = append(resp.Products, apiModel.PantryShareViewProduct{
			ProductName:     p.ProductName,
			Quantity:        p.Quantity,
			PackSize:        p.PackSize,
			ExpireAt:        expireAt,
			StorageLocation: locationName,
		})
	}

	ctx.JSON(http.StatusOK, resp)
}
