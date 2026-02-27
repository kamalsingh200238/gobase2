package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gookit/validate"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	urlbuilder "github.com/kamalsingh200238/gobase/internal/url-builder"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/kamalsingh200238/gobase/pkg/ui/components"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
)

const maxForgotPasswordRequestsPerHour = 5

type forgotPasswordReq struct {
	Email string `form:"email" validate:"required|email"`
}

func (r forgotPasswordReq) Messages() map[string]string {
	return validate.MS{
		"Email.required": "Email is required",
		"Email.email":    "Email is invalid",
	}
}

func (a *AuthService) ShowForgotPasswordPage(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	sess, err := a.getSession(c)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}
	return response.Render(
		c,
		http.StatusOK,
		pages.ForgotPasswordPage(c, pages.ForgotPasswordFormData{}, map[string]string{}, sess.Payload.CSRF),
	)
}

func (a *AuthService) ForgotPassword(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	var req forgotPasswordReq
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
			pages.ForgotPasswordPage(
				c,
				pages.ForgotPasswordFormData{Email: req.Email},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	email := strings.ToLower(req.Email)

	var user db.User
	var rawToken string
	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		count, err := qtx.CountPasswordResetTokensSince(
			ctx,
			db.CountPasswordResetTokensSinceParams{
				Email:     email,
				CreatedAt: time.Now().Add(-1 * time.Hour),
			},
		)
		if err != nil {
			return fmt.Errorf("failed to count reset tokens: %w", err)
		}

		if count >= maxForgotPasswordRequestsPerHour {
			return ErrRateLimited
		}

		user, err = qtx.GetUserByEmail(ctx, email)
		if err != nil {
			return fmt.Errorf("failed to get user by email: %w", err)
		}

		rawToken, err = generateRandomToken(32)
		if err != nil {
			return fmt.Errorf("failed to generate reset token: %w", err)
		}

		_, err = qtx.CreatePasswordResetToken(ctx, db.CreatePasswordResetTokenParams{
			TokenHash: hashToken(rawToken),
			UserID:    user.ID,
			ExpiresAt: time.Now().Add(15 * time.Minute),
		})
		if err != nil {
			return fmt.Errorf("failed to create reset token: %w", err)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrRateLimited) {
			subLogger.Warn().Str("email", email).Msg("forgot password rate limited")
			return response.Render(c, http.StatusOK, components.PasswordResetEmailSentConfirmation())
		}
		if errors.Is(err, pgx.ErrNoRows) {
			// Silently return success — anti-enumeration
			return response.Render(c, http.StatusOK, components.PasswordResetEmailSentConfirmation())
		}
		subLogger.Error().Err(err).Msg("failed to create password reset token")
		return response.InternalServerError(c)
	}

	// Build full reset URL with raw token
	ub := urlbuilder.New(routename.AuthPasswordResetPage)
	ub.Query("token", rawToken)
	resetURL := ub.URL(c)

	// Publish event for async email delivery
	if err := a.eventPublisher.PublishUserForgotPassword(user.FullName, user.Email, resetURL); err != nil {
		subLogger.Error().Err(err).Msg("failed to publish forgot password event")
		return response.InternalServerError(c)
	}

	subLogger.Info().Str("user_id", user.ID.String()).Msg("password reset token created")

	return response.Render(c, http.StatusOK, components.PasswordResetEmailSentConfirmation())
}
