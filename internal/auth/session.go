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
	ID        string
	IPAddress *string
	UpdatedAt time.Time
	Payload   Payload
	UserAgent *string
	UserID    *uuid.UUID
	ExpiresAt time.Time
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
	return hashToken(s.ID)[:12]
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
		ID:        sessionID,
		IPAddress: &realIP,
		Payload:   Payload{CSRF: csrfToken},
		UserAgent: &userAgent,
		UserID:    userID,
		UpdatedAt: now,
		ExpiresAt: now.Add(time.Duration(a.authConfig.SessionDuration) * time.Second),
	}, nil
}

// getSession returns the session cached in the echo context.
// The session must have been loaded by SessionMiddleware prior to this call.
func (a *AuthService) getSession(c echo.Context) (*Session, error) {
	if session, ok := c.Get("session").(*Session); ok && session != nil {
		return session, nil
	}
	return nil, fmt.Errorf("no session in context")
}

// loadSessionFromDB fetches a session row by ID, decodes the payload, and
// returns the hydrated Session. Pure data access — no cookie or context logic.
// The caller is responsible for providing a transaction-bound *db.Queries (qtx).
func (a *AuthService) loadSessionFromDB(c echo.Context, sessionID string, qtx *db.Queries) (*Session, error) {
	sessionFromDB, err := qtx.GetSessionByID(c.Request().Context(), sessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("session not found: %w", err)
		}
		return nil, fmt.Errorf("failed to read session: %w", err)
	}

	if sessionFromDB.ExpiresAt.Before(time.Now()) {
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

	return &Session{
		ID:        sessionFromDB.ID,
		IPAddress: sessionFromDB.IpAddress,
		UpdatedAt: sessionFromDB.UpdatedAt,
		Payload:   payload,
		UserAgent: sessionFromDB.UserAgent,
		UserID:    sessionFromDB.UserID,
		ExpiresAt: sessionFromDB.ExpiresAt,
	}, nil
}

// storeSession persists the session to the database and sets the session cookie on the response.
// It creates a new record if the session doesn't exist, or updates the existing one.
// The caller is responsible for providing a transaction-bound *db.Queries (qtx).
func (a *AuthService) storeSession(c echo.Context, session *Session, qtx *db.Queries) error {
	if session == nil {
		return fmt.Errorf("session cannot be nil")
	}

	if session.ID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	session.UpdatedAt = time.Now()

	jsonData, err := json.Marshal(session.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal session payload: %w", err)
	}

	encodedPayload := base64.StdEncoding.EncodeToString(jsonData)

	_, err = qtx.GetSessionByID(c.Request().Context(), session.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// session doesn't exist - create new one
			_, err := qtx.CreateSession(c.Request().Context(), db.CreateSessionParams{
				ID:        session.ID,
				UserID:    session.UserID,
				IpAddress: session.IPAddress,
				UserAgent: session.UserAgent,
				Payload:   encodedPayload,
				ExpiresAt: session.ExpiresAt,
			})
			if err != nil {
				return fmt.Errorf("failed to create new session in database: %w", err)
			}
		} else {
			return fmt.Errorf("failed to check existing session: %w", err)
		}
	} else {
		_, err = qtx.UpdateSession(c.Request().Context(), db.UpdateSessionParams{
			ID:        session.ID,
			Payload:   encodedPayload,
			UpdatedAt: session.UpdatedAt,
			ExpiresAt: session.ExpiresAt,
		})
		if err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}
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
// The caller is responsible for providing a transaction-bound *db.Queries (qtx).
func (a *AuthService) regenerateSession(c echo.Context, user *db.User, qtx *db.Queries) error {
	oldSession, err := a.getSession(c)
	if err != nil {
		requestLogger(c).Warn().Err(err).Msg("no existing session to rotate")
	}

	newSession, err := a.newSession(c, user)
	if err != nil {
		return fmt.Errorf("failed to generate new session: %w", err)
	}

	if err := a.storeSession(c, newSession, qtx); err != nil {
		return fmt.Errorf("failed to store regenerated session: %w", err)
	}

	// destroy the old session
	if oldSession != nil {
		if err := qtx.DeleteSessionByID(c.Request().Context(), oldSession.ID); err != nil {
			return fmt.Errorf("failed to remove old session from database: %w", err)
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
