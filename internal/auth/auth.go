// Package auth contains the logic to handle
package auth

import (
	"errors"
	"fmt"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/session"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/labstack/echo/v4"
)

// AuthService handles authentication related operations like registration,
// login, password reset, and session management.
type AuthService struct {
	authConfig     cfg.AuthConfig
	db             *db.DAO
	eventPublisher *event.Publisher
	sessionManager *session.SessionManager
}

var (
	ErrEmailTaken                 = errors.New("email is already taken")
	ErrInvalidCredentials         = errors.New("invalid credentials")
	ErrPasswordResetTokenNotFound = errors.New("password reset token not found")
	ErrUserNotFound               = errors.New("user not found")
)

// NewAuthService creates a new instance of AuthService.
// It initializes the session manager and returns an error if session configuration is invalid.
func NewAuthService(config cfg.AuthConfig, db *db.DAO, eventsPublisher *event.Publisher) (*AuthService, error) {
	sessionManager, err := session.NewSessionManager(
		config.SessionCookieName,
		db,
		config.SessionDuration,
		config.SessionEncryptionKey,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create session manager: %w", err)
	}

	return &AuthService{
		authConfig:     config,
		db:             db,
		eventPublisher: eventsPublisher,
		sessionManager: sessionManager,
	}, nil
}

// SessionMiddleware wraps the session manager's middleware to be used by Echo.
// It also handles session refresh using remember tokens.
func (a *AuthService) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// 1. Run the base session middleware logic (Cookie -> DB -> Context)
		err := a.sessionManager.SessionMiddleware(func(c echo.Context) error {
			// Check if we have a valid session
			sess, _ := a.sessionManager.GetSession(c)

			// 2. If NO session (expired or missing), try to refresh via Remember Token
			if sess == nil || sess.UserID == nil {
				if err := a.RefreshSessionFromRememberToken(c); err != nil {
					// Refresh failed (invalid/stolen token) -> Clean up was already done in RefreshSession
					// Just continue as guest
				}
				// Re-fetch session in case refresh succeeded
				sess, _ = a.sessionManager.GetSession(c)
			}

			// 3. Store (possibly new) session in context for downstream handlers
			// Note: sessionManager.SessionMiddleware already sets "session", but
			// if we just refreshed, we need to ensure it's set.
			if sess != nil {
				c.Set("session", sess)
			}

			return next(c)
		})(c)

		return err
	}
}
