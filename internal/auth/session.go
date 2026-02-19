package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/toast"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Session represents a user session.
type Session struct {
	ID           string
	IPAddress    *string
	LastActivity time.Time
	Payload      Payload
	UserAgent    *string
	UserID       *uuid.UUID
	ExpiresAt    time.Time
}

// Payload holds session data including CSRF token and flash messages (toasts).
type Payload struct {
	CSRF        string
	IntendedURL string // set by RequireAuth, consumed by Login for post-login redirect
	Data        map[string]any
	Toasts      map[string]toast.Toast
}

// HashedID returns a truncated hash of the session ID for safe logging.
// This prevents exposing raw session IDs in logs while still allowing correlation.
func (s *Session) HashedID() string {
	hash := sha256.Sum256([]byte(s.ID))
	return hex.EncodeToString(hash[:])[:12]
}

// requestLogger creates a sub-logger with common request context fields pre-populated.
// Use this to avoid repeating IP, user_agent, path, and method in every log call.
func requestLogger(c echo.Context) *zerolog.Logger {
	l := log.With().
		Str("ip", c.RealIP()).
		Str("user_agent", c.Request().UserAgent()).
		Str("path", c.Request().URL.Path).
		Str("method", c.Request().Method).
		Logger()
	return &l
}

// generateRandomToken returns a cryptographically secure random token of n bytes, URL-safe base64 encoded.
func generateRandomToken(n int) (string, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("failed to read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken returns the SHA256 hash of the input token.
func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// hashSessionIDForLog returns a truncated hash of the session ID for safe logging.
// This prevents exposing raw session IDs in logs while still allowing correlation.
func hashSessionIDForLog(sessionID string) string {
	hash := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(hash[:])[:12]
}

func (a *AuthService) setSessionCookie(c echo.Context, sessionID string, expiresAt time.Time) {
	c.SetCookie(&http.Cookie{
		Expires:  expiresAt,
		HttpOnly: true,
		Name:     a.authConfig.SessionCookieName,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
		Value:    sessionID,
	})
}

func (a *AuthService) newSession(c echo.Context, user *db.User) (*Session, error) {
	sessionID, err := generateRandomToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session id: %w", err)
	}

	csrfToken, err := generateRandomToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate csrf token: %w", err)
	}

	realIP := c.RealIP()
	userAgent := c.Request().UserAgent()
	var userID *uuid.UUID
	if user != nil {
		uid := user.ID
		userID = &uid
	}

	now := time.Now()

	return &Session{
		ID:           sessionID,
		IPAddress:    &realIP,
		Payload:      Payload{CSRF: csrfToken},
		UserAgent:    &userAgent,
		UserID:       userID,
		LastActivity: now,
		ExpiresAt:    now.Add(time.Duration(a.authConfig.SessionDuration) * time.Second),
	}, nil
}

// getSession retrieves the current session from context or loads it from the database via the session cookie.
// Returns an error if no valid session exists or if the session has expired.
func (a *AuthService) getSession(c echo.Context) (*Session, error) {
	if session, ok := c.Get("session").(*Session); ok && session != nil {
		return session, nil
	}

	cookie, err := c.Cookie(a.authConfig.SessionCookieName)
	if err != nil {
		return nil, fmt.Errorf("failed to get session cookie: %w", err)
	}

	var sessionFromDB db.Session
	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		sessionFromDB, err = qtx.GetSessionByID(c.Request().Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("session not found: %w", err)
			}
			return fmt.Errorf("failed to read session: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get session from database: %w", err)
	}

	// Check if session has expired
	if sessionFromDB.ExpiresAt.Before(time.Now()) {
		requestLogger(c).Info().
			Str("session_id", hashSessionIDForLog(sessionFromDB.ID)).
			Msg("expired session access attempted")
		return nil, ErrSessionExpired
	}

	decodedPayload, err := base64.StdEncoding.DecodeString(sessionFromDB.Payload)
	if err != nil {
		return nil, fmt.Errorf("failed to decode payload: %w", err)
	}

	var payload Payload
	if err := json.Unmarshal(decodedPayload, &payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	session := &Session{
		ID:           sessionFromDB.ID,
		IPAddress:    sessionFromDB.IpAddress,
		LastActivity: sessionFromDB.LastActivity,
		Payload:      payload,
		UserAgent:    sessionFromDB.UserAgent,
		UserID:       sessionFromDB.UserID,
		ExpiresAt:    sessionFromDB.ExpiresAt,
	}

	c.Set("session", session)

	return session, nil
}

