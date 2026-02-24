# Forgot Password + Password Reset

## Context

Phase 1.2 and 1.3 of the master plan. Nearly all scaffolding exists (DB table, sqlc queries, event publisher, worker handler, email template, UI pages). What's missing: handler functions, route registration, password reset page template, and `created_at` column on `password_reset_tokens`.

Rate limiting: max **5 forgot password requests per email per hour**. Done via DB count — no Redis, no new package. Just a sqlc query counting tokens created in the last hour for the given email.

---

## Step 1: Modify existing migration — add `created_at`

**File:** `db/migrations/00000000000001_initial_schema.sql`

Add `created_at timestamptz NOT NULL DEFAULT NOW()` to `password_reset_tokens` table.

---

## Step 2: Add new sqlc queries

**File:** `db/queries/session.sql` — add:
```sql
-- name: DeleteAllSessionsForUser :exec
DELETE FROM sessions WHERE user_id = $1;
```

**File:** `db/queries/user.sql` — add:
```sql
-- name: CountPasswordResetTokensSince :one
SELECT COUNT(*) FROM password_reset_tokens prt
JOIN users u ON u.id = prt.user_id
WHERE u.email = $1 AND prt.created_at > $2;
```

Then run `sqlc generate`.

---

## Step 3: Fix forgot password page template (missing CSRF)

**File:** `pkg/ui/pages/forgot-password-page.templ`

- Add `csrfToken string` param (matching `login-page.templ` pattern)
- Add `<input type="hidden" name="_token" value={ csrfToken }/>` inside `<form>`
- Fix title from "Login" to "Forgot Password"

---

## Step 4: Create password reset page template

**New file:** `pkg/ui/pages/password-reset-page.templ`

- Form with password + confirm password inputs
- Hidden `_token` (CSRF) + hidden `token` (reset token)
- `hx-post` to `AuthPasswordReset` with `?token=X` query param
- HTMX retarget/reswap for validation errors (same pattern as login/register)
- BaseLayout, centered card, logo, back-to-login link

---

## Step 5: Create forgot password handlers

**New file:** `internal/auth/forgot_password.go`

### `ShowForgotPasswordPage(c) error`
- Get session → render `ForgotPasswordPage` with CSRF token

### `ForgotPassword(c) error`
1. Bind + validate email
2. On validation error: HTMX retarget `#forgot-password-wrapper`, re-render page with errors
3. Normalize email to lowercase
4. **Rate limit check via DB**: `CountPasswordResetTokensSince(email, time.Now().Add(-1*time.Hour))`
   - If count >= 5, **still render success** (anti-enumeration, silent denial)
5. Lookup user by email — if not found, silently skip (anti-enumeration)
6. Generate raw token → `hashToken()` → store hash in DB with 15min expiry
7. Build full reset URL: `urlbuilder.New(routename.AuthPasswordResetPage).Query("token", rawToken).URL(c)`
8. Publish `UserForgotPasswordEvent` (worker sends email async)
9. Render `PasswordResetEmailSentConfirmation` (always, regardless of outcome)

**Token security:** Raw token in email link, SHA-256 hash in DB. DB compromise doesn't leak valid tokens.

---

## Step 6: Create password reset handlers

**New file:** `internal/auth/password_reset.go`

Add `ErrTokenExpired` sentinel to `internal/auth/auth.go`.

### `ShowPasswordResetPage(c) error`
1. Get `token` query param — if empty, render expired component
2. Hash token → `GetUserByPasswordResetToken` (checks expiry in SQL)
3. If not found/expired: render `PasswordResetTokenExpired`
4. If valid: render `PasswordResetPage` with CSRF token

### `ResetPassword(c) error`
1. Get `token` query param
2. Bind + validate password/confirm (gookit/validate + match check)
3. On validation error: HTMX retarget, re-render form with errors
4. `bcrypt.GenerateFromPassword` before transaction (avoids holding DB lock during bcrypt)
5. In transaction:
   - Hash token → `GetUserByPasswordResetToken` (re-validate)
   - `UpdateUserPassword`
   - `DeletePasswordResetToken`
   - `DeleteAllSessionsForUser`
   - `DeleteAllRememberTokensForUser`
6. Redirect to login page

---

## Step 7: Register routes

**File:** `internal/server/routes.go` — add to guest group:

```go
guestGroup.GET("/auth/forgot-password", authService.ShowForgotPasswordPage).Name = routename.AuthForgotPasswordPage
guestGroup.POST("/auth/forgot-password", authService.ForgotPassword).Name = routename.AuthForgotPassword
guestGroup.GET("/auth/password-reset", authService.ShowPasswordResetPage).Name = routename.AuthPasswordResetPage
guestGroup.POST("/auth/password-reset", authService.ResetPassword).Name = routename.AuthPasswordReset
```

---

## Step 8: Test helpers

**File:** `internal/auth/testhelpers_test.go`

Add `PasswordResetTokenFactory` (builder pattern, same as `RememberTokenFactory`):
- `ForUser(userID)`, `ExpiresAt(t)`, `Create() string` (returns raw token, stores hash)

---

## Step 9: Tests

**New file:** `internal/auth/forgot_password_test.go`
- `TestShowForgotPasswordPage_ReturnsOK`
- `TestForgotPassword_ValidationErrors`
- `TestForgotPassword_ValidEmail_ReturnsSuccessConfirmation`
- `TestForgotPassword_NonexistentEmail_ReturnsSuccessConfirmation`
- `TestForgotPassword_RateLimited_ReturnsSuccessConfirmation`

**New file:** `internal/auth/password_reset_test.go`
- `TestShowPasswordResetPage_ValidToken_ReturnsOK`
- `TestShowPasswordResetPage_MissingToken_ReturnsExpired`
- `TestShowPasswordResetPage_ExpiredToken_ReturnsExpired`
- `TestResetPassword_ValidToken_UpdatesPassword`
- `TestResetPassword_ValidToken_DeletesToken`
- `TestResetPassword_ValidToken_InvalidatesAllSessions`
- `TestResetPassword_ValidToken_InvalidatesAllRememberTokens`
- `TestResetPassword_ValidationErrors`
- `TestResetPassword_PasswordMismatch`
- `TestResetPassword_ExpiredToken_ReturnsExpired`
- `TestResetPassword_Success_RedirectsToLogin`

---

## Verification

1. `sqlc generate`
2. `make format`
3. `go build ./...`
4. `go test ./internal/auth/ -v`
5. `make test`

---

## Key files reference

| File | Role |
|---|---|
| `internal/auth/register.go` | Handler pattern to follow (bind, validate, session, transaction, event) |
| `internal/auth/testhelpers_test.go` | Factory pattern for PasswordResetTokenFactory |
| `pkg/ui/pages/login-page.templ:42` | CSRF hidden input pattern |
| `internal/url-builder/url-builder.go` | `New().Query().URL()` for building reset link |
| `db/queries/user.sql` | All password reset token queries (already exist) |
| `db/queries/remember_token.sql:19` | `DeleteAllRememberTokensForUser` (already exists) |
| `pkg/email/forgot-password-email.go` | Worker handler (already exists) |
| `pkg/ui/emails/passsword-reset-email.templ` | Email template (already exists) |
| `pkg/ui/components/password-reset-email-send-confirmation.templ` | Success callout (already exists) |
