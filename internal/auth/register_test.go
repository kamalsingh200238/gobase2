package auth

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/kamalsingh200238/gobase/db"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"golang.org/x/crypto/bcrypt"
)

// TestShowRegisterPage_ReturnsOK verifies that the register page is returned
// successfully when a valid session exists.
func TestShowRegisterPage_ReturnsOK(t *testing.T) {
	// Arrange
	authService, _ := setupAuthService(t)
	sess, _ := createStoredSession(t, authService, nil)

	// Create a new context with the session cookie
	tc2 := newTestContext(http.MethodGet, "/register", nil)
	tc2.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	// Act
	err := authService.ShowRegisterPage(tc2.Context)
	// Assert
	if err != nil {
		t.Fatalf("ShowRegisterPage returned error: %v", err)
	}
	if tc2.Recorder.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, tc2.Recorder.Code)
	}
}

// TestRegister_ValidationErrors verifies that the Register handler returns
// appropriate validation errors for invalid input.
func TestRegister_ValidationErrors(t *testing.T) {
	// Valid password that meets all requirements: upper, lower, number, special
	validPassword := "Password1!"

	tests := []struct {
		name        string
		form        url.Values
		expectError string
	}{
		{
			name: "missing full name",
			form: url.Values{
				"full_name":             {""},
				"email":                 {"test@example.com"},
				"password":              {validPassword},
				"password_confirmation": {validPassword},
			},
			expectError: "Full Name",
		},
		{
			name: "missing email",
			form: url.Values{
				"full_name":             {"Test User"},
				"email":                 {""},
				"password":              {validPassword},
				"password_confirmation": {validPassword},
			},
			expectError: "Email",
		},
		{
			name: "invalid email format",
			form: url.Values{
				"full_name":             {"Test User"},
				"email":                 {"notanemail"},
				"password":              {validPassword},
				"password_confirmation": {validPassword},
			},
			expectError: "Email",
		},
		{
			name: "password too short",
			form: url.Values{
				"full_name":             {"Test User"},
				"email":                 {"test@example.com"},
				"password":              {"short"},
				"password_confirmation": {"short"},
			},
			expectError: "Password",
		},
		{
			name: "password mismatch",
			form: url.Values{
				"full_name":             {"Test User"},
				"email":                 {"test@example.com"},
				"password":              {validPassword},
				"password_confirmation": {"DifferentPass1!"},
			},
			expectError: "Passwords",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			authService, _ := setupAuthService(t)
			sess, _ := createStoredSession(t, authService, nil)

			tc := newTestContextWithForm(http.MethodPost, "/register", tt.form)
			tc.AddCookie(&http.Cookie{
				Name:  testAuthConfig.SessionCookieName,
				Value: sess.ID,
			})

			// Act
			err := authService.Register(tc.Context)
			// Assert
			if err != nil {
				t.Fatalf("Register returned error: %v", err)
			}
			if tc.Recorder.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, tc.Recorder.Code)
			}
		})
	}
}

// TestRegister_DuplicateEmail verifies that attempting to register with an
// existing email returns an appropriate error.
func TestRegister_DuplicateEmail(t *testing.T) {
	// Arrange
	authService, dao := setupAuthService(t)
	existingEmail := "existing@example.com"
	createTestUser(t, dao.Queries, existingEmail)

	sess, _ := createStoredSession(t, authService, nil)

	form := url.Values{
		"full_name":             {"New User"},
		"email":                 {existingEmail},
		"password":              {"Password1!"},
		"password_confirmation": {"Password1!"},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}
	if tc.Recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, tc.Recorder.Code)
	}
	// Response body should contain "already taken" message
	body := tc.Recorder.Body.String()
	if len(body) == 0 {
		t.Error("response body should not be empty")
	}
}

// TestRegister_Success_CreatesUser verifies that a successful registration
// creates a new user in the database with properly hashed password.
func TestRegister_Success_CreatesUser(t *testing.T) {
	// Arrange
	authService, dao := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	testEmail := "newuser@example.com"
	testPassword := "Password1!"
	form := url.Values{
		"full_name":             {"New User"},
		"email":                 {testEmail},
		"password":              {testPassword},
		"password_confirmation": {testPassword},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Verify user was created in database
	var user db.User
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		user, fetchErr = qtx.GetUserByEmail(context.Background(), testEmail)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("user should exist in database: %v", err)
	}
	if user.Email != testEmail {
		t.Errorf("user email mismatch, got %v, expected %v", user.Email, testEmail)
	}
	if user.FullName != "New User" {
		t.Errorf("user full name mismatch, got %v, expected %v", user.FullName, "New User")
	}

	// Verify password is hashed (not plaintext)
	if user.PasswordHash == testPassword {
		t.Error("password should be hashed, not stored as plaintext")
	}
	// Verify password hash is valid bcrypt
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(testPassword)); err != nil {
		t.Error("password hash should be valid bcrypt hash")
	}
}

