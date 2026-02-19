package auth

import (
	"strings"

	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/labstack/echo/v4"
)

// RequireAuth redirects unauthenticated users to the login page.
// It stores the originally requested URL so Login can redirect back after success.
func (a *AuthService) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		sess, _ := c.Get("session").(*Session)

		if sess == nil || sess.UserID == nil {
			// Store the intended URL so login can redirect back
			if sess != nil {
				sess.Payload.IntendedURL = c.Request().URL.RequestURI()
				if err := a.storeSession(c, sess); err != nil {
					requestLogger(c).Error().Err(err).Msg("failed to persist intended URL")
				}
			}
			return response.Redirect(c, c.Echo().Reverse(routename.AuthLoginPage))
		}

		return next(c)
	}
}

// isValidIntendedURL checks that the URL is a safe relative path.
func isValidIntendedURL(u string) bool {
	return u != "" && strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//")
}

// RequireGuest redirects authenticated users to the home page.
// Use this on login/register routes that only guests should access.
func (a *AuthService) RequireGuest(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		sess, _ := c.Get("session").(*Session)

		if sess != nil && sess.UserID != nil {
			return response.Redirect(c, c.Echo().Reverse(routename.HomePage))
		}

		return next(c)
	}
}
