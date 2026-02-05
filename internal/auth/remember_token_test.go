package auth

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
)

// TestIssueRememberToken_StoresHashedToken verifies that the raw token is hashed
// before storage, so the stored value differs from the cookie value.
func TestIssueRememberToken_StoresHashedToken(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "remember@example.com")
	tc := newTestContext(http.MethodPost, "/login", nil)

	// Act
	err := authService.IssueRememberToken(tc.Context, user.ID)
	// Assert
	if err != nil {
		t.Fatalf("IssueRememberToken returned error: %v", err)
	}

	// Get raw token from cookie
	cookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if cookie == nil {
		t.Fatal("remember cookie should be set")
	}
	rawToken := cookie.Value

	// Verify raw token != stored hash
	storedHash := hashToken(rawToken)
	if rawToken == storedHash {
		t.Error("raw token should differ from stored hash")
	}

	// Verify token exists in database with hash
	var token db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		token, fetchErr = qtx.GetRememberTokenByHash(context.Background(), storedHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("token should exist in database: %v", err)
	}
	if token.UserID != user.ID {
		t.Error("token should be associated with the correct user")
	}
}

// TestIssueRememberToken_SetsCookieCorrectly verifies that the remember cookie
// has the correct security attributes.
func TestIssueRememberToken_SetsCookieCorrectly(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "cookie@example.com")
	tc := newTestContext(http.MethodPost, "/login", nil)

	// Act
	err := authService.IssueRememberToken(tc.Context, user.ID)
	// Assert
	if err != nil {
		t.Fatalf("IssueRememberToken returned error: %v", err)
	}

	cookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if cookie == nil {
		t.Fatal("remember cookie should be set")
	}

	if cookie.Name != testAuthConfig.RememberCookieName {
		t.Errorf("cookie name mismatch, got %v, expected %v", cookie.Name, testAuthConfig.RememberCookieName)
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
}

// TestIssueRememberToken_TokenExpiry verifies that the token expires_at is set
// correctly based on the RememberDuration config.
func TestIssueRememberToken_TokenExpiry(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "expiry@example.com")
	tc := newTestContext(http.MethodPost, "/login", nil)

	beforeIssue := time.Now()

	// Act
	err := authService.IssueRememberToken(tc.Context, user.ID)
	// Assert
	if err != nil {
		t.Fatalf("IssueRememberToken returned error: %v", err)
	}

	afterIssue := time.Now()

	cookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if cookie == nil {
		t.Fatal("remember cookie should be set")
	}

	storedHash := hashToken(cookie.Value)
	var token db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		token, fetchErr = qtx.GetRememberTokenByHash(context.Background(), storedHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("token should exist in database: %v", err)
	}

	expectedExpiry := beforeIssue.Add(time.Duration(testAuthConfig.RememberDuration) * time.Second)
	maxExpiry := afterIssue.Add(time.Duration(testAuthConfig.RememberDuration) * time.Second)

	if token.ExpiresAt.Before(expectedExpiry) {
		t.Errorf("token expires too soon, expected at least %v, got %v", expectedExpiry, token.ExpiresAt)
	}
	if token.ExpiresAt.After(maxExpiry.Add(time.Second)) {
		t.Errorf("token expires too late, expected at most %v, got %v", maxExpiry, token.ExpiresAt)
	}
}

// TestRefreshSession_ValidToken_CreatesSession verifies that a valid remember
// token creates a new authenticated session.
func TestRefreshSession_ValidToken_CreatesSession(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "refresh@example.com")

	// Create a valid remember token
	rawToken := createRememberToken(t, dao, user.ID, time.Now().Add(time.Hour))

	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("RefreshSessionFromRememberToken returned error: %v", err)
	}

	// Verify session was created
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("session cookie should be set after refresh")
	}

	// Verify session exists in database
	var dbSession db.Session
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		dbSession, fetchErr = qtx.GetSessionByID(context.Background(), sessionCookie.Value)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("session should exist in database: %v", err)
	}
	if dbSession.UserID == nil {
		t.Error("session should have UserID set")
	}
	if *dbSession.UserID != user.ID {
		t.Errorf("session UserID mismatch, got %v, expected %v", *dbSession.UserID, user.ID)
	}
}

// TestRefreshSession_ValidToken_RotatesToken verifies that after using a remember
// token, the old token is deleted and a new one is created.
func TestRefreshSession_ValidToken_RotatesToken(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "rotate@example.com")

	// Create a valid remember token
	originalExpiry := time.Now().Add(24 * time.Hour)
	rawToken := createRememberToken(t, dao, user.ID, originalExpiry)
	oldTokenHash := hashToken(rawToken)

	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("RefreshSessionFromRememberToken returned error: %v", err)
	}

	// Verify old token is deleted
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, fetchErr := qtx.GetRememberTokenByHash(context.Background(), oldTokenHash)
		return fetchErr
	})
	if err == nil {
		t.Error("old token should be deleted after rotation")
	}

	// Verify new token cookie is set
	newCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if newCookie == nil {
		t.Fatal("new remember cookie should be set")
	}
	if newCookie.Value == rawToken {
		t.Error("new token should differ from old token")
	}

	// Verify new token exists in database
	newTokenHash := hashToken(newCookie.Value)
	var newToken db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		newToken, fetchErr = qtx.GetRememberTokenByHash(context.Background(), newTokenHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("new token should exist in database: %v", err)
	}
	if newToken.UserID != user.ID {
		t.Error("new token should be associated with the same user")
	}
}

