package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/testutil"
)

// TestNewSession verifies that newSession() correctly creates session objects
// for both guest and authenticated users.
func TestNewSession(t *testing.T) {
	t.Run("guest session", func(t *testing.T) {
		// Arrange
		authService, _ := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

		// Act
		session, err := authService.newSession(tc.Context, nil)
		// Assert
		if err != nil {
			t.Fatalf("newSession returned error: %v", err)
		}
		if session.ID == "" {
			t.Error("session ID should be generated")
		}
		if session.UserID != nil {
			t.Error("guest session should have nil UserID")
		}
		if session.Payload.CSRF == "" {
			t.Error("CSRF token should be generated")
		}
		if session.IPAddress == nil {
			t.Error("IP address should be captured")
		}
		if session.UserAgent == nil {
			t.Error("User-Agent should be captured")
		}
		if !session.ExpiresAt.After(time.Now()) {
			t.Error("ExpiresAt should be in the future")
		}
		expectedExpiry := time.Now().Add(time.Duration(testAuthConfig.SessionDuration) * time.Second)
		if session.ExpiresAt.Sub(expectedExpiry).Abs() > 2*time.Second {
			t.Errorf(
				"ExpiresAt should match SessionDuration config, got %v, expected ~%v",
				session.ExpiresAt,
				expectedExpiry,
			)
		}
	})

	t.Run("authenticated session", func(t *testing.T) {
		// Arrange
		authService, dao := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
		user := testutil.NewUserFactory(t, dao).WithEmail("test@example.com").Create()

		// Act
		session, err := authService.newSession(tc.Context, &user)
		// Assert
		if err != nil {
			t.Fatalf("newSession returned error: %v", err)
		}
		if session.ID == "" {
			t.Error("session ID should be generated")
		}
		if session.UserID == nil {
			t.Fatal("authenticated session should have UserID")
		}
		if *session.UserID != user.ID {
			t.Errorf("UserID should match user's ID, got %v, expected %v", *session.UserID, user.ID)
		}
		if session.Payload.CSRF == "" {
			t.Error("CSRF token should be generated")
		}
		if session.IPAddress == nil {
			t.Error("IP address should be captured")
		}
		if session.UserAgent == nil {
			t.Error("User-Agent should be captured")
		}
		if !session.ExpiresAt.After(time.Now()) {
			t.Error("ExpiresAt should be in the future")
		}
	})
}

// TestStoreSession_CreatesNew verifies that storing a new session persists it
// to the sessions table and sets the session cookie.
func TestStoreSession_CreatesNew(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

	session, err := authService.newSession(tc.Context, nil)
	if err != nil {
		t.Fatalf("newSession returned error: %v", err)
	}

	// Act
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, session, qtx)
	})
	// Assert
	if err != nil {
		t.Fatalf("storeSession returned error: %v", err)
	}

	// Verify session exists in database
	var dbSession db.Session
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		dbSession, err = qtx.GetSessionByID(ctx, session.ID)
		return err
	})
	if err != nil {
		t.Fatalf("session should exist in database: %v", err)
	}
	if dbSession.ID != session.ID {
		t.Errorf("DB session ID mismatch, got %v, expected %v", dbSession.ID, session.ID)
	}
	if (dbSession.IpAddress == nil) != (session.IPAddress == nil) ||
		(dbSession.IpAddress != nil && *dbSession.IpAddress != *session.IPAddress) {
		t.Errorf("DB session IPAddress mismatch")
	}
	if (dbSession.UserAgent == nil) != (session.UserAgent == nil) ||
		(dbSession.UserAgent != nil && *dbSession.UserAgent != *session.UserAgent) {
		t.Errorf("DB session UserAgent mismatch")
	}
	if (dbSession.UserID == nil) != (session.UserID == nil) {
		t.Errorf("DB session UserID mismatch")
	}

	// Verify payload is correctly encoded
	decodedPayload, err := base64.StdEncoding.DecodeString(dbSession.Payload)
	if err != nil {
		t.Fatalf("failed to decode payload: %v", err)
	}
	var payload Payload
	if err := json.Unmarshal(decodedPayload, &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	if payload.CSRF != session.Payload.CSRF {
		t.Errorf("payload CSRF mismatch, got %v, expected %v", payload.CSRF, session.Payload.CSRF)
	}

	// Verify cookie is set
	cookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if cookie == nil {
		t.Fatal("session cookie should be set")
	}
	if cookie.Value != session.ID {
		t.Errorf("cookie value should be session ID, got %v, expected %v", cookie.Value, session.ID)
	}
	if !cookie.HttpOnly {
		t.Error("cookie should be HttpOnly")
	}
	if !cookie.Secure {
		t.Error("cookie should be Secure")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie should be SameSite=Lax, got %v", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("cookie path should be /, got %v", cookie.Path)
	}

	// Verify session is cached in context
	cachedSession := tc.Context.Get("session")
	if cachedSession != session {
		t.Error("session should be cached in context")
	}
}

