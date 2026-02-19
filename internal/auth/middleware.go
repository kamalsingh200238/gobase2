package auth

import (
	"fmt"

	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/labstack/echo/v4"
)

// SessionMiddleware handles session management and remember-me auto-login.
//
// The middleware flow is as follows:
//  1. Attempt to load an existing session from the session cookie.
//  2. If no valid session exists, attempt remember-me token refresh FIRST.
//     This ensures users with expired sessions but valid remember tokens
//     can still make POST requests without getting "Page Expired".
//  3. If still no session after remember-me attempt:
//     - For state-changing requests (POST/PUT/etc): reject with "Page Expired"
//     - For safe requests (GET/HEAD) on non-static paths: create guest session
//     - For static assets: skip session entirely (optimization)
//  4. Store final session in context for downstream handlers.
//  5. For state-changing requests, validate CSRF token against session.
func (a *AuthService) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// 1. Try to get existing session
		sess, err := a.getSession(c)
		if err != nil {
			// No valid session - try remember token refresh FIRST before creating guest session
			// This handles the case where session expired but remember token is still valid
			if refreshErr := a.RefreshSessionFromRememberToken(c); refreshErr == nil {
				// Remember token refresh succeeded - fetch the new session
				if refreshedSess, getErr := a.getSession(c); getErr == nil {
					sess = refreshedSess
				}
			}

			// If still no session after remember token attempt
			if sess == nil {
				// If this request changes state, fail closed: without an existing session
				// there is no server-side CSRF token to validate against.
				if a.requiresCSRFCheck(c) {
					return response.PageExpired(c)
				}

				// For safe requests (GET/HEAD), issue a guest session so pages can embed CSRF tokens.
				if a.shouldIssueGuestSession(c) {
					guest, err := a.newSession(c, nil)
					if err != nil {
						return fmt.Errorf("failed to create guest session: %w", err)
					}
					if err := a.storeSession(c, guest); err != nil {
						return fmt.Errorf("failed to store guest session: %w", err)
					}
					sess = guest
				} else {
					// Safe request, no session needed yet (e.g., static assets)
					c.Set("session", nil)
					return next(c)
				}
			}
		}

		// 2. Store session in context
		c.Set("session", sess)

		// 3. CSRF protection (for state-changing requests)
		if a.requiresCSRFCheck(c) {
			if err := a.validateCSRFToken(c, sess); err != nil {
				requestLogger(c).Warn().
					Str("session_id", sess.HashedID()).
					Msg("CSRF validation failed")
				return response.PageExpired(c)
			}
		}

		return next(c)
	}
}
