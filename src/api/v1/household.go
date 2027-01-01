package v1

import (
	"errors"
	"github.com/Isotop7/proviant/audit"
	apperrors "github.com/Isotop7/proviant/errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Isotop7/proviant/api"
	"github.com/Isotop7/proviant/controllers"
	dbcontroller "github.com/Isotop7/proviant/controllers/database"
	"github.com/Isotop7/proviant/i18n"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/models/authentication"
	dbModel "github.com/Isotop7/proviant/models/database"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

const (
	MsgInvalidApplicationId = "invalid application id"
	MsgHouseholdNameEmpty   = "household name cannot be empty"
)

// LeaveHousehold removes the calling user from their current household and assigns them a new personal one.
// @Summary      Leave current household
// @Description  Creates a new personal household for the user. Products are moved if they were the sole member.
// @Tags         household
// @Produce      json
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/user/household/leave [post]
func LeaveHousehold(ctx *gin.Context, appCtx *AppContext) {
	user, err := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if err != nil {
		appCtx.Logger.Error().Msgf("Error getting user: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, err)
		return
	}
	oldHouseholdID := user.HouseholdID

	if shareErr := appCtx.Repos.PantryShareTokens.DeleteByUserID(appCtx.UserID); shareErr != nil {
		appCtx.Logger.Error().Msgf("Error deleting pantry share tokens on leave: %s", shareErr)
		api.RespondError(ctx, http.StatusInternalServerError, shareErr)
		return
	}

	if err := appCtx.Repos.Households.LeaveHousehold(appCtx.UserID); err != nil {
		appCtx.Logger.Error().Msgf("Error leaving household: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, err)
		return
	}

	go recordMemberLeft(audit.FromGin(ctx), appCtx.UserID, oldHouseholdID)
	ctx.JSON(http.StatusOK, api.APIResponse{Message: "Successfully left household"})
}

// CreateHousehold creates a new named household and switches the calling user to it.
// @Summary      Create and switch to a new household
// @Description  Creates a new household with the given name and assigns the user to it.
// @Tags         household
// @Accept       json
// @Produce      json
// @Param        household  body      createHouseholdRequest  true  "Household"
// @Success      200        {object}  api.APIResponse
// @Failure      400        {object}  api.APIResponse
// @Failure      500        {object}  api.APIResponse
// @Router       /api/v1/user/household/create [post]
func CreateHousehold(ctx *gin.Context, appCtx *AppContext) {
	var req createHouseholdRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		appCtx.Logger.Error().Msgf(apperrors.FormatGenericError, apperrors.ErrParseBody.Error(), err.Error())
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}

	if err := appCtx.Repos.Households.CreateAndSwitchHousehold(appCtx.UserID, req.Name); err != nil {
		appCtx.Logger.Error().Msgf("Error creating household: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, api.APIResponse{Message: "Household created and activated"})
}

// ApplyForHousehold submits a join application for an existing household.
// @Summary      Apply to join a household
// @Description  Creates a pending application for the calling user to join the specified household.
// @Tags         household
// @Produce      json
// @Param        id   path      int  true  "Household ID"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      409  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/{id}/apply [post]
func ApplyForHousehold(ctx *gin.Context, appCtx *AppContext) {
	householdID, ok := parseUintParam(ctx, appCtx.Logger, "id", "invalid household id")
	if !ok {
		return
	}

	applyErr := appCtx.Repos.Households.ApplyForHousehold(appCtx.UserID, householdID)
	switch applyErr {
	case nil:
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Application submitted"})
	case apperrors.ErrHouseholdNotFound:
		api.RespondError(ctx, http.StatusNotFound, applyErr)
	case apperrors.ErrApplicationAlreadyPending:
		api.RespondError(ctx, http.StatusConflict, applyErr)
	default:
		appCtx.Logger.Error().Msgf("Error applying for household: %s", applyErr)
		api.RespondError(ctx, http.StatusInternalServerError, applyErr)
	}
}

// GetHouseholdApplications returns all pending applications for the household the caller administrates.
// @Summary      List pending household applications
// @Description  Returns pending join applications for the household the calling user is admin of.
// @Tags         household
// @Produce      json
// @Success      200  {array}   apiModel.HouseholdApplicationResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/applications [get]
func GetHouseholdApplications(ctx *gin.Context, appCtx *AppContext) {
	applications, err := appCtx.Repos.Households.GetPendingApplicationsForAdmin(appCtx.UserID)
	switch err {
	case nil:
		ctx.JSON(http.StatusOK, apiModel.NewHouseholdApplicationResponses(applications))
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, err)
	default:
		appCtx.Logger.Error().Msgf("Error fetching applications: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, err)
	}
}

// ApproveHouseholdApplication approves a pending join application.
// @Summary      Approve a household application
// @Description  Moves the applicant into the household. Caller must be the household admin.
// @Tags         household
// @Produce      json
// @Param        id   path      int  true  "Application ID"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/applications/{id}/approve [post]
func ApproveHouseholdApplication(ctx *gin.Context, appCtx *AppContext) {
	applicationID, ok := parseUintParam(ctx, appCtx.Logger, "id", MsgInvalidApplicationId)
	if !ok {
		return
	}

	approveErr := appCtx.Repos.Households.ApproveApplication(applicationID, appCtx.UserID)
	switch approveErr {
	case nil:
		go recordMemberAdded(audit.FromGin(ctx), appCtx.UserID, applicationID)
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Application approved"})
	case apperrors.ErrApplicationNotFound:
		api.RespondError(ctx, http.StatusNotFound, approveErr)
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, approveErr)
	default:
		appCtx.Logger.Error().Msgf("Error approving application: %s", approveErr)
		api.RespondError(ctx, http.StatusInternalServerError, approveErr)
	}
}

// RejectHouseholdApplication rejects a pending join application.
// @Summary      Reject a household application
// @Description  Marks the application as rejected. Caller must be the household admin.
// @Tags         household
// @Produce      json
// @Param        id   path      int  true  "Application ID"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/applications/{id}/reject [post]
func RejectHouseholdApplication(ctx *gin.Context, appCtx *AppContext) {
	applicationID, ok := parseUintParam(ctx, appCtx.Logger, "id", MsgInvalidApplicationId)
	if !ok {
		return
	}

	rejectErr := appCtx.Repos.Households.RejectApplication(applicationID, appCtx.UserID)
	switch rejectErr {
	case nil:
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Application rejected"})
	case apperrors.ErrApplicationNotFound:
		api.RespondError(ctx, http.StatusNotFound, rejectErr)
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, rejectErr)
	default:
		appCtx.Logger.Error().Msgf("Error rejecting application: %s", rejectErr)
		api.RespondError(ctx, http.StatusInternalServerError, rejectErr)
	}
}

// UpdateHouseholdName renames the caller's household. Caller must be the household admin.
// @Summary      Rename household
// @Tags         household
// @Accept       json
// @Produce      json
// @Param        household  body      updateHouseholdNameRequest  true  "Name"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/name [patch]
func UpdateHouseholdName(ctx *gin.Context, appCtx *AppContext) {
	var req updateHouseholdNameRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		appCtx.Logger.Error().Msgf(apperrors.FormatGenericError, apperrors.ErrParseBody.Error(), err.Error())
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}

	user, userErr := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if userErr != nil {
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrInvalidUserData)
		return
	}

	updateErr := appCtx.Repos.Households.UpdateHouseholdName(user.HouseholdID, appCtx.UserID, req.Name)
	switch updateErr {
	case nil:
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Household name updated"})
	case apperrors.ErrHouseholdNotFound:
		api.RespondError(ctx, http.StatusNotFound, updateErr)
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, updateErr)
	default:
		appCtx.Logger.Error().Msgf("Error updating household name: %s", updateErr)
		api.RespondError(ctx, http.StatusInternalServerError, updateErr)
	}
}

