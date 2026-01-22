package session

import (
	"fmt"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/labstack/echo/v4"
)

func (sm *SessionManager) RegenerateSession(c echo.Context, user *db.User) error {
	oldSession, err := sm.GetSession(c)
	if err != nil {
		return fmt.Errorf("no active session to regenerate")
	}

	newSession, err := sm.NewSession(c, user)
	if err != nil {
		return fmt.Errorf("failed to generate new session: %w", err)
	}

	if oldSession != nil {
		newSession.IPAddress = oldSession.IPAddress
		newSession.UserAgent = oldSession.UserAgent
		newSession.Payload = oldSession.Payload
		newSession.UserID = oldSession.UserID
	}

	// store the new session
	if err := sm.StoreSession(c, newSession); err != nil {
		return fmt.Errorf("failed to store regenerated session: %w", err)
	}

	// destroy the old session
	if oldSession != nil {
		err := sm.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
			return qtx.DeleteSessionByID(c.Request().Context(), oldSession.ID)
		})
		if err != nil {
			return fmt.Errorf("failed to remove old session from database %w", err)
		}
	}

	return nil
}