// TestStoreSession_UpdatesExisting verifies that storing an existing session
// updates UpdatedAt and Payload without creating a duplicate row.
func TestStoreSession_UpdatesExisting(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

	session, err := authService.newSession(tc.Context, nil)
	if err != nil {
		t.Fatalf("newSession returned error: %v", err)
	}

	// Store the session initially
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, session, qtx)
	})
	if err != nil {
		t.Fatalf("initial storeSession returned error: %v", err)
	}

	// Capture initial UpdatedAt
	initialUpdatedAt := session.UpdatedAt

	// Wait a bit to ensure time difference
	time.Sleep(10 * time.Millisecond)

	// Modify payload
	session.Payload.Data = map[string]any{"key": "value"}

	// Act - store again
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, session, qtx)
	})
	// Assert
	if err != nil {
		t.Fatalf("second storeSession returned error: %v", err)
	}

	// Verify session in database
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		dbSession, err := qtx.GetSessionByID(ctx, session.ID)
		if err != nil {
			return err
		}

		// Verify UpdatedAt was updated
		if !dbSession.UpdatedAt.After(initialUpdatedAt) {
			t.Error("UpdatedAt should be updated")
		}

		// Verify payload was updated
		decodedPayload, err := base64.StdEncoding.DecodeString(dbSession.Payload)
		if err != nil {
			return err
		}
		var payload Payload
		if err := json.Unmarshal(decodedPayload, &payload); err != nil {
			return err
		}
		if payload.Data["key"] != "value" {
			t.Error("payload data should be updated")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("failed to verify session: %v", err)
	}
}

// TestStoreSession_InvalidInput verifies that storeSession() returns an error
// for invalid input rather than panicking or corrupting state.
func TestStoreSession_InvalidInput(t *testing.T) {
	t.Run("nil session", func(t *testing.T) {
		// Arrange
		authService, dao := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

		// Act
		err := dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			return authService.storeSession(tc.Context, nil, qtx)
		})

		// Assert
		if err == nil {
			t.Fatal("expected error for nil session")
		}
		if !strings.Contains(err.Error(), "session cannot be nil") {
			t.Errorf("error should mention 'session cannot be nil', got: %v", err)
		}
	})

	t.Run("empty ID", func(t *testing.T) {
		// Arrange
		authService, dao := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
		session := &Session{ID: ""}

		// Act
		err := dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			return authService.storeSession(tc.Context, session, qtx)
		})

		// Assert
		if err == nil {
			t.Fatal("expected error for empty session ID")
		}
		if !strings.Contains(err.Error(), "session ID cannot be empty") {
			t.Errorf("error should mention 'session ID cannot be empty', got: %v", err)
		}
	})
}

// TestGetSession_FromContext verifies that getSession returns the session
// cached in the echo context by SessionMiddleware.
func TestGetSession_FromContext(t *testing.T) {
	// Arrange
	authService, _ := setupAuthService(t)
	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

	cachedSession := &Session{
		ID:        "cached-session-id",
		Payload:   Payload{CSRF: "cached-csrf-token"},
		ExpiresAt: time.Now().Add(time.Hour),
		UpdatedAt: time.Now(),
	}
	tc.Context.Set("session", cachedSession)

	// Act
	session, err := authService.getSession(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("getSession returned error: %v", err)
	}
	if session != cachedSession {
		t.Error("should return the exact same session pointer from context")
	}
}

// TestGetSession_NoContext verifies that getSession returns an error
// when no session has been set in the context.
func TestGetSession_NoContext(t *testing.T) {
	authService, _ := setupAuthService(t)
	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

	_, err := authService.getSession(tc.Context)

	if err == nil {
		t.Fatal("expected error when no session in context")
	}
	if !strings.Contains(err.Error(), "no session in context") {
		t.Errorf("error should mention 'no session in context', got: %v", err)
	}
}

// TestLoadSessionFromDB_Valid verifies that loadSessionFromDB fetches a session
// by ID from the database and correctly decodes the payload.
func TestLoadSessionFromDB_Valid(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("test@example.com").Create()

	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	session, err := authService.newSession(tc.Context, &user)
	if err != nil {
		t.Fatalf("newSession returned error: %v", err)
	}
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, session, qtx)
	})
	if err != nil {
		t.Fatalf("storeSession returned error: %v", err)
	}

	// Act — load by ID on a fresh context
	tc2 := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	var retrievedSession *Session
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		retrievedSession, err = authService.loadSessionFromDB(tc2.Context, session.ID, qtx)
		return err
	})
	// Assert
	if err != nil {
		t.Fatalf("loadSessionFromDB returned error: %v", err)
	}
	if retrievedSession.ID != session.ID {
		t.Errorf("session ID mismatch, got %v, expected %v", retrievedSession.ID, session.ID)
	}
	if retrievedSession.Payload.CSRF != session.Payload.CSRF {
		t.Errorf("CSRF mismatch, got %v, expected %v", retrievedSession.Payload.CSRF, session.Payload.CSRF)
	}
	if retrievedSession.UserID == nil {
		t.Fatal("UserID should not be nil")
	}
	if *retrievedSession.UserID != user.ID {
		t.Errorf("UserID mismatch, got %v, expected %v", *retrievedSession.UserID, user.ID)
	}
}

