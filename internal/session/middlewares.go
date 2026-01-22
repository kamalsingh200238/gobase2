package session

import (
	"fmt"
	"net/http"

	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/labstack/echo/v4"
)

func (sm *SessionManager) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// try to get existing session
		session, err := sm.GetSession(c)
		if err != nil {
			// no session exists - user is not authenticated
			c.Set("session", nil)
			return next(c)
		}

		// store session in context
		c.Set("session", session)

		// csrf protection (for state-changing requests) - only if session exists
		if sm.requiresCSRFCheck(c) && session != nil {
			if err := sm.validateCSRFToken(c, session); err != nil {
				// TODO: LOG CSRF WAS FAILED HERE
				return response.PageExpired(c)
			}
		}

		return next(c)
	}
}

func (sm *SessionManager) requiresCSRFCheck(c echo.Context) bool {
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

func (sm *SessionManager) validateCSRFToken(c echo.Context, session *Session) error {
	var csrfToken string

	csrfToken = c.Request().Header.Get("X-CSRF-TOKEN")

	if csrfToken == "" {
		csrfToken = c.FormValue("_token")
	}

	if csrfToken == "" {
		return fmt.Errorf("CSRF token not provided")
	}

	if csrfToken != session.Payload.CSRF {
		return fmt.Errorf("invalid CSRF token")
	}

	return nil
}
