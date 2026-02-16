package auth

import (
	"context"
	"net/http"
	"testing"

	"github.com/kamalsingh200238/gobase/db"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/testutil"
)

// TestLogout_Success_ClearsSession verifies that the session is deleted from
// the database after logout.
func TestLogout_Success_ClearsSession(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("logout-session@example.com").Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	tc := testutil.NewTestContext(http.MethodPost, "/auth/logout", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.AuthLoginPage)

	// Act
	err := authService.Logout(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	// Verify session is deleted from database
	_, err = dao.Queries.GetSessionByID(context.Background(), sess.ID)
	if err == nil {
		t.Error("session should be deleted from database after logout")
	}
}

// TestLogout_Success_ClearsCookies verifies that both session and remember
// cookies are cleared (MaxAge=-1) after logout.
func TestLogout_Success_ClearsCookies(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("logout-cookies@example.com").Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	tc := testutil.NewTestContext(http.MethodPost, "/auth/logout", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.AuthLoginPage)

	// Act
	err := authService.Logout(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	testutil.AssertCookieCleared(t, tc, testAuthConfig.SessionCookieName)
	testutil.AssertCookieCleared(t, tc, testAuthConfig.RememberCookieName)
}

// TestLogout_Success_ClearsRememberToken verifies that only the remember token
// for the current device is deleted, not all tokens for the user.
func TestLogout_Success_ClearsRememberToken(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("logout-remember@example.com").Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	// Create two remember tokens: one for "this device", one for "another device"
	thisDeviceToken := NewRememberTokenFactory(t, dao).ForUser(user.ID).Create()
	otherDeviceToken := NewRememberTokenFactory(t, dao).ForUser(user.ID).Create()
	otherDeviceTokenHash := hashToken(otherDeviceToken)

	tc := testutil.NewTestContext(http.MethodPost, "/auth/logout", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.RememberCookieName,
		Value: thisDeviceToken,
	})
	tc.Echo.Reverse(routename.AuthLoginPage)

	// Act
	err := authService.Logout(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	// This device's token should be deleted
	thisDeviceTokenHash := hashToken(thisDeviceToken)
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, err := qtx.GetRememberTokenByHash(context.Background(), thisDeviceTokenHash)
		return err
	})
	if err == nil {
		t.Error("this device's remember token should be deleted after logout")
	}

	// Other device's token should still exist
	var otherToken db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		otherToken, fetchErr = qtx.GetRememberTokenByHash(context.Background(), otherDeviceTokenHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("other device's remember token should still exist: %v", err)
	}
	if otherToken.UserID != user.ID {
		t.Error("other device's token should still belong to the same user")
	}
}

// TestLogout_Success_RedirectsToLogin verifies that logout redirects to the
// login page with a 302 status.
func TestLogout_Success_RedirectsToLogin(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("logout-redirect@example.com").Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	tc := testutil.NewTestContext(http.MethodPost, "/auth/logout", nil)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.AuthLoginPage)

	// Act
	err := authService.Logout(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	testutil.AssertRedirect(t, tc.Recorder, http.StatusFound)
}
