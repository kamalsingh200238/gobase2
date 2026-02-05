package auth

import (
	"strings"
	"testing"
)

// TestGenerateRandomToken_ReturnsURLSafeBase64 verifies that the generated token
// uses URL-safe base64 encoding (no +, /, or = characters).
func TestGenerateRandomToken_ReturnsURLSafeBase64(t *testing.T) {
	for range 100 {
		token, err := generateRandomToken(32)
		if err != nil {
			t.Fatalf("generateRandomToken returned error: %v", err)
		}

		if strings.Contains(token, "+") {
			t.Errorf("token should not contain '+': %s", token)
		}
		if strings.Contains(token, "/") {
			t.Errorf("token should not contain '/': %s", token)
		}
		if strings.Contains(token, "=") {
			t.Errorf("token should not contain '=': %s", token)
		}
	}
}

// TestGenerateRandomToken_CorrectLength verifies that 32 bytes of randomness
// produces an approximately 43-character base64 string.
func TestGenerateRandomToken_CorrectLength(t *testing.T) {
	// 32 bytes -> 43 chars in base64 (RawURLEncoding, no padding)
	// Formula: ceil(32 * 8 / 6) = ceil(42.67) = 43
	token, err := generateRandomToken(32)
	if err != nil {
		t.Fatalf("generateRandomToken returned error: %v", err)
	}

	expectedLen := 43
	if len(token) != expectedLen {
		t.Errorf("expected token length %d, got %d", expectedLen, len(token))
	}

	// Also test other sizes
	testCases := []struct {
		bytes       int
		expectedLen int
	}{
		{16, 22}, // ceil(16 * 8 / 6) = 22
		{24, 32}, // ceil(24 * 8 / 6) = 32
		{64, 86}, // ceil(64 * 8 / 6) = 86
	}

	for _, tc := range testCases {
		token, err := generateRandomToken(tc.bytes)
		if err != nil {
			t.Fatalf("generateRandomToken(%d) returned error: %v", tc.bytes, err)
		}
		if len(token) != tc.expectedLen {
			t.Errorf("generateRandomToken(%d): expected length %d, got %d", tc.bytes, tc.expectedLen, len(token))
		}
	}
}
