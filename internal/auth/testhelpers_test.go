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
// Session Factory
// -----------------------------------------------------------------------------

// SessionFactory builds stored sessions using the builder pattern.
// Lives in auth package because it needs unexported newSession/storeSession.
type SessionFactory struct {
	t           *testing.T
	authService *AuthService
	user        *db.User
}

func NewSessionFactory(t *testing.T, authService *AuthService) *SessionFactory {
	t.Helper()
	return &SessionFactory{t: t, authService: authService}
}

func (f *SessionFactory) ForUser(user *db.User) *SessionFactory {
	f.user = user
	return f
}

// Create stores a session in the database and returns it.
func (f *SessionFactory) Create() *Session {
	f.t.Helper()
	tc := testutil.NewTestContext("GET", "/", nil)
	sess, err := f.authService.newSession(tc.Context, f.user)
	if err != nil {
		f.t.Fatalf("failed to create session: %v", err)
	}
	if err := f.authService.db.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		return f.authService.storeSession(tc.Context, sess, qtx)
	}); err != nil {
		f.t.Fatalf("failed to store session: %v", err)
	}
	return sess
}

// -----------------------------------------------------------------------------
// Remember Token Factory
// -----------------------------------------------------------------------------

// RememberTokenFactory builds remember tokens using the builder pattern.
// Lives in auth package because it needs unexported generateRandomToken/hashToken.
type RememberTokenFactory struct {
	t         *testing.T
	dao       *testutil.TestDAO
	userID    uuid.UUID
	expiresAt time.Time
}

func NewRememberTokenFactory(t *testing.T, dao *testutil.TestDAO) *RememberTokenFactory {
	t.Helper()
	return &RememberTokenFactory{
		t:         t,
		dao:       dao,
		expiresAt: time.Now().Add(24 * time.Hour),
	}
}

func (f *RememberTokenFactory) ForUser(userID uuid.UUID) *RememberTokenFactory {
	f.userID = userID
	return f
}

func (f *RememberTokenFactory) ExpiresAt(t time.Time) *RememberTokenFactory {
	f.expiresAt = t
	return f
}

// Create inserts a remember token into the database and returns the raw token string.
func (f *RememberTokenFactory) Create() string {
	f.t.Helper()
	rawToken, err := generateRandomToken(32)
	if err != nil {
		f.t.Fatalf("failed to generate token: %v", err)
	}
	tokenHash := hashToken(rawToken)

	err = f.dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.CreateRememberToken(ctx, db.CreateRememberTokenParams{
			TokenHash: tokenHash,
			UserID:    f.userID,
			ExpiresAt: f.expiresAt,
		})
		return err
	})
	if err != nil {
		f.t.Fatalf("failed to create remember token: %v", err)
	}
	return rawToken
}

// -----------------------------------------------------------------------------
// Password Reset Token Factory
// -----------------------------------------------------------------------------

// PasswordResetTokenFactory builds password reset tokens using the builder pattern.
// Lives in auth package because it needs unexported generateRandomToken/hashToken.
type PasswordResetTokenFactory struct {
	t         *testing.T
	dao       *testutil.TestDAO
	userID    uuid.UUID
	expiresAt time.Time
}

func NewPasswordResetTokenFactory(t *testing.T, dao *testutil.TestDAO) *PasswordResetTokenFactory {
	t.Helper()
	return &PasswordResetTokenFactory{
		t:         t,
		dao:       dao,
		expiresAt: time.Now().Add(15 * time.Minute),
	}
}

func (f *PasswordResetTokenFactory) ForUser(userID uuid.UUID) *PasswordResetTokenFactory {
	f.userID = userID
	return f
}

func (f *PasswordResetTokenFactory) ExpiresAt(t time.Time) *PasswordResetTokenFactory {
	f.expiresAt = t
	return f
}

// Create inserts a password reset token into the database and returns the raw token string.
func (f *PasswordResetTokenFactory) Create() string {
	f.t.Helper()
	rawToken, err := generateRandomToken(32)
	if err != nil {
		f.t.Fatalf("failed to generate token: %v", err)
	}
	tokenHash := hashToken(rawToken)

	err = f.dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		_, err := qtx.CreatePasswordResetToken(ctx, db.CreatePasswordResetTokenParams{
			TokenHash: tokenHash,
			UserID:    f.userID,
			ExpiresAt: f.expiresAt,
		})
		return err
	})
	if err != nil {
		f.t.Fatalf("failed to create password reset token: %v", err)
	}
	return rawToken
}
