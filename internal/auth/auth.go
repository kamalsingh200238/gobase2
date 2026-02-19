// Package auth provides authentication and session management functionality.
// It handles user registration, login, password reset, session management,
// remember-me tokens with rotation, and CSRF protection through middleware.
package auth

import (
	"errors"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/pkg/event"
)

// AuthService handles authentication related operations like registration,
// login, password reset, and session management.
type AuthService struct {
	authConfig     cfg.AuthConfig
	db             db.TxRunner
	eventPublisher *event.Publisher
}

var (
	ErrEmailTaken         = errors.New("email is already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
)

// NewAuthService creates a new instance of AuthService.
func NewAuthService(config cfg.AuthConfig, db db.TxRunner, eventsPublisher *event.Publisher) *AuthService {
	return &AuthService{
		authConfig:     config,
		db:             db,
		eventPublisher: eventsPublisher,
	}
}
