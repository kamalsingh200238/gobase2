package auth

import (
	"context"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/labstack/echo/v4"
)

// RequireAuth redirects unauthenticated users to the login page.
// It stores the originally requested URL so Login can redirect back after success.
func (a *AuthService) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		subLogger := logger.FromContext(c.Request().Context())

		sess, err := a.getSession(c)
		if err != nil {
			// No session at all (e.g. static asset path) — treat as unauthenticated
			return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
		}

		if sess.UserID == nil {
			// Store the intended URL so login can redirect back
			sess.Payload.IntendedURL = c.Request().URL.RequestURI()
			if err := a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
				return a.storeSession(c, sess, qtx)
			}); err != nil {
				subLogger.Error().Err(err).Msg("failed to persist intended URL")
			}
			return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
		}

		return next(c)
	}
}

// RequireGuest redirects authenticated users to the home page.
// Use this on login/register routes that only guests should access.
func (a *AuthService) RequireGuest(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		sess, err := a.getSession(c)
		if err != nil {
			// No session at all — treat as guest, allow through
			return next(c)
		}

		if sess.UserID == nil {
			return next(c)
		}

		return response.Redirect(c, c.Echo().Reverse(routename.HomePage))
	}
}
