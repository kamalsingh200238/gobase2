package auth

import (
	"fmt"
	"net/http"
	"time"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/labstack/echo/v4"
)

// RefreshSessionFromRememberToken attempts to re-authenticate a user using a valid remember token.
// It implements token rotation (security best practice).
func (a *AuthService) RefreshSessionFromRememberToken(c echo.Context) error {
	cookie, err := c.Cookie(a.authConfig.RememberCookieName)
	if err != nil {
		return nil // No remember token, treat as guest
	}

	rawToken := cookie.Value
	tokenHash := HashToken(rawToken)

	// DB Transaction for atomic Rotation + Login
	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		// 1. Lookup Token
		tokenRecord, err := qtx.GetRememberTokenByHash(c.Request().Context(), tokenHash)
		if err != nil {
			// Invalid or Expired Token -> Potential theft or just expired
			// CLEANUP: Delete invalid cookies to prevent zombie state
			a.ClearAuthCookies(c)
			return nil
		}

		// 2. Rotate Token (Delete Old -> Create New)
		if err := qtx.DeleteRememberToken(c.Request().Context(), tokenRecord.ID); err != nil {
			return fmt.Errorf("failed to delete used remember token: %w", err)
		}

		newRawToken, err := GenerateRandomToken()
		if err != nil {
			return fmt.Errorf("failed to generate new remember token: %w", err)
		}

		newTokenHash := HashToken(newRawToken)
		// Crucial: Cap expiry at original 30 days, or refresh it?
		// Plan says: "SAME expiration time or capped". Let's use the original expiration
		// to enforce absolute hard timeout on the persistent session.
		newExpiresAt := tokenRecord.ExpiresAt

		// Optimization: If close to expiry (e.g. < 2 days), maybe extend?
		// For now, strict adherence to plan: Keep original expiry.
		_, err = qtx.CreateRememberToken(c.Request().Context(), db.CreateRememberTokenParams{
			TokenHash: newTokenHash,
			UserID:    tokenRecord.UserID,
			ExpiresAt: newExpiresAt,
		})
		if err != nil {
			return fmt.Errorf("failed to create rotated remember token: %w", err)
		}

		// 3. Establish New Session
		user, err := qtx.GetUserByID(c.Request().Context(), tokenRecord.UserID)
		if err != nil {
			return fmt.Errorf("failed to get user for session refresh: %w", err)
		}

		if err := a.sessionManager.RegenerateSession(c, &db.User{
			ID:       user.ID,
			FullName: user.FullName,
			Email:    user.Email,
		}); err != nil {
			return fmt.Errorf("failed to create session from remember token: %w", err)
		}

		// 4. Send New Remember Cookie
		c.SetCookie(&http.Cookie{
			Name:     a.authConfig.RememberCookieName,
			Value:    newRawToken,
			Expires:  newExpiresAt,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
			Path:     "/",
		})

		return nil
	})
	if err != nil {
		// Log internal error but don't crash request, just fail auth
		// log.Error().Err(err).Msg("failed to refresh session from remember token")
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