// GetHouseholdSettings returns the caller's household settings.
// @Summary      Gets household settings
// @Description  Returns the monthly waste goal and the language of the caller's household
// @Tags         household
// @Produce      json
// @Success      200 {object} apiModel.HouseholdSettingsResponse
// @Failure      400 {object} api.APIResponse
// @Failure      500 {object} api.APIResponse
// @Router       /api/v1/household/settings [get]
// @Security     BearerAuth
func GetHouseholdSettings(ctx *gin.Context, appCtx *AppContext) {
	user, err := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if err != nil {
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrInvalidUserData)
		return
	}
	household, hErr := appCtx.Repos.Households.GetHouseholdByID(user.HouseholdID)
	if hErr != nil {
		appCtx.Logger.Error().Msgf("GetHouseholdSettings: %s", hErr)
		api.RespondError(ctx, http.StatusInternalServerError, hErr)
		return
	}
	ctx.JSON(http.StatusOK, apiModel.HouseholdSettingsResponse{
		MonthlyWasteGoalType:    household.MonthlyWasteGoalType,
		MonthlyWasteGoalCount:   household.MonthlyWasteGoalCount,
		MonthlyWasteGoalPercent: household.MonthlyWasteGoalPercent,
		Language:                household.Language,
		RequireTwoFactor:        household.RequireTwoFactor,
	})
}

