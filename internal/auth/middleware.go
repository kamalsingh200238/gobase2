package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/kamalsingh200238/gobase/pkg/logger"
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
		subLogger := logger.FromContext(c.Request().Context())

		// Try to load existing session from cookie → DB
		var sess *Session
		if cookie, err := c.Cookie(a.authConfig.SessionCookieName); err == nil {
			err = a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
				var err error
				sess, err = a.loadSessionFromDB(c, cookie.Value, qtx)
				return err
			})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, ErrSessionExpired) {
				subLogger.Error().Err(err).Msg("session lookup failed")
				return response.InternalServerError(c)
			}
		}

		// No valid session — try remember token refresh.
		// This handles the case where session expired but remember token is still valid.
		// If refresh is a no-op (no remember cookie), sess stays nil and falls through
		// to guest session creation below.
		if sess == nil {
			if err := a.RefreshSessionFromRememberToken(c); err == nil {
				sess, _ = a.getSession(c)
			}
		}

		// Still no session — create guest or reject
		if sess == nil {
			if a.requiresCSRFCheck(c) {
				return response.PageExpired(c)
			}

			if a.shouldIssueGuestSession(c) {
				guest, err := a.newSession(c, nil)
				if err != nil {
					subLogger.Error().Err(err).Msg("failed to create guest session")
					return response.InternalServerError(c)
				}
				if err := a.db.WithTransaction(c.Request().Context(), func(ctx context.Context, qtx *db.Queries) error {
					return a.storeSession(c, guest, qtx)
				}); err != nil {
					subLogger.Error().Err(err).Msg("failed to store guest session")
					return response.InternalServerError(c)
				}
				sess = guest
			} else {
				// Static asset — no session needed
				c.Set("session", nil)
				return next(c)
			}
		}

		// Session resolved — set in context and enrich request-scoped logger
		c.Set("session", sess)

		enriched := subLogger.With().Str("session_id", sess.HashedID())
		if sess.UserID != nil {
			enriched = enriched.Str("user_id", sess.UserID.String())
		}
		newLogger := enriched.Logger()
		c.SetRequest(c.Request().WithContext(newLogger.WithContext(c.Request().Context())))

		// CSRF protection (for state-changing requests)
		if a.requiresCSRFCheck(c) {
			if err := a.validateCSRFToken(c, sess); err != nil {
				subLogger.Warn().
					Str("session_id", sess.HashedID()).
					Msg("CSRF validation failed")
				return response.PageExpired(c)
			}
		}

		return next(c)
	}
}
