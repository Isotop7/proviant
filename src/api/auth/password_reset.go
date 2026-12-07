package auth

import (
	"context"
	"errors"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Isotop7/proviant/api"
	"github.com/Isotop7/proviant/controllers"
	apperrors "github.com/Isotop7/proviant/errors"
	"github.com/Isotop7/proviant/i18n"
	"github.com/Isotop7/proviant/models/authentication"
	"github.com/Isotop7/proviant/models/configuration"
	"github.com/Isotop7/proviant/util"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	forgotPasswordResponseGeneric = "If an account with that email address exists, a password reset link has been sent." //nolint:gosec // G101: user-facing message, not a credential
	passwordResetResponseOK       = "Password has been reset successfully."

	// passwordResetEmailTimeout caps the per-send SMTP attempt. A stalled
	// SMTP server must not leak goroutines or hold buffers indefinitely.
	passwordResetEmailTimeout = 30 * time.Second
)

type forgotPasswordRequest struct {
	MailAddress string `json:"mailAddress" binding:"required"`
}

type resetPasswordRequest struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// ForgotPassword starts a self-service password reset by emailing a reset link.
// Always returns the same response to avoid leaking which addresses are
// registered, and silently skips users with unverified email addresses.
// @Summary      Requests a password reset
// @Description  Sends a password reset link to the given email address. Always returns the same generic response so registered addresses are not leaked
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body forgotPasswordRequest true "Mail address"
// @Success      200 {object} api.APIResponse
// @Failure      400 {object} api.APIResponse
// @Router       /auth/forgot-password [post]
func ForgotPassword(ctx *gin.Context) {
	logger, ok := mustGetLogger(ctx)
	if !ok {
		return
	}

	repos, ok := mustGetRepos(ctx, logger)
	if !ok {
		return
	}

	var req forgotPasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, errors.New("mailAddress is required"), api.ReasonPasswordResetRequestInvalid)
		return
	}

	mailAddress := strings.ToLower(strings.TrimSpace(req.MailAddress))
	if mailAddress == "" {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, errors.New("mailAddress is required"), api.ReasonPasswordResetRequestInvalid)
		return
	}

	respondGenericOK := func() {
		ctx.JSON(http.StatusOK, api.APIResponse{Message: forgotPasswordResponseGeneric})
	}

	user, userErr := repos.Users.GetUserByMailAddress(mailAddress)
	if userErr != nil {
		if userErr != gorm.ErrRecordNotFound {
			logger.Error().Msgf("Error looking up user by mail address: %s", userErr.Error())
		}
		respondGenericOK()
		return
	}

	// Refuse to issue a reset for accounts whose email has never been
	// verified. This prevents an attacker who registered with a victim's
	// address (and thus receives signup mail at that address) from taking
	// over the account via password reset. The response is identical to
	// the not-found path so registration state is not leaked.
	if user.EmailVerifiedAt == nil {
		logger.Debug().Msgf("Skipping password reset for unverified email %s", mailAddress)
		respondGenericOK()
		return
	}

	nc, ncOk := getNotificationController(ctx)
	if !ncOk {
		respondGenericOK()
		return
	}
	proviantConfigVal, pcOk := ctx.Get(util.ContextKeyProviantConfig)
	if !pcOk {
		respondGenericOK()
		return
	}
	proviantConfig, ok := proviantConfigVal.(*configuration.ProviantConfiguration)
	if !ok {
		respondGenericOK()
		return
	}

	token, expiresAt, tokenErr := controllers.GeneratePasswordResetToken()
	if tokenErr != nil {
		logger.Error().Msgf("Failed to generate password reset token: %s", tokenErr.Error())
		respondGenericOK()
		return
	}

	if err := repos.Users.InvalidatePendingPasswordResetsForUser(user.ID); err != nil {
		logger.Warn().Msgf("Failed to invalidate pending password resets for user %d: %s", user.ID, err.Error())
	}
	if err := repos.Users.CreatePasswordReset(user.ID, token, expiresAt, ctx.ClientIP()); err != nil {
		logger.Error().Msgf("Failed to create password reset record: %s", err.Error())
		respondGenericOK()
		return
	}

	// Fire-and-forget the SMTP send with a bounded timeout and panic
	// recovery so a stalled or buggy mail server cannot leak goroutines.
	householdLanguage := ""
	if household, householdErr := repos.Users.GetHouseholdByID(user.HouseholdID); householdErr == nil {
		householdLanguage = household.Language
	}
	lang := i18n.ResolveLanguage(user.Language, householdLanguage, "")
	go func(email, name, rawToken, baseURL string, exp time.Time, lang string) {
		defer func() {
			if r := recover(); r != nil {
				logger.Error().Msgf("Panic in password reset email goroutine: %v\n%s", r, debug.Stack())
			}
		}()
		sendCtx, cancel := context.WithTimeout(context.Background(), passwordResetEmailTimeout)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			done <- nc.SendPasswordReset(email, name, rawToken, baseURL, exp, lang)
		}()
		select {
		case sendErr := <-done:
			if sendErr != nil {
				logger.Error().Msgf("Failed to send password reset email: %s", sendErr.Error())
			} else {
				logger.Info().Msgf("Password reset email sent to %s", email)
			}
		case <-sendCtx.Done():
			logger.Error().Msgf("Password reset email send to %s timed out after %s", email, passwordResetEmailTimeout)
		}
	}(user.MailAddress, user.EffectiveName(), token, proviantConfig.Server.BaseURL, expiresAt, lang)

	respondGenericOK()
}

