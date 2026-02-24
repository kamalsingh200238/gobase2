package testutil

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/kamalsingh200238/gobase/db"
	"golang.org/x/crypto/bcrypt"
)

// UserFactory builds db.User records with sensible defaults.
// Uses the builder pattern so tests only specify the fields they care about.
type UserFactory struct {
	t        testing.TB
	dao      *TestDAO
	email    string
	password string
	fullName string
}

// NewUserFactory creates a factory with defaults: random email, "testpassword123", "Test User".
func NewUserFactory(t testing.TB, dao *TestDAO) *UserFactory {
	t.Helper()
	// TODO: Add maybe faker???
	return &UserFactory{
		t:        t,
		dao:      dao,
		email:    "",
		password: "testpassword123",
		fullName: "Test User",
	}
}

func (f *UserFactory) WithEmail(email string) *UserFactory {
	f.email = email
	return f
}

func (f *UserFactory) WithPassword(password string) *UserFactory {
	f.password = password
	return f
}

func (f *UserFactory) WithFullName(name string) *UserFactory {
	f.fullName = name
	return f
}

// Create inserts a user into the database and returns it. Fatals on any error.
func (f *UserFactory) Create() db.User {
	f.t.Helper()

	email := f.email
	if email == "" {
		id, err := uuid.NewV7()
		if err != nil {
			f.t.Fatalf("failed to generate UUID for email: %v", err)
		}
		email = "user-" + id.String() + "@test.com"
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(f.password), bcrypt.DefaultCost)
	if err != nil {
		f.t.Fatalf("failed to hash password: %v", err)
	}

	userID, err := uuid.NewV7()
	if err != nil {
		f.t.Fatalf("failed to generate user ID: %v", err)
	}

	var user db.User
	if err := f.dao.WithTransaction(context.Background(), func(ctx context.Context, qtx *db.Queries) error {
		var err error
		user, err = qtx.CreateUser(ctx, db.CreateUserParams{
			ID:           userID,
			FullName:     f.fullName,
			Email:        email,
			PasswordHash: string(hashedPassword),
		})
		return err
	}); err != nil {
		f.t.Fatalf("failed to create test user: %v", err)
	}

	return user
}