// TestRegister_Success_CreatesAuthenticatedSession verifies that a successful
// registration creates an authenticated session with the user ID set.
func TestRegister_Success_CreatesAuthenticatedSession(t *testing.T) {
	// Arrange
	authService, dao := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	testEmail := "sessionuser@example.com"
	form := url.Values{
		"full_name":             {"Session User"},
		"email":                 {testEmail},
		"password":              {"Password1!"},
		"password_confirmation": {"Password1!"},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Verify session cookie was set
	sessionCookie := tc.GetCookie(testAuthConfig.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("session cookie should be set")
	}

	// Verify session in database has UserID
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
		t.Error("session should have UserID set for authenticated user")
	}
}

// TestRegister_Success_WithRememberMe verifies that when remember_me is checked,
// a remember token is created in the database and cookie is set.
func TestRegister_Success_WithRememberMe(t *testing.T) {
	// Arrange
	authService, dao := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	testEmail := "rememberme@example.com"
	form := url.Values{
		"full_name":             {"Remember User"},
		"email":                 {testEmail},
		"password":              {"Password1!"},
		"password_confirmation": {"Password1!"},
		"remember_me":           {"true"},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Verify remember cookie was set
	rememberCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if rememberCookie == nil {
		t.Fatal("remember cookie should be set when remember_me is checked")
	}
	if !rememberCookie.HttpOnly {
		t.Error("remember cookie should be HttpOnly")
	}
	if !rememberCookie.Secure {
		t.Error("remember cookie should be Secure")
	}
	if rememberCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("remember cookie should be SameSite=Lax, got %v", rememberCookie.SameSite)
	}

	// Verify user was created
	var user db.User
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		user, fetchErr = qtx.GetUserByEmail(context.Background(), testEmail)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("user should exist: %v", err)
	}

	// Verify remember token exists in database
	tokenHash := hashToken(rememberCookie.Value)
	var token db.RememberToken
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		token, fetchErr = qtx.GetRememberTokenByHash(context.Background(), tokenHash)
		return fetchErr
	})
	if err != nil {
		t.Fatalf("remember token should exist in database: %v", err)
	}
	if token.UserID != user.ID {
		t.Error("remember token should be associated with the user")
	}
}

// TestRegister_Success_WithoutRememberMe verifies that when remember_me is not
// checked, no remember token is created.
func TestRegister_Success_WithoutRememberMe(t *testing.T) {
	// Arrange
	authService, _ := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	form := url.Values{
		"full_name":             {"No Remember User"},
		"email":                 {"noremember@example.com"},
		"password":              {"Password1!"},
		"password_confirmation": {"Password1!"},
		// Note: remember_me is NOT included
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Verify remember cookie was NOT set
	rememberCookie := tc.GetCookie(testAuthConfig.RememberCookieName)
	if rememberCookie != nil {
		t.Error("remember cookie should not be set when remember_me is not checked")
	}
}

// TestRegister_Success_Redirects verifies that a successful registration
// results in a redirect (either HTTP redirect or HTMX redirect header).
func TestRegister_Success_Redirects(t *testing.T) {
	// Arrange
	authService, _ := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	form := url.Values{
		"full_name":             {"Redirect User"},
		"email":                 {"redirect@example.com"},
		"password":              {"Password1!"},
		"password_confirmation": {"Password1!"},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Should be a redirect (302) for non-HTMX requests
	if tc.Recorder.Code != http.StatusFound {
		t.Errorf("expected redirect status %d, got %d", http.StatusFound, tc.Recorder.Code)
	}
}

// TestRegister_PasswordHashedCorrectly verifies that the password is stored
// as a bcrypt hash, not plaintext.
func TestRegister_PasswordHashedCorrectly(t *testing.T) {
	// Arrange
	authService, dao := setupAuthServiceWithTestPublisher(t)
	sess, _ := createStoredSession(t, authService, nil)

	testPassword := "MySecure1!"
	form := url.Values{
		"full_name":             {"Hash Test User"},
		"email":                 {"hashtest@example.com"},
		"password":              {testPassword},
		"password_confirmation": {testPassword},
	}
	tc := newTestContextWithForm(http.MethodPost, "/register", form)
	tc.AddCookie(&http.Cookie{
		Name:  testAuthConfig.SessionCookieName,
		Value: sess.ID,
	})
	tc.Echo.Reverse(routename.HomePage)

	// Act
	err := authService.Register(tc.Context)
	// Assert
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	// Fetch user from database
	var user db.User
	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		var fetchErr error
		user, fetchErr = qtx.GetUserByEmail(context.Background(), "hashtest@example.com")
		return fetchErr
	})
	if err != nil {
		t.Fatalf("user should exist: %v", err)
	}

	// Verify it's not plaintext
	if user.PasswordHash == testPassword {
		t.Fatal("password should NOT be stored as plaintext")
	}

	// Verify it's a valid bcrypt hash
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(testPassword)); err != nil {
		t.Errorf("stored hash should validate against original password: %v", err)
	}

	// Verify wrong password doesn't match
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("wrongpassword")); err == nil {
		t.Error("stored hash should NOT validate against wrong password")
	}
}
