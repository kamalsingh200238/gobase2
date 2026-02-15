package testutil

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/labstack/echo/v4"
)

// -----------------------------------------------------------------------------
// Echo Context Helpers
// -----------------------------------------------------------------------------

// TestContext wraps Echo context, recorder and Echo instance for testing HTTP handlers.
type TestContext struct {
	Context  echo.Context
	Recorder *httptest.ResponseRecorder
	Echo     *echo.Echo
}

// NewTestContext creates a new test context for HTTP handler testing.
func NewTestContext(method, path string, body io.Reader) *TestContext {
	e := echo.New()
	req := httptest.NewRequest(method, path, body)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	return &TestContext{Context: e.NewContext(req, rec), Recorder: rec, Echo: e}
}

// NewTestContextWithForm creates a new test context with form data.
func NewTestContextWithForm(method, path string, form url.Values) *TestContext {
	e := echo.New()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	return &TestContext{Context: e.NewContext(req, rec), Recorder: rec, Echo: e}
}

// AddCookie adds a cookie to the request.
func (tc *TestContext) AddCookie(c *http.Cookie) { tc.Context.Request().AddCookie(c) }

// SetCSRFHeader sets the X-CSRF-TOKEN header.
func (tc *TestContext) SetCSRFHeader(token string) {
	tc.Context.Request().Header.Set("X-CSRF-TOKEN", token)
}

// GetCookie retrieves a cookie from the response by name.
func (tc *TestContext) GetCookie(name string) *http.Cookie {
	var result *http.Cookie
	for _, c := range tc.Recorder.Result().Cookies() {
		if c.Name == name {
			result = c
		}
	}
	return result
}
