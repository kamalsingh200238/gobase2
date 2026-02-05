package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/testutil"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/labstack/echo/v4"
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

// -----------------------------------------------------------------------------
// Echo Context Helpers
// -----------------------------------------------------------------------------

type testContext struct {
	Context  echo.Context
	Recorder *httptest.ResponseRecorder
	Echo     *echo.Echo
}

func newTestContext(method, path string, body io.Reader) *testContext {
	e := echo.New()
	req := httptest.NewRequest(method, path, body)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	return &testContext{Context: e.NewContext(req, rec), Recorder: rec, Echo: e}
}

func newTestContextWithForm(method, path string, form url.Values) *testContext {
	e := echo.New()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	return &testContext{Context: e.NewContext(req, rec), Recorder: rec, Echo: e}
}

func (tc *testContext) AddCookie(c *http.Cookie) { tc.Context.Request().AddCookie(c) }

func (tc *testContext) SetCSRFHeader(token string) {
	tc.Context.Request().Header.Set("X-CSRF-TOKEN", token)
}

func (tc *testContext) GetCookie(name string) *http.Cookie {
	var result *http.Cookie
	for _, c := range tc.Recorder.Result().Cookies() {
		if c.Name == name {
			result = c
		}
	}
	return result
}

// -----------------------------------------------------------------------------
// Test Data Helpers
// -----------------------------------------------------------------------------

func createTestUser(t *testing.T, q *db.Queries, email string) db.User {
	t.Helper()
	id, _ := uuid.NewV7()
	user, err := q.CreateUser(context.Background(), db.CreateUserParams{
		ID:           id,
		FullName:     "Test User",
		Email:        email,
		PasswordHash: "$2a$10$dummy.hash.for.testing",
	})
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	return user
}

// -----------------------------------------------------------------------------
// Event Publisher Helpers
// -----------------------------------------------------------------------------

// getTestRedisAddr returns the Redis address for testing.
// Uses TEST_REDIS_ADDR env var if set, otherwise defaults to docker-compose Redis.
func getTestRedisAddr() string {
	return "localhost:6379"
}

// setupTestPublisher creates a real event.Publisher connected to test Redis.
// Returns nil if Redis is not available (tests should skip if they require it).
func setupTestPublisher(t *testing.T) *event.Publisher {
	t.Helper()
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: getTestRedisAddr()})
	t.Cleanup(func() { _ = client.Close() })
	return event.NewPublisher(client)
}

// setupAuthServiceWithTestPublisher creates an AuthService with a real event publisher.
func setupAuthServiceWithTestPublisher(t *testing.T) (*AuthService, *testutil.TestDAO) {
	t.Helper()
	dao := testutil.SetupTestTx(t)
	pub := setupTestPublisher(t)
	return NewAuthService(testAuthConfig, dao, pub), dao
}

// -----------------------------------------------------------------------------
// Session Helpers
// -----------------------------------------------------------------------------

// createStoredSession creates and stores a session in the database.
func createStoredSession(t *testing.T, authService *AuthService, user *db.User) (*Session, *testContext) {
	t.Helper()
	tc := newTestContext("GET", "/", nil)
	sess, err := authService.newSession(tc.Context, user)
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}
	if err := authService.storeSession(tc.Context, sess); err != nil {
		t.Fatalf("failed to store session: %v", err)
	}
	return sess, tc
}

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