// UpdateHouseholdSettings updates the monthly waste goal, the language and the
// two-factor policy of the caller's household (admin only).
// @Summary      Updates household settings
// @Description  Updates the monthly waste goal, the language and the two-factor policy of the caller's household (admin only)
// @Tags         household
// @Accept       json
// @Produce      json
// @Param        request body apiModel.UpdateHouseholdSettingsRequest true "Settings"
// @Success      200 {object} apiModel.HouseholdSettingsResponse
// @Failure      400 {object} api.APIResponse
// @Failure      403 {object} api.APIResponse
// @Failure      404 {object} api.APIResponse
// @Failure      500 {object} api.APIResponse
// @Router       /api/v1/household/settings [patch]
// @Security     BearerAuth
func UpdateHouseholdSettings(ctx *gin.Context, appCtx *AppContext) {
	var req apiModel.UpdateHouseholdSettingsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		appCtx.Logger.Error().Msgf(apperrors.FormatGenericError, apperrors.ErrParseBody.Error(), err.Error())
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}
	if req.MonthlyWasteGoalType != "" && req.MonthlyWasteGoalType != "count" && req.MonthlyWasteGoalType != "percent" {
		api.RespondError(ctx, http.StatusBadRequest, errors.New("invalid monthlyWasteGoalType"))
		return
	}
	if req.MonthlyWasteGoalType == "count" && (req.MonthlyWasteGoalCount == nil || *req.MonthlyWasteGoalCount < 0) {
		api.RespondError(ctx, http.StatusBadRequest, errors.New("monthlyWasteGoalCount must be a non-negative integer when type is 'count'"))
		return
	}
	if req.MonthlyWasteGoalType == "percent" && (req.MonthlyWasteGoalPercent == nil || *req.MonthlyWasteGoalPercent < 0 || *req.MonthlyWasteGoalPercent > 100) {
		api.RespondError(ctx, http.StatusBadRequest, errors.New("monthlyWasteGoalPercent must be between 0 and 100 when type is 'percent'"))
		return
	}
	if req.MonthlyWasteGoalType == "" {
		req.MonthlyWasteGoalCount = nil
		req.MonthlyWasteGoalPercent = nil
	}
	if req.Language != nil && *req.Language != "" && !i18n.Supported(*req.Language) {
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrUnsupportedLanguage)
		return
	}
	user, userErr := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if userErr != nil {
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrInvalidUserData)
		return
	}
	updateErr := appCtx.Repos.Households.UpdateHouseholdSettings(
		user.HouseholdID, appCtx.UserID,
		dbcontroller.HouseholdSettings{
			MonthlyWasteGoalType:    req.MonthlyWasteGoalType,
			MonthlyWasteGoalCount:   req.MonthlyWasteGoalCount,
			MonthlyWasteGoalPercent: req.MonthlyWasteGoalPercent,
			Language:                req.Language,
		},
	)
	switch updateErr {
	case nil:
		updated, getErr := appCtx.Repos.Households.GetHouseholdByID(user.HouseholdID)
		if getErr != nil {
			appCtx.Logger.Error().Msgf("UpdateHouseholdSettings: %s", getErr)
			api.RespondError(ctx, http.StatusInternalServerError, getErr)
			return
		}
		ctx.JSON(http.StatusOK, apiModel.HouseholdSettingsResponse{
			MonthlyWasteGoalType:    updated.MonthlyWasteGoalType,
			MonthlyWasteGoalCount:   updated.MonthlyWasteGoalCount,
			MonthlyWasteGoalPercent: updated.MonthlyWasteGoalPercent,
			Language:                updated.Language,
			RequireTwoFactor:        updated.RequireTwoFactor,
		})
	case apperrors.ErrHouseholdNotFound:
		api.RespondError(ctx, http.StatusNotFound, updateErr)
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, updateErr)
	default:
		appCtx.Logger.Error().Msgf("Error updating household settings: %s", updateErr)
		api.RespondError(ctx, http.StatusInternalServerError, updateErr)
	}
}

