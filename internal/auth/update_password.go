package auth

import (
	"context"
	"net/http"

	"github.com/angelofallars/htmx-go"
	"github.com/gookit/validate"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/kamalsingh200238/gobase/pkg/ui/components"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

type updatePasswordReq struct {
	Password                string `form:"password"                  validate:"required"`
	NewPassword             string `form:"new_password"              validate:"required|min_len:8|password"`
	NewPasswordConfirmation string `form:"new_password_confirmation" validate:"required"`
}

func (r updatePasswordReq) Messages() map[string]string {
	return validate.MS{
		"Password.required":                "Current password is required",
		"NewPassword.required":             "New password is required",
		"NewPassword.min_len":              "New password must be at least 8 characters",
		"NewPasswordConfirmation.required": "Password confirmation is required",
	}
}

// UpdatePassword handles authenticated password changes.
// It verifies the current password, updates to the new one, invalidates other
// sessions and remember tokens, and regenerates the current session ID.
func (a *AuthService) UpdatePassword(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	var req updatePasswordReq
	if err := c.Bind(&req); err != nil {
		subLogger.Error().Err(err).Msg("failed to read form data from request")
		return response.InternalServerError(c)
	}

	sess, err := a.getSession(c)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}

	v := validate.Struct(req)
	if !v.Validate() {
		errs := validation.FormatValidationErrors(v.Errors.All())
		return renderUpdatePasswordDialog(c, errs)
	}

	if req.NewPassword != req.NewPasswordConfirmation {
		return renderUpdatePasswordDialog(c, map[string]string{
			"NewPasswordConfirmation": "Passwords do not match",
		})
	}

	// User ID from session — never from request (prevents IDOR)
	if sess.UserID == nil {
		subLogger.Error().Msg("update password called without authenticated session")
		return response.InternalServerError(c)
	}
	userID := *sess.UserID

	var user db.User
	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		user, err = qtx.GetUserByID(ctx, userID)
		return err
	})
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to fetch user for password update")
		return response.InternalServerError(c)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return renderUpdatePasswordDialog(c, map[string]string{
			"Password": "Incorrect password",
		})
	}

	// Hash outside transaction to avoid holding a DB lock during bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to hash new password")
		return response.InternalServerError(c)
	}

	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		if _, err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			PasswordHash: string(hashedPassword),
			ID:           user.ID,
		}); err != nil {
			return err
		}

		if err := qtx.DeleteOtherSessionsForUser(ctx, db.DeleteOtherSessionsForUserParams{
			UserID: &user.ID,
			ID:     sess.ID,
		}); err != nil {
			return err
		}

		if err := qtx.DeleteAllRememberTokensForUser(ctx, user.ID); err != nil {
			return err
		}

		// OWASP: regenerate session ID after privilege-level change
		if err := a.regenerateSession(c, &user, qtx); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to update password")
		return response.InternalServerError(c)
	}

	subLogger.Info().Str("user_id", user.ID.String()).Msg("password updated successfully")

	return response.Render(c, http.StatusOK, components.Toast("Password updated successfully", "success"))
}

// renderUpdatePasswordDialog re-renders the dialog with validation errors.
// Uses HTMX retarget so the response replaces the dialog instead of appending to #toast-wrapper.
func renderUpdatePasswordDialog(c echo.Context, errs map[string]string) error {
	err := htmx.NewResponse().
		Retarget("#update-password-dialog").
		Reswap(htmx.SwapOuterHTML).
		Write(c.Response().Writer)
	if err != nil {
		logger.FromContext(c.Request().Context()).Err(err).Msg("failed to write htmx headers")
		return err
	}

	return response.Render(c, http.StatusUnprocessableEntity, components.UpdatePasswordDialog(c, errs))
}