// TestRefreshSession_MaintainsOriginalExpiry verifies that token rotation
// preserves the original expiry time (hard timeout enforcement).
func TestRefreshSession_MaintainsOriginalExpiry(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "expiry-maintain@example.com")

	// Create a token with a specific expiry
	originalExpiry := time.Now().Add(7 * 24 * time.Hour) // 7 days from now
	rawToken := createRememberToken(t, dao, user.ID, originalExpiry)

	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("RefreshSessionFromRememberToken returned error: %v", err)
	}

	// Get new token and verify expiry matches original
	newCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if newCookie == nil {
		t.Fatal("new cookie should be set")
	}

	newTokenHash := hashToken(newCookie.Value)
	var newToken db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		newToken, fetchErr = qtx.GetRememberTokenByHash(context.Background(), newTokenHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("new token should exist: %v", err)
	}

	// Allow 1 second tolerance for timing
	timeDiff := newToken.ExpiresAt.Sub(originalExpiry).Abs()
	if timeDiff > time.Second {
		t.Errorf("new token expiry should match original, got %v, expected %v", newToken.ExpiresAt, originalExpiry)
	}
}

// TestRefreshSession_InvalidToken_ClearsCookies verifies that an invalid remember
// token clears both session and remember cookies.
func TestRefreshSession_InvalidToken_ClearsCookies(t *testing.T) {
	// Arrange
	authService, _ := setupAuthService(t)
	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: "invalid-token-value",
	})

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert - should not return error, just clear cookies
	if err != nil {
		t.Fatalf("RefreshSessionFromRememberToken should not return error for invalid token: %v", err)
	}

	// Check that cookies are cleared (MaxAge=-1)
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie != nil && sessionCookie.MaxAge != -1 {
		t.Error("session cookie should be cleared")
	}

	rememberCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if rememberCookie != nil && rememberCookie.MaxAge != -1 {
		t.Error("remember cookie should be cleared")
	}
}

// TestRefreshSession_ExpiredToken_ClearsCookies verifies that an expired remember
// token clears both cookies.
func TestRefreshSession_ExpiredToken_ClearsCookies(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "expired@example.com")

	// Create a token that has already expired
	// Note: We can't actually create an expired token via the helper since the DB query
	// filters by expires_at > now(). Instead, we create a token and manually expire it.
	rawToken, _ := generateRandomToken(32)
	tokenHash := hashToken(rawToken)
	expiredAt := time.Now().Add(-1 * time.Hour) // expired 1 hour ago

	err := dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, err := qtx.CreateRememberToken(context.Background(), db.CreateRememberTokenParams{
			TokenHash: tokenHash,
			UserID:    user.ID,
			ExpiresAt: expiredAt,
		})
		return err
	})
	if err != nil {
		t.Fatalf("failed to create expired token: %v", err)
	}

	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	// Act
	err = authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert - should not return error, just clear cookies
	if err != nil {
		t.Fatalf("should not return error for expired token: %v", err)
	}

	// Since the token is expired, GetRememberTokenByHash won't find it
	// The method should clear cookies in this case
	rememberCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if rememberCookie != nil && rememberCookie.MaxAge != -1 {
		t.Error("remember cookie should be cleared for expired token")
	}
}

// TestRefreshSession_NoCookie_ReturnsNil verifies that when no remember cookie
// exists, the method returns nil without error.
func TestRefreshSession_NoCookie_ReturnsNil(t *testing.T) {
	// Arrange
	authService, _ := setupAuthService(t)
	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	// No cookie added

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert
	if err != nil {
		t.Errorf("should return nil for missing cookie, got error: %v", err)
	}

	// No session should be created
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie != nil {
		t.Error("no session cookie should be set when no remember token exists")
	}
}

// TestClearAuthCookies_BothCleared verifies that ClearAuthCookies clears both
// session and remember cookies with MaxAge=-1.
func TestClearAuthCookies_BothCleared(t *testing.T) {
	// Arrange
	authService, _ := setupAuthService(t)
	tc := newTestContext(http.MethodPost, "/logout", nil)

	// Act
	authService.ClearAuthCookies(tc.Context)

	// Assert
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("session cookie should be set (to clear it)")
	}
	if sessionCookie.MaxAge != -1 {
		t.Errorf("session cookie MaxAge should be -1, got %d", sessionCookie.MaxAge)
	}
	if sessionCookie.Value != "" {
		t.Error("session cookie value should be empty")
	}

	rememberCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if rememberCookie == nil {
		t.Fatal("remember cookie should be set (to clear it)")
	}
	if rememberCookie.MaxAge != -1 {
		t.Errorf("remember cookie MaxAge should be -1, got %d", rememberCookie.MaxAge)
	}
	if rememberCookie.Value != "" {
		t.Error("remember cookie value should be empty")
	}
}

// TestRefreshSession_SetsNewRememberCookie verifies that the new raw token is
// sent in the response cookie after rotation.
func TestRefreshSession_SetsNewRememberCookie(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := createTestUser(t, dao.Queries, "newcookie@example.com")

	rawToken := createRememberToken(t, dao, user.ID, time.Now().Add(time.Hour))

	tc := newTestContext(http.MethodGet, "/dashboard", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: rawToken,
	})

	// Act
	err := authService.RefreshSessionFromRememberToken(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("RefreshSessionFromRememberToken returned error: %v", err)
	}

	newCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if newCookie == nil {
		t.Fatal("new remember cookie should be set")
	}

	// Verify the cookie value (raw token) can be used to look up the token
	newTokenHash := hashToken(newCookie.Value)
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, fetchErr := qtx.GetRememberTokenByHash(context.Background(), newTokenHash)
		return fetchErr
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			t.Error("new cookie value should correspond to a valid token in database")
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
