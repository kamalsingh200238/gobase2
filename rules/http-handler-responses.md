# HTTP Handler Response Rules

## Rule: Abstract Error Handling and Responses

Handlers **must not** return raw errors (e.g., `return err`). Instead, use dedicated response functions (e.g., in `internal/response/`) to handle UI states appropriately.

### Why?
- **HTMX Support:** Prevents breaking HTMX flows with JSON/default errors; enables specific headers (Retarget, Reswap) and partials (toasts).
- **Consistency:** Ensures correct behavior for both partial updates (HTMX) and full page loads (standard browser), while centralizing error logging.

### Implementation Pattern
Refer to `@internal/response/page-expired.go`:

1. **Detect Context:** Use `htmx.IsHTMX(c.Request())`.
2. **Handle HTMX:** Set HTMX headers (Retarget, Reswap) and render a lightweight component (e.g., Toast).
3. **Handle Standard:** Render a full HTML error page.
4. **Return:** Log errors internally and return `nil` upon successful response writing.

### Example

```go
func PageExpired(c echo.Context) error {
	if htmx.IsHTMX(c.Request()) {
		// 1. Set HTMX headers & Render Partial
		if err := htmx.NewResponse().Retarget("#toast-wrapper").Write(c.Response().Writer); err != nil {
			log.Err(err).Msg("htmx header error")
			return err
		}
		// Render toast...
		return nil
	}

	// 2. Render Full Page
	if err := Render(c, 419, pages.InternalServerErrorPage()); err != nil {
		log.Err(err).Msg("render error")
		return err
	}
	return nil
}
```
