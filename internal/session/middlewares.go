package session

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/labstack/echo/v4"
)

func (sm *SessionManager) SessionMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// try to get existing session
		sess, err := sm.GetSession(c)
		if err != nil {
			// If this request changes state, fail closed: without an existing session
			// there is no server-side CSRF token to validate against.
			if sm.requiresCSRFCheck(c) {
				return response.PageExpired(c)
			}

			// For safe requests (GET/HEAD), issue a guest session so pages can embed CSRF tokens.
			if sm.shouldIssueGuestSession(c) {
				guest, err := sm.NewSession(c, nil)
				if err != nil {
					return fmt.Errorf("failed to create guest session: %w", err)
				}
				if err := sm.StoreSession(c, guest); err != nil {
					return fmt.Errorf("failed to store guest session: %w", err)
				}
				sess = guest
			} else {
				c.Set("session", nil)
				return next(c)
			}
		}

		// store session in context
		c.Set("session", sess)

		// csrf protection (for state-changing requests)
		if sm.requiresCSRFCheck(c) {
			if err := sm.validateCSRFToken(c, sess); err != nil {
				// TODO: LOG CSRF WAS FAILED HERE
				return response.PageExpired(c)
			}
		}

		return next(c)
	}
}

func (sm *SessionManager) shouldIssueGuestSession(c echo.Context) bool {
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
