package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"golang.org/x/crypto/bcrypt"
)

// -----------------------------------------------------------------------------
// Test Configuration
// -----------------------------------------------------------------------------

var testAuthConfig = cfg.AuthConfig{
	SessionCookieName:  "test_session",
	SessionDuration:    3600,
	RememberCookieName: "test_remember",
	RememberDuration:   86400,
}

// testPassword is the plaintext password used for all test users.
// Tests can use this to authenticate as users created by createTestUser.
const testPassword = "testpassword123"

// initValidation ensures the custom validators are registered once.
var initValidation = sync.OnceFunc(func() {
	validation.New()
})

// -----------------------------------------------------------------------------
// Auth Service Setup
// -----------------------------------------------------------------------------

func setupAuthService(t *testing.T) (*AuthService, *testutil.TestDAO) {
	t.Helper()
	initValidation()
	dao := testutil.SetupTestTx(t)
	return NewAuthService(testAuthConfig, dao, nil), dao
}

// setupAuthServiceWithTestPublisher creates an AuthService with a real event publisher.
func setupAuthServiceWithTestPublisher(t *testing.T) (*AuthService, *testutil.TestDAO) {
	t.Helper()
	dao := testutil.SetupTestTx(t)
	pub := testutil.SetupTestPublisher(t)
	return NewAuthService(testAuthConfig, dao, pub), dao
}

// -----------------------------------------------------------------------------
// Test Data Helpers
// -----------------------------------------------------------------------------

// createStoredSession creates and stores a session in the database.
func createStoredSession(t *testing.T, authService *AuthService, user *db.User) (*Session, *testutil.TestContext) {
	t.Helper()
	tc := testutil.NewTestContext("GET", "/", nil)
	sess, err := authService.newSession(tc.Context, user)
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}
	if err := authService.storeSession(tc.Context, sess); err != nil {
		t.Fatalf("failed to store session: %v", err)
	}
	return sess, tc
}

func createTestUser(t *testing.T, q *db.Queries, email string) db.User {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("failed to generate user ID: %v", err)
	}

	// Hash a known password so tests can authenticate
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	user, err := q.CreateUser(context.Background(), db.CreateUserParams{
		ID:           id,
		FullName:     "Test User",
		Email:        email,
		PasswordHash: string(hashedPassword),
	})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	return user
}

// createTestUserWithPassword creates a user with a properly hashed password for login tests.
func createTestUserWithPassword(t *testing.T, q *db.Queries, email, password string) db.User {
	t.Helper()

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("failed to generate user ID: %v", err)
	}
	user, err := q.CreateUser(context.Background(), db.CreateUserParams{
		ID:           id,
		FullName:     "Test User",
		Email:        email,
		PasswordHash: string(hashedPassword),
	})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	return user
}

// -----------------------------------------------------------------------------
// Session Helpers
// -----------------------------------------------------------------------------

// createRememberToken creates a remember token for a user and returns the raw token.
func createRememberToken(t *testing.T, dao *testutil.TestDAO, userID uuid.UUID, expiresAt time.Time) string {
	t.Helper()
	rawToken, err := generateRandomToken(32)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}
	tokenHash := hashToken(rawToken)

	err = dao.WithTransaction(context.Background(), func(qtx *db.Queries) error {
		_, err := qtx.CreateRememberToken(context.Background(), db.CreateRememberTokenParams{
			TokenHash: tokenHash,
			UserID:    userID,
			ExpiresAt: expiresAt,
		})
		return err
	})
	if err != nil {
		t.Fatalf("failed to create remember token: %v", err)
	}
	return rawToken
}
