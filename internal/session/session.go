// Package session manages session related code including creation,
// retrieval, storage, and cookie management.
package session

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/toast"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
)

// SessionManager handles session lifecycle and persistence.
type SessionManager struct {
	db                *db.DAO
	sessionCookieName string
	sessionDuration   time.Duration
	sessionEncryptKey string // TODO: Implement session encryption
}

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
	CSRF   string
	Data   map[string]any
	Toasts map[string]toast.Toast
}

// NewSessionManager creates a new SessionManager.
func NewSessionManager(
	cookieName string,
	db *db.DAO,
	sessionDuration int,
	sessionEncryptKey string,
) (*SessionManager, error) {
	return &SessionManager{
		db:                db,
		sessionCookieName: cookieName,
		sessionDuration:   time.Duration(sessionDuration) * time.Second,
		sessionEncryptKey: sessionEncryptKey,
	}, nil
}

func (sm *SessionManager) generateRandomToken(n int) (string, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("failed to read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (sm *SessionManager) setSessionCookie(c echo.Context, sessionID string) {
	c.SetCookie(&http.Cookie{
		Expires:  time.Now().Add(sm.sessionDuration),
		HttpOnly: true,
		Name:     sm.sessionCookieName,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
		Value:    sessionID,
	})
}

func (sm *SessionManager) NewSession(c echo.Context, user *db.User) (*Session, error) {
	sessionID, err := sm.generateRandomToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session id: %w", err)
	}

	csrfToken, err := sm.generateRandomToken(32)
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

	return &Session{
		ID:        sessionID,
		IPAddress: &realIP,
		Payload:   Payload{CSRF: csrfToken},
		UserAgent: &userAgent,
		UserID:    userID,
	}, nil
}

func (sm *SessionManager) GetSession(c echo.Context) (*Session, error) {
	if session, ok := c.Get("session").(*Session); ok && session != nil {
		return session, nil
	}

	cookie, err := c.Cookie(sm.sessionCookieName)
	if err != nil {
		return nil, fmt.Errorf("failed to get session cookie: %w", err)
	}

	var sessionFromDB db.Session
	err = sm.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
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

func (sm *SessionManager) StoreSession(c echo.Context, session *Session) error {
	if session == nil {
		return fmt.Errorf("session cannot be nil")
	}

	if session.ID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	session.LastActivity = time.Now()
	// Calculate expiry based on session duration
	expiresAt := session.LastActivity.Add(sm.sessionDuration)
	session.ExpiresAt = expiresAt

	jsonData, err := json.Marshal(session.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal session payload: %w", err)
	}

	encodedPayload := base64.StdEncoding.EncodeToString(jsonData)

	err = sm.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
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
					ExpiresAt:    expiresAt,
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
			ExpiresAt:    expiresAt,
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

	sm.setSessionCookie(c, session.ID)

	c.Set("session", session)

	if session.UserID != nil {
		log.Info().Str("user_id", session.UserID.String()).Str("session_id", session.ID).Msg("user session stored")
		return nil
	}

	log.Info().Str("session_id", session.ID).Msg("guest session stored")

	return nil
}
