package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/labstack/echo/v4"
)

// IssueRememberToken generates and stores a new remember token for the user.
func (a *AuthService) IssueRememberToken(c echo.Context, userID uuid.UUID) error {
	rawToken, err := GenerateRandomToken()
	if err != nil {
		return fmt.Errorf("failed to generate random token: %w", err)
	}

	tokenHash := HashToken(rawToken)
	expiresAt := time.Now().Add(time.Duration(a.authConfig.RememberDuration) * time.Second)

	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		_, err := qtx.CreateRememberToken(c.Request().Context(), db.CreateRememberTokenParams{
			TokenHash: tokenHash,
			UserID:    userID,
			ExpiresAt: expiresAt,
		})
		if err != nil {
			return fmt.Errorf("failed to store remember token: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	c.SetCookie(&http.Cookie{
		Name:     a.authConfig.RememberCookieName,
		Value:    rawToken,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
	})

	return nil
}

// GenerateRandomToken creates a cryptographically secure random string (32 bytes / 64 hex chars).
func GenerateRandomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// HashToken returns the SHA256 hash of the input token.
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
