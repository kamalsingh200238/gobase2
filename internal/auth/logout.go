package auth

import (
	"context"
	"fmt"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/labstack/echo/v4"
)

// Logout handles user logout by cleaning up the current device's auth state:
// the remember token from this device's cookie, the session record, and cookies.
func (a *AuthService) Logout(c echo.Context) error {
	subLogger := logger.FromContext(c.Request().Context())

	sess, err := a.getSession(c)
	if err != nil {
		// No valid session — just clear cookies and redirect
		a.ClearAuthCookies(c)
		return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
	}

	// Delete remember token and session in a single transaction
	err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
		// Delete remember token if present
		if cookie, err := c.Cookie(a.authConfig.RememberCookieName); err == nil {
			tokenHash := hashToken(cookie.Value)
			tokenRecord, err := qtx.GetRememberTokenByHash(ctx, tokenHash)
			if err == nil {
				if err := qtx.DeleteRememberToken(ctx, tokenRecord.ID); err != nil {
					return fmt.Errorf("failed to delete remember token: %w", err)
				}
			}
			// If token not found, continue — nothing to delete
		}

		// Delete session
		if err := qtx.DeleteSessionByID(ctx, sess.ID); err != nil {
			return fmt.Errorf("failed to delete session: %w", err)
		}

		return nil
	})
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to logout")
		return response.InternalServerError(c)
	}

	a.ClearAuthCookies(c)

	subLogger.Info().
		Str("session_id", sess.HashedID()).
		Msg("user logged out")

	return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
}
