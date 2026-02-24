package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/kamalsingh200238/gobase/db"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/labstack/echo/v4"
)

// ---------------------------------------------------------------------------
// RequireAuth
// ---------------------------------------------------------------------------

// TestRequireAuth_Authenticated_PassesThrough verifies that an authenticated
// user passes through the guard to the next handler.
func TestRequireAuth_Authenticated_PassesThrough(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.Context.Set("session", sess)

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "ok")
	}

	err := authService.RequireAuth(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireAuth returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called for authenticated user")
	}
}

// TestRequireAuth_Guest_RedirectsToLogin verifies that a guest session
// is redirected to the login page.
func TestRequireAuth_Guest_RedirectsToLogin(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.Context.Set("session", sess)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "ok")
	}

	err := authService.RequireAuth(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireAuth returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called for guest")
	}
	if tc.Recorder.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, tc.Recorder.Code)
	}
}

// TestRequireAuth_Guest_StoresIntendedURL verifies that the requested URL
// is persisted in the session payload so Login can redirect back.
func TestRequireAuth_Guest_StoresIntendedURL(t *testing.T) {
	authService, dao := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/admin/users?page=2", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Context.Set("session", sess)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	next := func(c echo.Context) error { return nil }

	err := authService.RequireAuth(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireAuth returned error: %v", err)
	}

	// Verify IntendedURL was persisted in the DB session payload
	var dbSess db.Session
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		dbSess, err = qtx.GetSessionByID(ctx, sess.ID)
		return err
	})
	if err != nil {
		t.Fatalf("session should exist in database: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(dbSess.Payload)
	if err != nil {
		t.Fatalf("failed to decode payload: %v", err)
	}
	var payload Payload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	if payload.IntendedURL != "/admin/users?page=2" {
		t.Errorf("IntendedURL = %q, want %q", payload.IntendedURL, "/admin/users?page=2")
	}
}

// TestRequireAuth_NilSession_RedirectsToLogin verifies that a nil session
// (e.g. static asset path with no session) triggers a redirect to login.
func TestRequireAuth_NilSession_RedirectsToLogin(t *testing.T) {
	authService, _ := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	tc.Context.Set("session", nil)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return nil
	}

	err := authService.RequireAuth(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireAuth returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called for nil session")
	}
	if tc.Recorder.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, tc.Recorder.Code)
	}
}

// ---------------------------------------------------------------------------
// RequireGuest
// ---------------------------------------------------------------------------

// TestRequireGuest_Guest_PassesThrough verifies that a guest session
// passes through to the next handler.
func TestRequireGuest_Guest_PassesThrough(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/auth/login", nil)
	tc.Context.Set("session", sess)

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "ok")
	}

	err := authService.RequireGuest(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireGuest returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called for guest")
	}
}

// TestRequireGuest_Authenticated_RedirectsToHome verifies that an
// authenticated user is redirected away from guest-only routes.
func TestRequireGuest_Authenticated_RedirectsToHome(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/auth/login", nil)
	tc.Context.Set("session", sess)
	tc.Echo.GET("/", func(c echo.Context) error { return nil }).Name = routename.HomePage

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "ok")
	}

	err := authService.RequireGuest(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireGuest returned error: %v", err)
	}
	if handlerCalled {
		t.Error("next handler should NOT be called for authenticated user")
	}
	if tc.Recorder.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, tc.Recorder.Code)
	}
}

// TestRequireGuest_NilSession_PassesThrough verifies that a nil session
// (no session at all) is treated as a guest.
func TestRequireGuest_NilSession_PassesThrough(t *testing.T) {
	authService, _ := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodGet, "/auth/login", nil)
	tc.Context.Set("session", nil)

	handlerCalled := false
	next := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "ok")
	}

	err := authService.RequireGuest(next)(tc.Context)
	if err != nil {
		t.Fatalf("RequireGuest returned error: %v", err)
	}
	if !handlerCalled {
		t.Error("next handler should be called for nil session (guest)")
	}
}

// ---------------------------------------------------------------------------
// Post-login IntendedURL redirect
// ---------------------------------------------------------------------------

// TestLogin_WithIntendedURL_RedirectsToIntended verifies that after login,
// the user is redirected to the URL they originally requested.
func TestLogin_WithIntendedURL_RedirectsToIntended(t *testing.T) {
	authService, dao := setupAuthService(t)
	testEmail := "intended@example.com"
	testPassword := "SecurePass1!"

	testutil.NewUserFactory(t, dao).WithEmail(testEmail).WithPassword(testPassword).Create()

	// Create a session with IntendedURL already set (as RequireAuth would)
	sess := NewSessionFactory(t, authService).Create()
	sess.Payload.IntendedURL = "/admin/users?page=2"
	tc := testutil.NewTestContext(http.MethodGet, "/", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	// Persist the IntendedURL in the DB
	if err := dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, sess, qtx)
	}); err != nil {
		t.Fatalf("failed to store session with IntendedURL: %v", err)
	}

	form := url.Values{
		"email":    {testEmail},
		"password": {testPassword},
	}
	tc2 := testutil.NewTestContextWithForm(http.MethodPost, "/auth/login", form)
	tc2.Context.Set("session", sess)
	tc2.Echo.GET("/", func(c echo.Context) error { return nil }).Name = routename.HomePage

	err := authService.Login(tc2.Context)
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if tc2.Recorder.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, tc2.Recorder.Code)
	}

	location := tc2.Recorder.Header().Get("Location")
	if location != "/admin/users?page=2" {
		t.Errorf("expected redirect to %q, got %q", "/admin/users?page=2", location)
	}
}