// ResetPassword consumes a password reset token and updates the user's
// password. The token is validated and consumed atomically: bcrypt and
// password policy checks only run after the token has been confirmed valid
// and not already consumed, so unauthenticated callers cannot force the
// server to do expensive CPU work.
// @Summary      Resets a password
// @Description  Consumes a password reset token and sets the new password. The token is single-use and expires
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body resetPasswordRequest true "Token and new password"
// @Success      200 {object} api.APIResponse
// @Failure      400 {object} api.APIResponse
// @Failure      500 {object} api.APIResponse
// @Router       /auth/reset-password [post]
func ResetPassword(ctx *gin.Context) {
	logger, ok := mustGetLogger(ctx)
	if !ok {
		return
	}

	repos, ok := mustGetRepos(ctx, logger)
	if !ok {
		return
	}

	var req resetPasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, errors.New("token and password are required"), api.ReasonPasswordResetRequestInvalid)
		return
	}

	// Look up the token first. Only after the token is confirmed valid do
	// we run the (potentially expensive) password policy and bcrypt work.
	reset, lookupErr := repos.Users.GetPasswordResetByToken(req.Token)
	if lookupErr != nil {
		if lookupErr == gorm.ErrRecordNotFound {
			api.RespondErrorWithReason(ctx, http.StatusBadRequest, apperrors.ErrPasswordResetTokenInvalid, api.ReasonPasswordResetTokenInvalid)
			return
		}
		logger.Error().Msgf("Error looking up password reset token: %s", lookupErr.Error())
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	if reset.UsedAt != nil {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, apperrors.ErrPasswordResetTokenUsed, api.ReasonPasswordResetTokenUsed)
		return
	}

	now := time.Now()
	if !now.Before(reset.ExpiresAt) {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, apperrors.ErrPasswordResetTokenExpired, api.ReasonPasswordResetTokenExpired)
		return
	}

	passwordValidator := passwordValidatorFromContext(ctx)
	login := authentication.Login{
		Username: "_reset_", // unused for validation; only password is checked
		Password: req.Password,
	}
	if validationErr := login.IsValidWithValidator(passwordValidator); validationErr != nil {
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, validationErr, passwordPolicyReason(validationErr))
		return
	}

	hashedPassword, hashErr := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if hashErr != nil {
		logger.Error().Msgf("Failed to hash new password: %s", hashErr.Error())
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}

	consumed, consumeErr := repos.Users.ApplyPasswordReset(reset.UserID, reset.TokenHash, string(hashedPassword), now)
	if consumeErr != nil {
		logger.Error().Msgf("Failed to apply password reset for user %d: %s", reset.UserID, consumeErr.Error())
		api.RespondError(ctx, http.StatusInternalServerError, apperrors.ErrInternalServer)
		return
	}
	if !consumed {
		// Token was valid at lookup time but was consumed by a concurrent
		// request before our update landed, or it expired between the
		// check and the transaction. Treat as "already used" — the user
		// has not had their password changed.
		api.RespondErrorWithReason(ctx, http.StatusBadRequest, apperrors.ErrPasswordResetTokenUsed, api.ReasonPasswordResetTokenUsed)
		return
	}

	logger.Info().Msgf("Password reset successfully for user ID %d", reset.UserID)
	ctx.JSON(http.StatusOK, api.APIResponse{Message: passwordResetResponseOK})
}

// passwordPolicyReason names the policy refusal for the client, so a page can
// answer in its own language instead of echoing the English prose. An error it
// does not know leaves the reason empty, and the response then carries the
// prose alone.
func passwordPolicyReason(err error) string {
	switch {
	case errors.Is(err, apperrors.ErrPasswordTooShort):
		return api.ReasonPasswordTooShort
	case errors.Is(err, apperrors.ErrPasswordUppercaseRequired):
		return api.ReasonPasswordUppercaseRequired
	case errors.Is(err, apperrors.ErrPasswordDigitRequired):
		return api.ReasonPasswordDigitRequired
	case errors.Is(err, apperrors.ErrPasswordSpecialRequired):
		return api.ReasonPasswordSpecialRequired
	case errors.Is(err, apperrors.ErrPasswordBreached):
		return api.ReasonPasswordBreached
	default:
		return ""
	}
}
