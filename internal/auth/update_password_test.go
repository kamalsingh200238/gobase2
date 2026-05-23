package auth

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"golang.org/x/crypto/bcrypt"
)

func TestUpdatePassword_ValidChange_ReturnsSuccess(t *testing.T) {
	authService, dao := setupAuthService(t)
	oldPassword := "OldPassword1!"
	newPassword := "NewPassword1!"

	user := testutil.NewUserFactory(t, dao).
		WithEmail("update-pw@example.com").
		WithPassword(oldPassword).
		Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	form := url.Values{
		"password":                  {oldPassword},
		"new_password":              {newPassword},
		"new_password_confirmation": {newPassword},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", sess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "Password updated successfully")

	// Verify password was actually updated in DB
	var updatedUser db.User
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		updatedUser, err = qtx.GetUserByID(ctx, user.ID)
		return err
	})
	if err != nil {
		t.Fatalf("failed to fetch user: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(updatedUser.PasswordHash), []byte(newPassword)); err != nil {
		t.Error("password should be updated to the new password")
	}
}

func TestUpdatePassword_WrongOldPassword_ReturnsError(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).
		WithEmail("wrong-old-pw@example.com").
		WithPassword("CorrectPassword1!").
		Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	form := url.Values{
		"password":                  {"WrongPassword1!"},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", sess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusUnprocessableEntity)
	testutil.AssertBodyContains(t, tc.Recorder, "Incorrect password")
}

func TestUpdatePassword_WeakNewPassword_ReturnsValidationError(t *testing.T) {
	tests := []struct {
		name        string
		newPassword string
	}{
		{name: "too short", newPassword: "Short1!"},
		{name: "no uppercase", newPassword: "nouppercase1!"},
		{name: "no lowercase", newPassword: "NOLOWERCASE1!"},
		{name: "no digit", newPassword: "NoDigitsHere!"},
		{name: "no special char", newPassword: "NoSpecial1aa"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authService, dao := setupAuthService(t)
			user := testutil.NewUserFactory(t, dao).WithPassword("OldPassword1!").Create()
			sess := NewSessionFactory(t, authService).ForUser(&user).Create()

			form := url.Values{
				"password":                  {"OldPassword1!"},
				"new_password":              {tt.newPassword},
				"new_password_confirmation": {tt.newPassword},
			}
			tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
			tc.Context.Set("session", sess)

			err := authService.UpdatePassword(tc.Context)
			if err != nil {
				t.Fatalf("UpdatePassword returned error: %v", err)
			}
			testutil.AssertStatus(t, tc.Recorder, http.StatusUnprocessableEntity)
		})
	}
}

func TestUpdatePassword_PasswordMismatch_ReturnsError(t *testing.T) {
	authService, dao := setupAuthService(t)
	user := testutil.NewUserFactory(t, dao).
		WithEmail("mismatch-pw@example.com").
		WithPassword("OldPassword1!").
		Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	form := url.Values{
		"password":                  {"OldPassword1!"},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"DifferentPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", sess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusUnprocessableEntity)
	testutil.AssertBodyContains(t, tc.Recorder, "Passwords do not match")
}

func TestUpdatePassword_Success_InvalidatesOtherSessions(t *testing.T) {
	authService, dao := setupAuthService(t)
	oldPassword := "OldPassword1!"
	user := testutil.NewUserFactory(t, dao).
		WithEmail("invalidate-sessions@example.com").
		WithPassword(oldPassword).
		Create()

	// Create multiple sessions for the user
	currentSess := NewSessionFactory(t, authService).ForUser(&user).Create()
	otherSess1 := NewSessionFactory(t, authService).ForUser(&user).Create()
	otherSess2 := NewSessionFactory(t, authService).ForUser(&user).Create()

	form := url.Values{
		"password":                  {oldPassword},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", currentSess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)

	// Other sessions should be deleted
	_, err = dao.Queries.GetSessionByID(context.Background(), otherSess1.ID)
	if err == nil {
		t.Error("other session 1 should be deleted after password update")
	}
	_, err = dao.Queries.GetSessionByID(context.Background(), otherSess2.ID)
	if err == nil {
		t.Error("other session 2 should be deleted after password update")
	}
}

func TestUpdatePassword_Success_DeletesRememberTokens(t *testing.T) {
	authService, dao := setupAuthService(t)
	oldPassword := "OldPassword1!"
	user := testutil.NewUserFactory(t, dao).
		WithEmail("delete-remember@example.com").
		WithPassword(oldPassword).
		Create()
	rememberRaw := NewRememberTokenFactory(t, dao).ForUser(user.ID).Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()

	form := url.Values{
		"password":                  {oldPassword},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", sess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)

	// Remember token should be deleted
	rememberHash := hashToken(rememberRaw)
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.GetRememberTokenByHash(ctx, rememberHash)
		return err
	})
	if err == nil {
		t.Error("remember token should be deleted after password update")
	}
}

func TestUpdatePassword_Success_RegeneratesSession(t *testing.T) {
	authService, dao := setupAuthService(t)
	oldPassword := "OldPassword1!"
	user := testutil.NewUserFactory(t, dao).
		WithEmail("regenerate-sess@example.com").
		WithPassword(oldPassword).
		Create()
	sess := NewSessionFactory(t, authService).ForUser(&user).Create()
	oldSessionID := sess.ID

	form := url.Values{
		"password":                  {oldPassword},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	tc.Context.Set("session", sess)

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)

	// Session cookie should be set with a new session ID
	newSessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if newSessionCookie == nil {
		t.Fatal("session cookie should be set after password update")
	}
	if newSessionCookie.Value == oldSessionID {
		t.Error("session ID should change after password update (OWASP session regeneration)")
	}

	// Old session should be deleted
	_, err = dao.Queries.GetSessionByID(context.Background(), oldSessionID)
	if err == nil {
		t.Error("old session should be removed after regeneration")
	}

	// New session should exist and be authenticated
	var newDBSession db.Session
	err = dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		newDBSession, err = qtx.GetSessionByID(ctx, newSessionCookie.Value)
		return err
	})
	if err != nil {
		t.Fatalf("new session should exist in database: %v", err)
	}
	if newDBSession.UserID == nil || *newDBSession.UserID != user.ID {
		t.Error("new session should be authenticated with correct user")
	}
}

func TestUpdatePassword_NoSession_ReturnsError(t *testing.T) {
	authService, _ := setupAuthService(t)

	form := url.Values{
		"password":                  {"OldPassword1!"},
		"new_password":              {"NewPassword1!"},
		"new_password_confirmation": {"NewPassword1!"},
	}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/update-password", form)
	// No session set on context

	err := authService.UpdatePassword(tc.Context)
	if err != nil {
		t.Fatalf("UpdatePassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusInternalServerError)
}