// TestLoadSessionFromDB_Errors verifies that loadSessionFromDB returns appropriate
// errors for various failure conditions.
func TestLoadSessionFromDB_Errors(t *testing.T) {
	t.Run("expired session", func(t *testing.T) {
		// Arrange
		authService, dao := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

		session, err := authService.newSession(tc.Context, nil)
		if err != nil {
			t.Fatalf("newSession returned error: %v", err)
		}
		err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			return authService.storeSession(tc.Context, session, qtx)
		})
		if err != nil {
			t.Fatalf("storeSession returned error: %v", err)
		}

		// Manually expire the session in the database
		err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			currentSession, err := qtx.GetSessionByID(ctx, session.ID)
			if err != nil {
				return err
			}
			_, err = qtx.UpdateSession(ctx, db.UpdateSessionParams{
				ID:        session.ID,
				Payload:   currentSession.Payload,
				UpdatedAt: time.Now(),
				ExpiresAt: time.Now().Add(-1 * time.Hour),
			})
			return err
		})
		if err != nil {
			t.Fatalf("failed to expire session: %v", err)
		}

		// Act
		tc2 := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
		err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			_, err := authService.loadSessionFromDB(tc2.Context, session.ID, qtx)
			return err
		})

		// Assert
		if err == nil {
			t.Fatal("expected error for expired session")
		}
		if !errors.Is(err, ErrSessionExpired) {
			t.Errorf("should return ErrSessionExpired, got: %v", err)
		}
	})

	t.Run("nonexistent session ID", func(t *testing.T) {
		authService, dao := setupAuthService(t)
		tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)

		// Act
		err := dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
			_, err := authService.loadSessionFromDB(tc.Context, "non-existent-session-id", qtx)
			return err
		})

		// Assert
		if err == nil {
			t.Fatal("expected error for nonexistent session ID")
		}
		if !strings.Contains(err.Error(), "session not found") {
			t.Errorf("error should mention 'session not found', got: %v", err)
		}
	})
}

// TestRegenerateSession verifies that regenerateSession() creates a new session,
// stores it, and deletes the old one (preventing session fixation).
func TestRegenerateSession(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("test@example.com").Create()

	// Create and store an initial session
	tc := testutil.NewTestContext(http.MethodGet, "/dashboard", nil)
	oldSession, err := authService.newSession(tc.Context, nil)
	if err != nil {
		t.Fatalf("newSession returned error: %v", err)
	}
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.storeSession(tc.Context, oldSession, qtx)
	})
	if err != nil {
		t.Fatalf("storeSession returned error: %v", err)
	}

	oldSessionID := oldSession.ID

	// Add the old session cookie to simulate a real request
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: oldSessionID,
	})

	// Act
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return authService.regenerateSession(tc.Context, &user, qtx)
	})
	// Assert
	if err != nil {
		t.Fatalf("regenerateSession returned error: %v", err)
	}

	// Verify a new session is in context with different ID
	newSessionFromCtx, ok := tc.Context.Get("session").(*Session)
	if !ok || newSessionFromCtx == nil {
		t.Fatal("new session should be in context")
	}
	if newSessionFromCtx.ID == oldSessionID {
		t.Error("new session should have a different ID")
	}
	if newSessionFromCtx.UserID == nil {
		t.Fatal("new session should have UserID set")
	}
	if *newSessionFromCtx.UserID != user.ID {
		t.Errorf("new session UserID should match user, got %v, expected %v", *newSessionFromCtx.UserID, user.ID)
	}

	// Verify old session is deleted from database
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetSessionByID(ctx, oldSessionID)
		return err
	})
	if err == nil {
		t.Error("old session should be deleted from database")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("error should be pgx.ErrNoRows, got: %v", err)
	}

	// Verify new session exists in database
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetSessionByID(ctx, newSessionFromCtx.ID)
		return err
	})
	if err != nil {
		t.Fatalf("new session should exist in database: %v", err)
	}

	// Verify cookie is updated to new session ID
	cookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if cookie == nil {
		t.Fatal("session cookie should be set")
	}
	if cookie.Value != newSessionFromCtx.ID {
		t.Errorf("cookie should have new session ID, got %v, expected %v", cookie.Value, newSessionFromCtx.ID)
	}
}

// ---------------------------------------------------------------------------
// CSRF validation
// ---------------------------------------------------------------------------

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