// UpdateHouseholdTwoFactorPolicy stores whether the household demands a
// second factor from its members (admin only).
// @Summary      Updates the two-factor policy of the household
// @Description  Stores whether every member of the household has to use a second factor at sign-in (admin only)
// @Tags         household
// @Accept       json
// @Produce      json
// @Param        request body map[string]bool true "Policy"
// @Success      200 {object} apiModel.HouseholdSettingsResponse
// @Failure      400 {object} api.APIResponse
// @Failure      403 {object} api.APIResponse
// @Failure      404 {object} api.APIResponse
// @Failure      500 {object} api.APIResponse
// @Router       /api/v1/household/two-factor [patch]
// @Security     BearerAuth
func UpdateHouseholdTwoFactorPolicy(ctx *gin.Context, appCtx *AppContext) {
	var req struct {
		RequireTwoFactor bool `json:"requireTwoFactor"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		appCtx.Logger.Warn().Msgf(apperrors.FormatGenericError, apperrors.ErrParseBody.Error(), err.Error())
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}

	// A policy the server does not enforce would be a promise the household
	// cannot keep, so the deployment has to offer a second factor at all.
	//
	// Withdrawing a policy always works: it is the safe direction, and it must
	// not depend on a feature that is already off — otherwise a household that
	// set the policy before the deployment turned the feature off could never
	// take it back.
	if req.RequireTwoFactor {
		enabled, configErr := twoFactorFeatureEnabled(ctx)
		if configErr != nil {
			appCtx.Logger.Error().Msgf("Error reading the two-factor configuration: %s", configErr.Error())
			api.RespondError(ctx, http.StatusInternalServerError, configErr)
			return
		}
		if !enabled {
			api.RespondErrorWithReason(ctx, http.StatusConflict, controllers.ErrTwoFactorDisabled, api.ReasonTwoFactorDisabled)
			return
		}
	}

	user, userErr := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if userErr != nil {
		api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrInvalidUserData)
		return
	}

	updateErr := appCtx.Repos.Households.UpdateHouseholdTwoFactorPolicy(user.HouseholdID, appCtx.UserID, req.RequireTwoFactor)
	switch updateErr {
	case nil:
		updated, getErr := appCtx.Repos.Households.GetHouseholdByID(user.HouseholdID)
		if getErr != nil {
			appCtx.Logger.Error().Msgf("UpdateHouseholdTwoFactorPolicy: %s", getErr)
			api.RespondError(ctx, http.StatusInternalServerError, getErr)
			return
		}
		ctx.JSON(http.StatusOK, apiModel.HouseholdSettingsResponse{
			MonthlyWasteGoalType:    updated.MonthlyWasteGoalType,
			MonthlyWasteGoalCount:   updated.MonthlyWasteGoalCount,
			MonthlyWasteGoalPercent: updated.MonthlyWasteGoalPercent,
			Language:                updated.Language,
			RequireTwoFactor:        updated.RequireTwoFactor,
		})
	case apperrors.ErrHouseholdNotFound:
		api.RespondError(ctx, http.StatusNotFound, updateErr)
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, updateErr)
	default:
		appCtx.Logger.Error().Msgf("Error updating the two-factor policy: %s", updateErr)
		api.RespondError(ctx, http.StatusInternalServerError, updateErr)
	}
}

// CancelHouseholdApplication cancels a pending application submitted by the caller.
// @Summary      Cancel own household application
// @Tags         household
// @Produce      json
// @Param        id   path      int  true  "Application ID"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/applications/{id} [delete]
func CancelHouseholdApplication(ctx *gin.Context, appCtx *AppContext) {
	applicationID, ok := parseUintParam(ctx, appCtx.Logger, "id", MsgInvalidApplicationId)
	if !ok {
		return
	}

	cancelErr := appCtx.Repos.Households.CancelApplication(applicationID, appCtx.UserID)
	switch cancelErr {
	case nil:
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Application cancelled"})
	case apperrors.ErrApplicationNotFound:
		api.RespondError(ctx, http.StatusNotFound, cancelErr)
	case apperrors.ErrNotApplicationApplicant:
		api.RespondError(ctx, http.StatusForbidden, cancelErr)
	default:
		appCtx.Logger.Error().Msgf("Error cancelling application: %s", cancelErr)
		api.RespondError(ctx, http.StatusInternalServerError, cancelErr)
	}
}

// GetHouseholdActivity returns the activity feed for the caller's household.
// @Summary      Get household activity feed
// @Description  Returns paginated activity log entries for the household the caller belongs to.
// @Tags         household
// @Produce      json
// @Param        limit  query     int  false  "Max entries to return (default 50, max 100)"
// @Param        offset query     int  false  "Number of entries to skip (default 0)"
// @Success      200    {object}  api.ActivityLogResponse
// @Failure      400    {object}  api.APIResponse
// @Failure      500    {object}  api.APIResponse
// @Router       /api/v1/household/activity [get]
func GetHouseholdActivity(ctx *gin.Context, appCtx *AppContext) {
	limit := 50
	if l := ctx.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
			limit = min(limit, 100)
		}
	}

	offset := 0
	if o := ctx.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	user, err := appCtx.Repos.Users.GetUserByID(appCtx.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Unknown caller is a client error; siblings answer the same way.
			appCtx.Logger.Warn().Msgf("GetHouseholdActivity: unknown user: %s", err)
			api.RespondError(ctx, http.StatusBadRequest, apperrors.ErrInvalidUserID)
			return
		}
		// A lookup failure is a server-side problem, not a bad caller.
		appCtx.Logger.Error().Msgf("GetHouseholdActivity: failed to get user: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	logs, err := appCtx.Repos.ActivityLogs.GetByHousehold(ctx, user.HouseholdID, limit, offset)
	if err != nil {
		appCtx.Logger.Error().Msgf("GetHouseholdActivity: failed to get activity logs: %s", err)
		api.RespondError(ctx, http.StatusInternalServerError, err)
		return
	}

	total, countErr := appCtx.Repos.ActivityLogs.GetByHouseholdCount(ctx, user.HouseholdID)
	if countErr != nil {
		appCtx.Logger.Error().Msgf("GetHouseholdActivity: failed to count activity logs: %s", countErr)
		api.RespondError(ctx, http.StatusInternalServerError, countErr)
		return
	}

	entries := make([]apiModel.ActivityEntry, 0, len(logs))
	for i := range logs {
		log := &logs[i]
		entries = append(entries, apiModel.ActivityEntry{
			UserID:      log.UserID,
			UserName:    log.UserName,
			Action:      log.Action,
			ProductID:   log.ProductID,
			ProductName: log.ProductName,
			Quantity:    log.Quantity,
			WasteCause:  log.WasteCause,
			Timestamp:   log.Timestamp.Format(time.RFC3339),
		})
	}

	ctx.JSON(http.StatusOK, apiModel.ActivityLogResponse{
		Activities: entries,
		Total:      total,
		Limit:      limit,
		Offset:     offset,
	})
}

// RemoveHouseholdMember removes a member from the caller's household. Caller must be the admin.
// @Summary      Remove a household member
// @Tags         household
// @Produce      json
// @Param        userId  path      int  true  "User ID to remove"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/members/{userId} [delete]
func RemoveHouseholdMember(ctx *gin.Context, appCtx *AppContext) {
	memberID, ok := parseUintParam(ctx, appCtx.Logger, "userId", apperrors.ErrInvalidUserID.Error())
	if !ok {
		return
	}

	removeErr := appCtx.Repos.Households.RemoveMemberFromHousehold(memberID, appCtx.UserID)
	switch removeErr {
	case nil:
		go recordMemberRemoved(audit.FromGin(ctx), appCtx.UserID, memberID)
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Member removed from household"})
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, removeErr)
	case apperrors.ErrMemberNotInHousehold:
		api.RespondError(ctx, http.StatusNotFound, removeErr)
	case apperrors.ErrCannotRemoveAdmin:
		api.RespondError(ctx, http.StatusBadRequest, removeErr)
	default:
		appCtx.Logger.Error().Msgf("Error removing member: %s", removeErr)
		api.RespondError(ctx, http.StatusInternalServerError, removeErr)
	}
}

// UpdateHouseholdMemberRole changes a member's role in the household. Caller must be the admin.
// @Summary      Update household member role
// @Tags         household
// @Accept       json
// @Produce      json
// @Param        userId  path      int  true  "User ID"
// @Param        role    body      updateHouseholdMemberRoleRequest  true  "New role"
// @Success      200  {object}  api.APIResponse
// @Failure      400  {object}  api.APIResponse
// @Failure      403  {object}  api.APIResponse
// @Failure      404  {object}  api.APIResponse
// @Failure      500  {object}  api.APIResponse
// @Router       /api/v1/household/members/{userId}/role [patch]
func UpdateHouseholdMemberRole(ctx *gin.Context, appCtx *AppContext) {
	memberID, ok := parseUintParam(ctx, appCtx.Logger, "userId", apperrors.ErrInvalidUserID.Error())
	if !ok {
		return
	}

	var req updateHouseholdMemberRoleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		appCtx.Logger.Error().Msgf(apperrors.FormatGenericError, apperrors.ErrParseBody.Error(), err.Error())
		api.RespondError(ctx, http.StatusBadRequest, err)
		return
	}

	if req.Role != authentication.RoleAdmin && req.Role != authentication.RoleMember && req.Role != authentication.RoleViewer {
		api.RespondError(ctx, http.StatusBadRequest, errors.New("invalid role"))
		return
	}

	updateErr := appCtx.Repos.Households.SetHouseholdMemberRole(memberID, appCtx.UserID, req.Role)
	switch updateErr {
	case nil:
		ctx.JSON(http.StatusOK, api.APIResponse{Message: "Member role updated"})
	case apperrors.ErrNotHouseholdAdmin:
		api.RespondError(ctx, http.StatusForbidden, updateErr)
	case apperrors.ErrMemberNotInHousehold:
		api.RespondError(ctx, http.StatusNotFound, updateErr)
	case apperrors.ErrInsufficientRole:
		api.RespondError(ctx, http.StatusBadRequest, updateErr)
	default:
		appCtx.Logger.Error().Msgf("Error updating member role: %s", updateErr)
		api.RespondError(ctx, http.StatusInternalServerError, updateErr)
	}
}

func parseUintParam(ctx *gin.Context, logger *zerolog.Logger, paramName, invalidMsg string) (uint, bool) {
	param := ctx.Param(paramName)
	val, err := strconv.ParseUint(param, 10, 64)
	if err != nil {
		logger.Warn().Msgf(apperrors.FormatInvalidRequestId, param)
		api.RespondError(ctx, http.StatusBadRequest, errors.New(invalidMsg))
		return 0, false
	}
	return uint(val), true
}

type createHouseholdRequest struct {
	Name string `json:"name" binding:"required,min=1,max=100"`
}

type updateHouseholdNameRequest struct {
	Name string `json:"name" binding:"required,min=1,max=100"`
}

type updateHouseholdMemberRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

func recordMemberLeft(values audit.Values, userID uint, householdID uint) {
	values.Log(userID, dbModel.AuditActionMemberLeft, map[string]uint{"household_id": householdID})
}

func recordMemberAdded(values audit.Values, adminID uint, applicationID uint) {
	values.Log(adminID, dbModel.AuditActionMemberAdded, map[string]uint{"application_id": applicationID})
}

func recordMemberRemoved(values audit.Values, adminID uint, removedUserID uint) {
	values.Log(adminID, dbModel.AuditActionMemberRemoved, map[string]uint{"removed_user_id": removedUserID})
}
