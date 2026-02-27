package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/labstack/echo/v4"
)

// IssueRememberToken creates a new remember-me token for the user and sets the cookie.
// The caller is responsible for providing a transaction-bound *db.Queries (qtx).
func (a *AuthService) IssueRememberToken(c echo.Context, userID uuid.UUID, qtx *db.Queries) error {
	rawToken, err := generateRandomToken(32)
	if err != nil {
		return fmt.Errorf("failed to generate random token: %w", err)
	}

	tokenHash := hashToken(rawToken)
	expiresAt := time.Now().Add(time.Duration(a.authConfig.RememberDuration) * time.Second)

	_, err = qtx.CreateRememberToken(c.Request().Context(), db.CreateRememberTokenParams{
		TokenHash: tokenHash,
		UserID:    userID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return fmt.Errorf("failed to store remember token: %w", err)
	}

	c.SetCookie(&http.Cookie{
		Name:     a.authConfig.RememberCookieName,
		Value:    rawToken,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
	})

	return nil
}

// RefreshSessionFromRememberToken attempts to re-authenticate a user using their remember-me cookie.
// It retrieves the existing remember token, validates it, and if valid:
//   - Rotates the token (deletes old, creates new with same expiry)
//   - Creates a new authenticated session for the user
//   - Sets both the session cookie and the new remember-me cookie
//
// Returns nil on success or if no remember token exists (treated as guest).
func (a *AuthService) RefreshSessionFromRememberToken(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	cookie, err := c.Cookie(a.authConfig.RememberCookieName)
	if err != nil {
		// No remember token, treat as guest
		return nil
	}

	rawToken := cookie.Value
	tokenHash := hashToken(rawToken)

	// DB Transaction for atomic Rotation + Login
	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		// Lookup Token
		tokenRecord, err := qtx.GetRememberTokenByHash(ctx, tokenHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// Invalid or Expired Token
				subLogger.Warn().Msg("invalid or expired remember token cleared")
				// CLEANUP: Delete invalid cookies to prevent zombie state
				a.ClearAuthCookies(c)
				return nil
			}
			return fmt.Errorf("failed to lookup remember token: %w", err)
		}

		// Rotate Token (Delete Old -> Create New)
		if err := qtx.DeleteRememberToken(ctx, tokenRecord.ID); err != nil {
			return fmt.Errorf("failed to delete used remember token: %w", err)
		}

		newRawToken, err := generateRandomToken(32)
		if err != nil {
			return fmt.Errorf("failed to generate new remember token: %w", err)
		}

		newTokenHash := hashToken(newRawToken)
		// Maintain the original expiry from the consumed token. This enforces an
		// absolute hard timeout on the remember-me session (e.g., 30 days from
		// initial login) regardless of how many token rotations occur.
		newExpiresAt := tokenRecord.ExpiresAt

		_, err = qtx.CreateRememberToken(ctx, db.CreateRememberTokenParams{
			TokenHash: newTokenHash,
			UserID:    tokenRecord.UserID,
			ExpiresAt: newExpiresAt,
		})
		if err != nil {
			return fmt.Errorf("failed to create rotated remember token: %w", err)
		}

		// Establish New Session
		user, err := qtx.GetUserByID(ctx, tokenRecord.UserID)
		if err != nil {
			return fmt.Errorf("failed to get user for session refresh: %w", err)
		}

		if err := a.regenerateSession(c, &user, qtx); err != nil {
			return fmt.Errorf("failed to create session from remember token: %w", err)
		}

		// Send New Remember Cookie
		c.SetCookie(&http.Cookie{
			Name:     a.authConfig.RememberCookieName,
			Value:    newRawToken,
			Expires:  newExpiresAt,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
			Path:     "/",
		})

		subLogger.Info().
			Str("user_id", tokenRecord.UserID.String()).
			Msg("remember token rotated successfully")

		return nil
	})
	if err != nil {
		// Log internal error but don't crash request, just fail auth
		subLogger.Error().Err(err).Msg("failed to refresh session from remember token")
		a.ClearAuthCookies(c)
		return err
	}

	return nil
}

// ClearAuthCookies removes all authentication related cookies
func (a *AuthService) ClearAuthCookies(c echo.Context) {
	// Clear Session Cookie
	c.SetCookie(&http.Cookie{
		Name:     a.authConfig.SessionCookieName,
		Value:    "",
		Expires:  time.Unix(0, 0),
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		MaxAge:   -1,
	})

	// Clear Remember Token Cookie
	c.SetCookie(&http.Cookie{
		Name:     a.authConfig.RememberCookieName,
		Value:    "",
		Expires:  time.Unix(0, 0),
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		MaxAge:   -1,
	})
}
