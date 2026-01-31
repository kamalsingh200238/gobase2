// Package auth provides authentication and session management functionality.
// It handles user registration, login, password reset, session management,
// remember-me tokens with rotation, and CSRF protection through middleware.
package auth

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/labstack/echo/v4"
)

// AuthService handles authentication related operations like registration,
// login, password reset, and session management.
type AuthService struct {
	authConfig     cfg.AuthConfig
	db             db.TxRunner
	eventPublisher *event.Publisher
}

var (
	ErrEmailTaken                 = errors.New("email is already taken")
	ErrInvalidCredentials         = errors.New("invalid credentials")
	ErrPasswordResetTokenNotFound = errors.New("password reset token not found")
	ErrSessionExpired             = errors.New("session expired")
	ErrUserNotFound               = errors.New("user not found")
)

// NewAuthService creates a new instance of AuthService.
func NewAuthService(config cfg.AuthConfig, db db.TxRunner, eventsPublisher *event.Publisher) *AuthService {
	return &AuthService{
		authConfig:     config,
		db:             db,
		eventPublisher: eventsPublisher,
	}
}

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

func (a *AuthService) IssueRememberToken(c echo.Context, userID uuid.UUID) error {
	rawToken, err := generateRandomToken(32)
	if err != nil {
		return fmt.Errorf("failed to generate random token: %w", err)
	}

	tokenHash := hashToken(rawToken)
	expiresAt := time.Now().Add(time.Duration(a.authConfig.RememberDuration) * time.Second)

	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		_, err := qtx.CreateRememberToken(c.Request().Context(), db.CreateRememberTokenParams{
			TokenHash:  tokenHash,
			UserID:     userID,
			ExpiresAt:  expiresAt,
			LastUsedAt: nil,
		})
		if err != nil {
			return fmt.Errorf("failed to store remember token: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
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
	cookie, err := c.Cookie(a.authConfig.RememberCookieName)
	if err != nil {
		// No remember token, treat as guest
		return nil
	}

	rawToken := cookie.Value
	tokenHash := hashToken(rawToken)

	// DB Transaction for atomic Rotation + Login
	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		// Lookup Token
		tokenRecord, err := qtx.GetRememberTokenByHash(c.Request().Context(), tokenHash)
		if err != nil {
			// Invalid or Expired Token
			requestLogger(c).Warn().Msg("invalid or expired remember token cleared")
			// CLEANUP: Delete invalid cookies to prevent zombie state
			a.ClearAuthCookies(c)
			return nil
		}

		// Rotate Token (Delete Old -> Create New)
		if err := qtx.DeleteRememberToken(c.Request().Context(), tokenRecord.ID); err != nil {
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
		now := time.Now()

		_, err = qtx.CreateRememberToken(c.Request().Context(), db.CreateRememberTokenParams{
			TokenHash:  newTokenHash,
			UserID:     tokenRecord.UserID,
			ExpiresAt:  newExpiresAt,
			LastUsedAt: &now,
		})
		if err != nil {
			return fmt.Errorf("failed to create rotated remember token: %w", err)
		}

		// Establish New Session
		user, err := qtx.GetUserByID(c.Request().Context(), tokenRecord.UserID)
		if err != nil {
			return fmt.Errorf("failed to get user for session refresh: %w", err)
		}

		if err := a.regenerateSession(c, &user); err != nil {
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

		requestLogger(c).Info().
			Str("user_id", tokenRecord.UserID.String()).
			Msg("remember token rotated successfully")

		return nil
	})
	if err != nil {
		// Log internal error but don't crash request, just fail auth
		requestLogger(c).Error().Err(err).Msg("failed to refresh session from remember token")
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
