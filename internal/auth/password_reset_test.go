package auth

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/kamalsingh200238/gobase/db"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

func TestShowPasswordResetPage_ValidToken_ReturnsOK(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-show@example.com").Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/auth/password-reset?token="+rawToken, nil)
	tc.Context.Set("session", sess)
	tc.Context.SetParamNames()
	tc.Context.QueryParams().Set("token", rawToken)

	err := authService.ShowPasswordResetPage(tc.Context)
	if err != nil {
		t.Fatalf("ShowPasswordResetPage returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
}

func TestShowPasswordResetPage_MissingToken_ReturnsExpired(t *testing.T) {
	authService, _ := setupAuthService(t)

	tc := testutil.NewTestContext(http.MethodGet, "/auth/password-reset", nil)

	err := authService.ShowPasswordResetPage(tc.Context)
	if err != nil {
		t.Fatalf("ShowPasswordResetPage returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "password reset token expired")
}

func TestShowPasswordResetPage_ExpiredToken_ReturnsExpired(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-expired@example.com").Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).
		ForUser(user.ID).
		ExpiresAt(time.Now().Add(-1 * time.Hour)).
		Create()

	tc := testutil.NewTestContext(http.MethodGet, "/auth/password-reset?token="+rawToken, nil)
	tc.Context.QueryParams().Set("token", rawToken)

	err := authService.ShowPasswordResetPage(tc.Context)
	if err != nil {
		t.Fatalf("ShowPasswordResetPage returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "password reset token expired")
}

func TestResetPassword_ValidToken_UpdatesPassword(t *testing.T) {
	authService, dao := setupAuthService(t)
	oldPassword := "OldPassword1!"
	newPassword := "NewPassword1!"
	user := testutil.NewUserFactory(t, dao).
		WithEmail("reset-update@example.com").
		WithPassword(oldPassword).
		Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {newPassword},
		"password_confirmation": {newPassword},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}

	// Verify password was updated
	var updatedUser db.User
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		updatedUser, err = qtx.GetUserByEmail(ctx, user.Email)
		return err
	})
	if err != nil {
		t.Fatalf("failed to fetch user: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(updatedUser.PasswordHash), []byte(newPassword)); err != nil {
		t.Error("password should be updated to the new password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(updatedUser.PasswordHash), []byte(oldPassword)); err == nil {
		t.Error("password should no longer match the old password")
	}
}

func TestResetPassword_ValidToken_DeletesToken(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-deltoken@example.com").Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}

	// Verify token was deleted (lookup by hash should fail)
	tokenHash := hashToken(rawToken)
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetUserByPasswordResetToken(ctx, tokenHash)
		return err
	})
	if err == nil {
		t.Error("password reset token should be deleted after successful reset")
	}
}

func TestResetPassword_ValidToken_InvalidatesAllSessions(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-sessions@example.com").Create()
	// Create multiple sessions for the user
	sess1 := NewSessionFactory(t, authService).ForUser(&user).Create()
	sess2 := NewSessionFactory(t, authService).ForUser(&user).Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()

	// Use a fresh guest session for the request (password reset page is guest-only)
	guestSess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", guestSess)
	tc.Context.QueryParams().Set("token", rawToken)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}

	// Verify both sessions are deleted
	_, err = dao.Queries.GetSessionByID(context.Background(), sess1.ID)
	if err == nil {
		t.Error("session 1 should be deleted after password reset")
	}
	_, err = dao.Queries.GetSessionByID(context.Background(), sess2.ID)
	if err == nil {
		t.Error("session 2 should be deleted after password reset")
	}
}

func TestResetPassword_ValidToken_InvalidatesAllRememberTokens(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-remember@example.com").Create()
	rememberRaw := NewRememberTokenFactory(t, dao).ForUser(user.ID).Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}

	// Verify remember token is deleted
	rememberHash := hashToken(rememberRaw)
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetRememberTokenByHash(ctx, rememberHash)
		return err
	})
	if err == nil {
		t.Error("remember token should be deleted after password reset")
	}
}

func TestResetPassword_ValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
	}{
		{
			name: "missing password",
			form: url.Values{
				"password":              {""},
				"password_confirmation": {"NewPassword1!"},
			},
		},
		{
			name: "password too short",
			form: url.Values{
				"password":              {"short"},
				"password_confirmation": {"short"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authService, dao := setupAuthService(t)
			user := testutil.NewUserFactory(t, dao).Create()
			rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
			sess := NewSessionFactory(t, authService).Create()

			tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, tt.form)
			tc.Context.Set("session", sess)
			tc.Context.QueryParams().Set("token", rawToken)

			err := authService.ResetPassword(tc.Context)
			if err != nil {
				t.Fatalf("ResetPassword returned error: %v", err)
			}
			testutil.AssertStatus(t, tc.Recorder, http.StatusBadRequest)
		})
	}
}

func TestResetPassword_PasswordMismatch(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"DifferentPass1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusBadRequest)
}

func TestResetPassword_ExpiredToken_ReturnsExpired(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).
		ForUser(user.ID).
		ExpiresAt(time.Now().Add(-1 * time.Hour)).
		Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "password reset token expired")
}

func TestResetPassword_Success_RedirectsToLogin(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("reset-redirect@example.com").Create()
	rawToken := NewPasswordResetTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{
		"password":              {"NewPassword1!"},
		"password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/password-reset?token="+rawToken, form)
	tc.Context.Set("session", sess)
	tc.Context.QueryParams().Set("token", rawToken)
	tc.Echo.GET("/auth/login", func(c echo.Context) error { return nil }).Name = routename.AuthLoginPage

	err := authService.ResetPassword(tc.Context)
	if err != nil {
		t.Fatalf("ResetPassword returned error: %v", err)
	}
	testutil.AssertRedirect(t, tc.Recorder, http.StatusFound)
}
