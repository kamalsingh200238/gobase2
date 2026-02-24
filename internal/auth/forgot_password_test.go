package auth

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/labstack/echo/v4"
)

func TestShowForgotPasswordPage_ReturnsOK(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	tc := testutil.NewTestContext(http.MethodGet, "/auth/forgot-password", nil)
	tc.Context.Set("session", sess)

	err := authService.ShowForgotPasswordPage(tc.Context)
	if err != nil {
		t.Fatalf("ShowForgotPasswordPage returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
}

func TestForgotPassword_ValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
	}{
		{
			name: "missing email",
			form: url.Values{"email": {""}},
		},
		{
			name: "invalid email format",
			form: url.Values{"email": {"notanemail"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authService, _ := setupAuthService(t)
			sess := NewSessionFactory(t, authService).Create()

			tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/forgot-password", tt.form)
			tc.Context.Set("session", sess)

			err := authService.ForgotPassword(tc.Context)
			if err != nil {
				t.Fatalf("ForgotPassword returned error: %v", err)
			}
			testutil.AssertStatus(t, tc.Recorder, http.StatusBadRequest)
		})
	}
}

func TestForgotPassword_ValidEmail_ReturnsSuccessConfirmation(t *testing.T) {
	authService, dao := setupAuthServiceWithTestPublisher(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("forgot@example.com").Create()
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{"email": {user.Email}}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/forgot-password", form)
	tc.Context.Set("session", sess)
	// Register the route name so URL builder works
	tc.Echo.POST("/auth/forgot-password", func(c echo.Context) error { return nil }).Name = routename.AuthForgotPassword
	tc.Echo.GET("/auth/password-reset", func(c echo.Context) error { return nil }).Name = routename.AuthPasswordResetPage

	err := authService.ForgotPassword(tc.Context)
	if err != nil {
		t.Fatalf("ForgotPassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "reset your password")
}

func TestForgotPassword_NonexistentEmail_ReturnsSuccessConfirmation(t *testing.T) {
	authService, _ := setupAuthService(t)
	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{"email": {"nobody@example.com"}}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/forgot-password", form)
	tc.Context.Set("session", sess)

	err := authService.ForgotPassword(tc.Context)
	if err != nil {
		t.Fatalf("ForgotPassword returned error: %v", err)
	}
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "reset your password")
}

func TestForgotPassword_RateLimited_ReturnsSuccessConfirmation(t *testing.T) {
	authService, dao := setupAuthServiceWithTestPublisher(t)
	user := testutil.NewUserFactory(t, dao).WithEmail("ratelimit@example.com").Create()

	// Create 5 tokens (hits the limit)
	for i := 0; i < maxForgotPasswordRequestsPerHour; i++ {
		NewPasswordResetTokenFactory(t, dao).
			ForUser(user.ID).
			ExpiresAt(time.Now().Add(15 * time.Minute)).
			Create()
	}

	sess := NewSessionFactory(t, authService).Create()

	form := url.Values{"email": {user.Email}}
	tc := testutil.NewTestContextWithForm(http.MethodPost, "/auth/forgot-password", form)
	tc.Context.Set("session", sess)
	tc.Echo.POST("/auth/forgot-password", func(c echo.Context) error { return nil }).Name = routename.AuthForgotPassword
	tc.Echo.GET("/auth/password-reset", func(c echo.Context) error { return nil }).Name = routename.AuthPasswordResetPage

	err := authService.ForgotPassword(tc.Context)
	if err != nil {
		t.Fatalf("ForgotPassword returned error: %v", err)
	}
	// Should still render success (anti-enumeration)
	testutil.AssertStatus(t, tc.Recorder, http.StatusOK)
	testutil.AssertBodyContains(t, tc.Recorder, "reset your password")
}
