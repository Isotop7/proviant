package v1

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Isotop7/proviant/api"
	"github.com/Isotop7/proviant/controllers"
	apperrors "github.com/Isotop7/proviant/errors"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
)

// validateRecipeImportURL checks that the URL names an absolute http/https URL
// with a non-empty host. Literal private/reserved addresses are rejected.
// Hostnames are deliberately not resolved here: ssrfGuardDialContext checks
// every connection at request time, and a lookup before the request would let
// the distinct answers be used to probe which internal hostnames resolve on
// the server's network (DNS oracle).
func validateRecipeImportURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return apperrors.ErrRecipeImportInvalidURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return apperrors.ErrRecipeImportInvalidURL
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && isPrivateOrReservedIP(ip) {
		return apperrors.ErrRecipeImportPrivateIP
	}
	return nil
}

// ImportRecipeFromURL imports a recipe from a page and returns it as a draft
// @Summary      Imports a recipe draft from a URL
// @Description  Fetches the given http(s) URL, extracts the recipe it carries and returns it as a draft. Nothing is saved: the client shows the draft and the user saves it through POST /api/v1/recipes.
// @Tags         recipes
// @Accept       json
// @Produce      json
// @Param        request body apiModel.ImportRecipeRequest true "Source URL of the recipe page"
// @Success      200 {object} apiModel.RecipeImportResponse
// @Failure      400 {object} api.APIResponse
// @Failure      408 {object} api.APIResponse
// @Failure      422 {object} api.APIResponse
// @Failure      429 {object} api.APIResponse
// @Failure      500 {object} api.APIResponse
// @Failure      502 {object} api.APIResponse
// @Failure      504 {object} api.APIResponse
// @Router       /api/v1/recipes/import [post]
// @Security     BearerAuth
func ImportRecipeFromURL(ctx *gin.Context, appCtx *AppContext) {
	var req apiModel.ImportRecipeRequest
	if !bindJSON(ctx, appCtx.Logger, &req) {
		return
	}

	rawURL := strings.TrimSpace(req.URL)
	if err := validateRecipeImportURL(rawURL); err != nil {
		appCtx.Logger.Warn().Msgf("Recipe import rejected: %s", err)
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}

	client := &http.Client{
		Timeout:   util.RecipeImportTimeoutSeconds * time.Second,
		Transport: ssrfGuardTransportFor(),
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= util.RecipeImportMaxRedirects {
				return apperrors.ErrRecipeImportFetchFailed
			}
			return validateRecipeImportURL(request.URL.String())
		},
	}

	draft, err := controllers.NewRecipeImporter(client).Import(ctx.Request.Context(), rawURL)
	if err != nil {
		respondRecipeImportError(ctx, appCtx, rawURL, err)
		return
	}

	ctx.JSON(http.StatusOK, draft.ToAPIResponse())
}

// respondRecipeImportError answers a failed import. The URL is redacted
// before it reaches the log: it comes from the member and may carry a token.
func respondRecipeImportError(ctx *gin.Context, appCtx *AppContext, rawURL string, err error) {
	target := redactEndpointForLog(rawURL)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		appCtx.Logger.Warn().Msgf("Recipe import timed out: %s", target)
		api.RespondError(ctx, http.StatusGatewayTimeout, apperrors.ErrRecipeImportFetchFailed)
	case errors.Is(err, apperrors.ErrRecipeImportInvalidURL):
		appCtx.Logger.Warn().Msgf("Recipe import rejected: %s", target)
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrRecipeImportInvalidURL)
	case errors.Is(err, apperrors.ErrRecipeImportPrivateIP), errors.Is(err, apperrors.ErrReceiptScanPrivateIP):
		appCtx.Logger.Warn().Msgf("Recipe import refused an internal address: %s", target)
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrRecipeImportPrivateIP)
	case errors.Is(err, apperrors.ErrRecipeImportNoRecipe):
		appCtx.Logger.Warn().Msgf("Recipe import found no recipe: %s", target)
		api.RespondError(ctx, http.StatusUnprocessableEntity, apperrors.ErrRecipeImportNoRecipe)
	case errors.Is(err, apperrors.ErrRecipeImportNotHTML):
		appCtx.Logger.Warn().Msgf("Recipe import found no HTML: %s", target)
		api.RespondError(ctx, http.StatusBadGateway, apperrors.ErrRecipeImportNotHTML)
	case errors.Is(err, apperrors.ErrRecipeImportTooLarge):
		appCtx.Logger.Warn().Msgf("Recipe import found a too large page: %s", target)
		api.RespondError(ctx, http.StatusBadGateway, apperrors.ErrRecipeImportTooLarge)
	case errors.Is(err, apperrors.ErrRecipeImportFetchFailed):
		appCtx.Logger.Warn().Msgf("Recipe import could not fetch the page: %s", target)
		api.RespondError(ctx, http.StatusBadGateway, apperrors.ErrRecipeImportFetchFailed)
	case errors.Is(err, context.Canceled):
		// The member left the page: nothing failed, the request was called off.
		appCtx.Logger.Debug().Msgf("Recipe import was called off: %s", target)
		api.RespondError(ctx, http.StatusRequestTimeout, apperrors.ErrRecipeImportFetchFailed)
	case errors.Is(err, apperrors.ErrInternalServer):
		appCtx.Logger.Error().Msgf("Recipe import is wired wrong: %s", target)
		ctx.JSON(http.StatusInternalServerError, api.InternalError())
	default:
		appCtx.Logger.Error().Msgf("Recipe import failed for %s: %s", target, urlFreeError(err))
		api.RespondError(ctx, http.StatusBadGateway, apperrors.ErrRecipeImportFetchFailed)
	}
}

// urlFreeError renders an error without the URL a transport error carries. The
// URL comes from the member and may hold a token, and it must not reach the
// log.
func urlFreeError(err error) string {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err.Error()
	}
	return err.Error()
}
