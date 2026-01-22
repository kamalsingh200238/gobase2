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

	authService := &AuthService{
		authConfig:     config,
		db:             db,
		eventPublisher: eventsPublisher,
		sessionManager: sessionManager,
	}

	return authService, nil
}

// SessionMiddleware wraps the session manager's middleware to be used by Echo.
func (a *AuthService) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return a.sessionManager.SessionMiddleware(next)
}