// storeSession persists the session to the database and sets the session cookie on the response.
// It creates a new record if the session doesn't exist, or updates the existing one.
func (a *AuthService) storeSession(c echo.Context, session *Session) error {
	if session == nil {
		return fmt.Errorf("session cannot be nil")
	}

	if session.ID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	session.LastActivity = time.Now()

	jsonData, err := json.Marshal(session.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal session payload: %w", err)
	}

	encodedPayload := base64.StdEncoding.EncodeToString(jsonData)

	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		_, err := qtx.GetSessionByID(c.Request().Context(), session.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// session doesn't exist - create new one
				params := db.CreateSessionParams{
					ID:           session.ID,
					UserID:       session.UserID,
					IpAddress:    session.IPAddress,
					UserAgent:    session.UserAgent,
					Payload:      encodedPayload,
					LastActivity: session.LastActivity,
					ExpiresAt:    session.ExpiresAt,
				}

				_, err := qtx.CreateSession(c.Request().Context(), params)
				if err != nil {
					return fmt.Errorf("failed to create new session in database: %w", err)
				}

				return nil
			}
			return fmt.Errorf("failed to check existing session: %w", err)
		}

		params := db.UpdateSessionParams{
			ID:           session.ID,
			Payload:      encodedPayload,
			LastActivity: session.LastActivity,
			ExpiresAt:    session.ExpiresAt,
		}

		_, err = qtx.UpdateSession(c.Request().Context(), params)
		if err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to store session in database: %w", err)
	}

	a.setSessionCookie(c, session.ID, session.ExpiresAt)

	c.Set("session", session)

	subLogger := requestLogger(c)
	if session.UserID != nil {
		subLogger.Info().
			Str("user_id", session.UserID.String()).
			Str("session_id", session.HashedID()).
			Msg("user session stored")
		return nil
	}

	subLogger.Info().Str("session_id", session.HashedID()).Msg("guest session stored")

	return nil
}

// regenerateSession creates a new session for the user, stores it, and invalidates any existing session.
// This should be called after authentication events (login, remember-me refresh) to prevent session fixation.
func (a *AuthService) regenerateSession(c echo.Context, user *db.User) error {
	oldSession, _ := a.getSession(c)

	newSession, err := a.newSession(c, user)
	if err != nil {
		return fmt.Errorf("failed to generate new session: %w", err)
	}

	// store the new session
	if err := a.storeSession(c, newSession); err != nil {
		return fmt.Errorf("failed to store regenerated session: %w", err)
	}

	// destroy the old session
	if oldSession != nil {
		err := a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
			return qtx.DeleteSessionByID(c.Request().Context(), oldSession.ID)
		})
		if err != nil {
			return fmt.Errorf("failed to remove old session from database %w", err)
		}
	}

	return nil
}

func (a *AuthService) shouldIssueGuestSession(c echo.Context) bool {
	method := c.Request().Method
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}

	// Avoid setting cookies on static assets (better cacheability and fewer DB writes).
	path := c.Request().URL.Path
	if path == "/static" || strings.HasPrefix(path, "/static/") {
		return false
	}

	return true
}

func (a *AuthService) requiresCSRFCheck(c echo.Context) bool {
	method := c.Request().Method

	// only protect state-changing methods
	if method == http.MethodGet ||
		method == http.MethodHead ||
		method == http.MethodOptions ||
		method == http.MethodTrace {
		return false
	}

	return true
}

func (a *AuthService) validateCSRFToken(c echo.Context, session *Session) error {
	var csrfToken string

	csrfToken = c.Request().Header.Get("X-CSRF-TOKEN")

	if csrfToken == "" {
		csrfToken = c.FormValue("_token")
	}

	if csrfToken == "" {
		return fmt.Errorf("CSRF token not provided")
	}

	if subtle.ConstantTimeCompare([]byte(csrfToken), []byte(session.Payload.CSRF)) != 1 {
		return fmt.Errorf("invalid CSRF token")
	}

	return nil
}
