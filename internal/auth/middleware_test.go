package auth

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/labstack/echo/v4"
)

// TestMiddleware_ValidSession_PassesThrough verifies that when a valid session
// exists, the middleware passes control to the next handler.
func TestMiddleware_ValidSession_PassesThrough(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called for valid session")
	}
}

// TestMiddleware_NoSession_GET_CreatesGuest verifies that a GET request without
// a session creates a guest session and proceeds.
func TestMiddleware_NoSession_GET_CreatesGuest(t *testing.T) {
	authService, dao := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	// No session cookie added

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called after creating guest session")
	}

	// Verify session was created
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("session cookie should be set")
	}

	// Verify session exists in database
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, fetchErr := qtx.GetSessionByID(context.Background(), sessionCookie.Value)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("guest session should exist in database: %v", err)
	}

	// Verify session is in context
	ctxSession := tc.Context.Get("session")
	if ctxSession == nil {
		t.Error("session should be stored in context")
	}
}

// TestMiddleware_NoSession_POST_ReturnsPageExpired verifies that a POST request
// without a session returns a 419 Page Expired response.
func TestMiddleware_NoSession_POST_ReturnsPageExpired(t *testing.T) {
	authService, _ := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)
	// No session cookie added

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called when no session for POST")
	}
	if tc.Recorder.Code != 419 {
		t.Errorf("expected status 419, got %d", tc.Recorder.Code)
	}
}

// TestMiddleware_ExpiredSession_RememberToken_Refreshes verifies that when a
// session has expired but a valid remember token exists, a new session is created.
func TestMiddleware_ExpiredSession_RememberToken_Refreshes(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("remember-refresh@example.com").Create()

	// Create a valid remember token
	rawToken := NewRememberTokenFactory(t, dao).ForUser(user.ID).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	// Add expired session cookie (we don't actually need to create the session,
	// just provide an invalid session ID to simulate expired/missing session)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: "expired-session-id-not-in-db",
	})
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	// Act
	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called after refreshing from remember token")
	}

	// Verify new session was created with user ID
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("new session cookie should be set")
	}

	var dbSession db.Session
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		dbSession, fetchErr = qtx.GetSessionByID(context.Background(), sessionCookie.Value)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("new session should exist: %v", err)
	}
	if dbSession.UserID == nil {
		t.Error("refreshed session should have UserID set")
	}
	if *dbSession.UserID != user.ID {
		t.Errorf("session UserID mismatch, got %v, expected %v", *dbSession.UserID, user.ID)
	}
}

// TestMiddleware_ExpiredSession_NoRemember_POST_PageExpired verifies that when
// a session has expired and no remember token exists, a POST returns 419.
func TestMiddleware_ExpiredSession_NoRemember_POST_PageExpired(t *testing.T) {
	authService, _ := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)
	// Add expired/invalid session cookie
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: "expired-session-id",
	})
	// No remember cookie

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called")
	}
	if tc.Recorder.Code != 419 {
		t.Errorf("expected status 419, got %d", tc.Recorder.Code)
	}
}

// TestMiddleware_StaticAsset_NoSessionIssued verifies that requests to static
// assets do not create a session.
func TestMiddleware_StaticAsset_NoSessionIssued(t *testing.T) {
	staticPaths := []string{"/static/app.js", "/static/css/style.css", "/static/"}

	for _, path := range staticPaths {
		t.Run(path, func(t *testing.T) {
			authService, _ := setupAuthService(t)

			tc := testutil.NewTestContext(http.MethodGet, path, nil)
			// No session cookie

			handlerCalled := false
			nextHandler := func(c echo.Context) error {
				handlerCalled = true
				// Verify session is nil in context
				if c.Get("session") != nil {
					t.Error("session should be nil for static assets")
				}
				return c.String(http.StatusOK, "success")
			}

			err := authService.SessionMiddleware(nextHandler)(tc.Context)
			// Assert
			if err != nil {
				t.Fatalf("middleware returned error: %v", err)
			}
			if !handlerCalled {
				t.Error("next handler should be called for static assets")
			}

			// Verify no session cookie was set
			sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
			if sessionCookie != nil {
				t.Errorf("no session cookie should be set for static path %s", path)
			}
		})
	}
}

// TestMiddleware_CSRF_ValidToken_Passes verifies that a POST request with a
// valid CSRF token proceeds to the next handler.
func TestMiddleware_CSRF_ValidToken_Passes(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{"_token": {sess.Payload.CSRF}}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/submit", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called with valid CSRF token")
	}
}

// TestMiddleware_CSRF_InvalidToken_PageExpired verifies that a POST request with
// an invalid CSRF token returns a 419 response.
func TestMiddleware_CSRF_InvalidToken_PageExpired(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{"_token": {"wrong-csrf-token"}}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/submit", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called with invalid CSRF token")
	}
	if tc.Recorder.Code != 419 {
		t.Errorf("expected status 419, got %d", tc.Recorder.Code)
	}
}

// TestMiddleware_CSRF_GET_Skipped verifies that CSRF validation is skipped
// for GET requests.
func TestMiddleware_CSRF_GET_Skipped(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	// No CSRF token provided

	handlerCalled := false
	nextHandler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called for GET request (no CSRF check)")
	}
}

// TestMiddleware_SessionStoredInContext verifies that after the middleware runs,
// the session is accessible via c.Get("session").
func TestMiddleware_SessionStoredInContext(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	var contextSession *Session
	nextHandler := func(c echo.Context) error {
		s, ok := c.Get("session").(*Session)
		if !ok {
			t.Error("session should be *Session type in context")
		}
		contextSession = s
		return c.String(http.StatusOK, "success")
	}

	err := authService.SessionMiddleware(nextHandler)(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("middleware returned error: %v", err)
	}
	if contextSession == nil {
		t.Fatal("session should be stored in context")
	}
	if contextSession.ID != sess.ID {
		t.Errorf("context session ID mismatch, got %v, expected %v", contextSession.ID, sess.ID)
	}
}
