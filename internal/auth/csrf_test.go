package auth

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/kamalsingh200238/gobase/internal/testutil"
)

// TestValidateCSRFToken verifies that CSRF token validation works correctly
// for both header-based and form-based tokens.
func TestValidateCSRFToken(t *testing.T) {
	t.Run("valid header", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)

		session := &Session{
			ID:        "test-session-id",
			Payload:   Payload{CSRF: "valid-csrf-token"},
			ExpiresAt: time.Now().Add(time.Hour),
		}
		tc.SetCSRFHeader("valid-csrf-token")

		err := authService.validateCSRFToken(tc.Context, session)
		// Assert
		if err != nil {
			t.Errorf("expected nil error for valid CSRF header, got: %v", err)
		}
	})

	t.Run("valid form field", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		form := url.Values{"_token": {"valid-csrf-token"}}
		tc := testutil.NewTestContextWithForm(http.MethodPost, "/submit", form)

		session := &Session{
			ID:        "test-session-id",
			Payload:   Payload{CSRF: "valid-csrf-token"},
			ExpiresAt: time.Now().Add(time.Hour),
		}

		err := authService.validateCSRFToken(tc.Context, session)
		// Assert
		if err != nil {
			t.Errorf("expected nil error for valid CSRF form field, got: %v", err)
		}
	})

	t.Run("header takes precedence over form", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		form := url.Values{"_token": {"form-token"}}
		tc := testutil.NewTestContextWithForm(http.MethodPost, "/submit", form)
		tc.SetCSRFHeader("header-token")

		session := &Session{
			ID:        "test-session-id",
			Payload:   Payload{CSRF: "header-token"},
			ExpiresAt: time.Now().Add(time.Hour),
		}

		err := authService.validateCSRFToken(tc.Context, session)
		// Assert
		if err != nil {
			t.Errorf("expected nil error when header matches, got: %v", err)
		}
	})

	t.Run("missing token", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)

		session := &Session{
			ID:        "test-session-id",
			Payload:   Payload{CSRF: "session-csrf-token"},
			ExpiresAt: time.Now().Add(time.Hour),
		}

		err := authService.validateCSRFToken(tc.Context, session)

		// Assert
		if err == nil {
			t.Error("expected error for missing CSRF token")
		}
	})

	t.Run("invalid token", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)
		tc.SetCSRFHeader("wrong-token")

		session := &Session{
			ID:        "test-session-id",
			Payload:   Payload{CSRF: "correct-token"},
			ExpiresAt: time.Now().Add(time.Hour),
		}

		err := authService.validateCSRFToken(tc.Context, session)

		// Assert
		if err == nil {
			t.Error("expected error for invalid CSRF token")
		}
	})
}

// TestRequiresCSRFCheck verifies that CSRF checks are applied to state-changing
// HTTP methods and skipped for safe methods.
func TestRequiresCSRFCheck(t *testing.T) {
	t.Run("state-changing methods require check", func(t *testing.T) {
		authService, _ := setupAuthService(t)

		stateChangingMethods := []string{
			http.MethodPost,
			http.MethodPut,
			http.MethodDelete,
			http.MethodPatch,
		}

		for _, method := range stateChangingMethods {
			tc := testutil.NewTestContext(method, "/submit", nil)

			if !authService.requiresCSRFCheck(tc.Context) {
				t.Errorf("%s should require CSRF check", method)
			}
		}
	})

	t.Run("safe methods skip check", func(t *testing.T) {
		authService, _ := setupAuthService(t)

		safeMethods := []string{
			http.MethodGet,
			http.MethodHead,
			http.MethodOptions,
			http.MethodTrace,
		}

		for _, method := range safeMethods {
			tc := testutil.NewTestContext(method, "/resource", nil)

			if authService.requiresCSRFCheck(tc.Context) {
				t.Errorf("%s should not require CSRF check", method)
			}
		}
	})
}

// TestShouldIssueGuestSession verifies the conditions under which a guest session
// should be automatically issued.
func TestShouldIssueGuestSession(t *testing.T) {
	t.Run("GET on regular path", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

		if !authService.shouldIssueGuestSession(tc.Context) {
			t.Error("GET on /dashboard should issue guest session")
		}
	})

	t.Run("HEAD on regular path", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodHead, "/dashboard", nil)

		if !authService.shouldIssueGuestSession(tc.Context) {
			t.Error("HEAD on /dashboard should issue guest session")
		}
	})

	t.Run("POST does not issue guest session", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodPost, "/submit", nil)

		if authService.shouldIssueGuestSession(tc.Context) {
			t.Error("POST should not issue guest session")
		}
	})

	t.Run("static path does not issue guest session", func(t *testing.T) {
		authService, _ := setupAuthService(t)
		staticPaths := []string{"/static", "/static/", "/static/app.js", "/static/css/style.css"}

		for _, path := range staticPaths {
			tc := testutil.NewTestContext(http.MethodGet, path, nil)

			if authService.shouldIssueGuestSession(tc.Context) {
				t.Errorf("GET on %s should not issue guest session", path)
			}
		}
	})
}
