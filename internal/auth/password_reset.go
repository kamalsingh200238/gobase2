package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/gookit/validate"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/kamalsingh200238/gobase/pkg/ui/components"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

type resetPasswordReq struct {
	Password        string `form:"password"              validate:"required|min_len:8|password"`
	ConfirmPassword string `form:"password_confirmation" validate:"required"`
}

func (r resetPasswordReq) Messages() map[string]string {
	return validate.MS{
		"Password.required": "Password is required",
		"Password.min_len":  "Password length less then 8 chars",
	}
}

func (a *AuthService) ShowPasswordResetPage(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	token := c.QueryParam("token")
	if token == "" {
		return response.Render(c, http.StatusOK, components.PasswordResetTokenExpired())
	}

	// Verify token is valid by looking up user
	tokenHash := hashToken(token)
	err := a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetUserByPasswordResetToken(ctx, tokenHash)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return response.Render(c, http.StatusOK, components.PasswordResetTokenExpired())
		}
		subLogger.Error().Err(err).Msg("failed to validate password reset token")
		return response.InternalServerError(c)
	}

	sess, err := a.getSession(c)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}

	return response.Render(
		c,
		http.StatusOK,
		pages.PasswordResetPage(c, pages.PasswordResetFormData{Token: token}, map[string]string{}, sess.Payload.CSRF),
	)
}

func (a *AuthService) ResetPassword(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	token := c.QueryParam("token")
	if token == "" {
		return response.Render(c, http.StatusOK, components.PasswordResetTokenExpired())
	}

	var req resetPasswordReq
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
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.PasswordResetPage(
				c,
				pages.PasswordResetFormData{Token: token},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	if req.Password != req.ConfirmPassword {
		errs := map[string]string{
			"ConfirmPassword": "Passwords do not match",
		}
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.PasswordResetPage(
				c,
				pages.PasswordResetFormData{Token: token},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	// Hash password before entering the transaction to avoid holding a DB lock during bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to hash password")
		return response.InternalServerError(c)
	}

	tokenHash := hashToken(token)

	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		// Re-validate token inside transaction
		user, err := qtx.GetUserByPasswordResetToken(ctx, tokenHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrTokenExpired
			}
			return err
		}

		if _, err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
			PasswordHash: string(hashedPassword),
			ID:           user.ID,
		}); err != nil {
			return err
		}

		if err := qtx.DeletePasswordResetToken(ctx, tokenHash); err != nil {
			return err
		}

		if err := qtx.DeleteAllSessionsForUser(ctx, &user.ID); err != nil {
			return err
		}

		if err := qtx.DeleteAllRememberTokensForUser(ctx, user.ID); err != nil {
			return err
		}

		subLogger.Info().Str("user_id", user.ID.String()).Msg("password reset successfully")

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrTokenExpired) {
			return response.Render(c, http.StatusOK, components.PasswordResetTokenExpired())
		}
		subLogger.Error().Err(err).Msg("failed to reset password")
		return response.InternalServerError(c)
	}

	return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
}
