package testutil

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// AssertStatus checks that the response recorder has the expected HTTP status code.
func AssertStatus(t testing.TB, rec *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if rec.Code != expected {
		t.Errorf("expected status %d, got %d", expected, rec.Code)
	}
}

// AssertCookieExists checks that a cookie with the given name exists in the response
// and returns it for further assertions. Fatals if not found.
func AssertCookieExists(t testing.TB, tc *TestContext, name string) *http.Cookie {
	t.Helper()
	cookie := tc.GetCookie(name)
	if cookie == nil {
		t.Fatalf("expected cookie %q to be set", name)
	}
	return cookie
}

// AssertCookieCleared checks that a cookie with the given name has been cleared
// (MaxAge == -1 and empty value).
func AssertCookieCleared(t testing.TB, tc *TestContext, name string) {
	t.Helper()
	cookie := tc.GetCookie(name)
	if cookie == nil {
		t.Fatalf("expected cookie %q to be set (for clearing)", name)
		return
	}
	if cookie.MaxAge != -1 {
		t.Errorf("expected cookie %q MaxAge to be -1, got %d", name, cookie.MaxAge)
	}
	if cookie.Value != "" {
		t.Errorf("expected cookie %q value to be empty, got %q", name, cookie.Value)
	}
}

// AssertRedirect checks that the response has a redirect status code (302 Found).
func AssertRedirect(t testing.TB, rec *httptest.ResponseRecorder, expectedStatus int) {
	t.Helper()
	if rec.Code != expectedStatus {
		t.Errorf("expected redirect status %d, got %d", expectedStatus, rec.Code)
	}
}

// AssertBodyContains checks that the response body contains the given substring.
func AssertBodyContains(t testing.TB, rec *httptest.ResponseRecorder, substring string) {
	t.Helper()
	body := rec.Body.String()
	if !strings.Contains(body, substring) {
		t.Errorf("expected body to contain %q, got %q", substring, body)
	}
}

// AssertBodyNotContains checks that the response body does NOT contain the given substring.
func AssertBodyNotContains(t testing.TB, rec *httptest.ResponseRecorder, substring string) {
	t.Helper()
	body := rec.Body.String()
	if strings.Contains(body, substring) {
		t.Errorf("expected body NOT to contain %q, but it does", substring)
	}
}
