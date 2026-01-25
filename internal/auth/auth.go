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
	db             *db.DAO
	eventPublisher *event.Publisher
	sessionManager *sessionManager
}

var (
	ErrEmailTaken                 = errors.New("email is already taken")
	ErrInvalidCredentials         = errors.New("invalid credentials")
	ErrPasswordResetTokenNotFound = errors.New("password reset token not found")
	ErrUserNotFound               = errors.New("user not found")
)

// NewAuthService creates a new instance of AuthService.
func NewAuthService(config cfg.AuthConfig, db *db.DAO, eventsPublisher *event.Publisher) (*AuthService, error) {
	sm, err := newSessionManager(
		config.SessionCookieName,
		db,
		config.SessionDuration,
	)
	if err != nil {
		return nil, err
	}

	return &AuthService{
		authConfig:     config,
		db:             db,
		eventPublisher: eventsPublisher,
		sessionManager: sm,
	}, nil
}

// Middleware handles session management and remember-me auto-login.
//
// The middleware flow is as follows:
// 1. Attempt to load an existing session from the session cookie.
//   - If loading fails or no session exists:
//   - If the request method is "safe" (GET/HEAD), a new guest session is created.
//   - If the request modifies state (POST/PUT/etc), the request is rejected (Page Expired)
//     to prevent CSRF attacks without a valid token source.
//     2. If a session is loaded but has no UserID (guest session), attempt to "auto-login"
//     using the "Remember Me" cookie if present.
//   - On success, the session is upgraded to a user session.
//   - On failure (invalid token), we continue with the guest session.
//     3. Store the final session object in the context for downstream handlers.
//     4. For state-changing requests, validate the CSRF token against the session.
func (a *AuthService) Middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// 1. Try to get existing session
		sess, err := a.sessionManager.getSession(c)
		if err != nil {
			// If this request changes state, fail closed: without an existing session
			// there is no server-side CSRF token to validate against.
			if a.sessionManager.requiresCSRFCheck(c) {
				return response.PageExpired(c)
			}

			// For safe requests (GET/HEAD), issue a guest session so pages can embed CSRF tokens.
			if a.sessionManager.shouldIssueGuestSession(c) {
				guest, err := a.sessionManager.newSession(c, nil)
				if err != nil {
					return fmt.Errorf("failed to create guest session: %w", err)
				}
				if err := a.sessionManager.storeSession(c, guest); err != nil {
					return fmt.Errorf("failed to store guest session: %w", err)
				}
				sess = guest
			} else {
				// Safe request, no session needed yet
				c.Set("session", nil)
				return next(c)
			}
		}

		// 2. If NO user session (guest), try to refresh via Remember Token
		if sess.UserID == nil {
			// Try to refresh session from remember token
			// If successful, it will regenerate the session and update cookies
			if err := a.RefreshSessionFromRememberToken(c); err == nil {
				// Re-fetch session if refresh succeeded
				if updatedSess, err := a.sessionManager.getSession(c); err == nil {
					sess = updatedSess
				}
			}
			// If refresh failed, we just stay with the guest/current session
		}

		// 3. Store session in context
		c.Set("session", sess)

		// 4. CSRF protection (for state-changing requests)
		if a.sessionManager.requiresCSRFCheck(c) {
			if err := a.sessionManager.validateCSRFToken(c, sess); err != nil {
				// TODO: Log CSRF failure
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

// RefreshSessionFromRememberToken attempts to re-authenticate a user using a valid remember token.
// It implements token rotation (security best practice).
func (a *AuthService) RefreshSessionFromRememberToken(c echo.Context) error {
	cookie, err := c.Cookie(a.authConfig.RememberCookieName)
	if err != nil {
		return nil // No remember token, treat as guest
	}

	rawToken := cookie.Value
	tokenHash := hashToken(rawToken)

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

		newRawToken, err := generateRandomToken(32)
		if err != nil {
			return fmt.Errorf("failed to generate new remember token: %w", err)
		}

		newTokenHash := hashToken(newRawToken)
		// Crucial: Cap expiry at original 30 days, or refresh it?
		// Plan says: "SAME expiration time or capped". Let's use the original expiration
		// to enforce absolute hard timeout on the persistent session.
		newExpiresAt := tokenRecord.ExpiresAt

		// Optimization: If close to expiry (e.g. < 2 days), maybe extend?
		// For now, strict adherence to plan: Keep original expiry.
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

		// 3. Establish New Session
		user, err := qtx.GetUserByID(c.Request().Context(), tokenRecord.UserID)
		if err != nil {
			return fmt.Errorf("failed to get user for session refresh: %w", err)
		}

		if err := a.sessionManager.regenerateSession(c, &db.User{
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
