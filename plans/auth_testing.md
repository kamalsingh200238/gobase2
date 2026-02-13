# Auth Package Testing Plan

## Overview

### Philosophy
1. **One transaction per test** - Each test runs in a transaction that auto-rollbacks via `t.Cleanup()`
2. **Test business logic, not plumbing** - Focus on what the auth package *does*, not whether Postgres transactions work
3. **HTTP handler tests** - Use echo context helpers to test handlers end-to-end (status codes, cookies, redirects)
4. **Unit tests for internals** - Isolated tests for token generation, hashing, CSRF validation

### Test Infrastructure
- **Shared dev database** - Tests connect to the docker-compose Postgres (port 5433)
- **Transaction-per-test** via `testutil.SetupTestTx(t)` - each test runs in a transaction that auto-rollbacks
- **Savepoints** for nested `WithTransaction` calls inside the auth service
- **No Testcontainers** - Faster startup (~0.4s vs ~2.3s), simpler setup

### File Structure
```
internal/testutil/
└── db.go                  # Shared test database utilities

internal/auth/
├── auth.go
├── register.go
├── session.go
├── testhelpers_test.go    # Auth-specific test helpers
├── session_test.go        # NEW
├── csrf_test.go           # NEW
├── register_test.go       # NEW
├── remember_token_test.go # NEW
├── middleware_test.go     # NEW
└── utils_test.go          # NEW
```

### Deleted Files
- `infrastructure_test.go` - All tests removed. They only validate test plumbing (transaction isolation, savepoints), not business logic.

---

## Test Specifications

### 1. `session_test.go` - Session Lifecycle

| Test | Behavior |
|------|----------|
| `TestNewSession_GuestSession` | `newSession(c, nil)` → `UserID=nil`, CSRF populated, `ExpiresAt` in future |
| `TestNewSession_AuthenticatedSession` | `newSession(c, &user)` → `UserID` set, IP/UserAgent captured |
| `TestStoreSession_CreatesNew` | New session → persisted to `sessions` table, cookie set |
| `TestStoreSession_UpdatesExisting` | Store existing → `last_activity` updated, no duplicate row |
| `TestStoreSession_NilSession_ReturnsError` | `storeSession(c, nil)` → error |
| `TestStoreSession_EmptyID_ReturnsError` | Session with `ID=""` → error |
| `TestGetSession_FromContext` | Session already in `c.Get("session")` → returns without DB call |
| `TestGetSession_FromCookie_Valid` | Valid cookie → loads from DB, decodes payload |
| `TestGetSession_Expired_ReturnsError` | Session with past `expires_at` → `ErrSessionExpired` |
| `TestGetSession_NoCookie_ReturnsError` | No session cookie → error |
| `TestGetSession_InvalidSessionID_ReturnsError` | Cookie value not in DB → error |
| `TestRegenerateSession_CreatesNewDeletesOld` | Regenerate → new session stored, old deleted from DB |
| `TestRegenerateSession_PreventSessionFixation` | Old session ID can't be retrieved after regenerate |

### 2. `csrf_test.go` - CSRF Protection

| Test | Behavior |
|------|----------|
| `TestValidateCSRFToken_ValidHeader` | `X-CSRF-TOKEN` matches session CSRF → nil |
| `TestValidateCSRFToken_ValidFormField` | `_token` form field matches → nil |
| `TestValidateCSRFToken_HeaderTakesPrecedence` | Both set, header used |
| `TestValidateCSRFToken_MissingToken` | No token provided → error |
| `TestValidateCSRFToken_InvalidToken` | Token doesn't match → error |
| `TestRequiresCSRFCheck_StateChangingMethods` | POST, PUT, DELETE, PATCH → true |
| `TestRequiresCSRFCheck_SafeMethods` | GET, HEAD, OPTIONS, TRACE → false |
| `TestShouldIssueGuestSession_GET` | GET on `/dashboard` → true |
| `TestShouldIssueGuestSession_POST` | POST → false |
| `TestShouldIssueGuestSession_StaticPath` | GET `/static/app.js` → false |

### 3. `register_test.go` - Registration Handler

| Test | Behavior |
|------|----------|
| `TestShowRegisterPage_ReturnsOK` | GET `/register` → 200 |
| `TestRegister_Success_CreatesUser` | Valid form → user in DB |
| `TestRegister_Success_CreatesAuthenticatedSession` | → session with `UserID` set |
| `TestRegister_Success_SetsSessionCookie` | → `test_session` cookie present |
| `TestRegister_Success_WithRememberMe` | `remember_me=true` → remember token in DB, cookie set |
| `TestRegister_Success_WithoutRememberMe` | `remember_me=false` → no remember token |
| `TestRegister_Success_Redirects` | → 302 redirect (or HTMX redirect header) |
| `TestRegister_ValidationError_MissingFullName` | → 400 |
| `TestRegister_ValidationError_MissingEmail` | → 400 |
| `TestRegister_ValidationError_InvalidEmail` | `foo` (not email) → 400 |
| `TestRegister_ValidationError_ShortPassword` | `<8 chars` → 400 |
| `TestRegister_ValidationError_PasswordMismatch` | password ≠ confirm → 400 |
| `TestRegister_DuplicateEmail` | Existing email → 400, "Email is already taken" |
| `TestRegister_PasswordHashedCorrectly` | Stored `password_hash` is bcrypt, not plaintext |

### 4. `remember_token_test.go` - Remember Me Tokens

| Test | Behavior |
|------|----------|
| `TestIssueRememberToken_StoresHashedToken` | Raw token ≠ stored `token_hash` |
| `TestIssueRememberToken_SetsCookieCorrectly` | Cookie: HttpOnly, Secure, SameSite=Lax, correct name |
| `TestIssueRememberToken_TokenExpiry` | `expires_at` = now + `RememberDuration` |
| `TestRefreshSession_ValidToken_CreatesSession` | Valid remember cookie → new session created |
| `TestRefreshSession_ValidToken_RotatesToken` | Old token deleted, new one created |
| `TestRefreshSession_MaintainsOriginalExpiry` | Rotated token keeps original `expires_at` (hard timeout) |
| `TestRefreshSession_SetsNewRememberCookie` | New raw token sent in response cookie |
| `TestRefreshSession_InvalidToken_ClearsCookies` | Bad token → both session + remember cookies cleared |
| `TestRefreshSession_ExpiredToken_ClearsCookies` | Expired in DB → cookies cleared |
| `TestRefreshSession_NoCookie_ReturnsNil` | No remember cookie → nil (not error), no session |
| `TestClearAuthCookies_BothCleared` | Clears session + remember cookies with `MaxAge=-1` |

### 5. `middleware_test.go` - SessionMiddleware Integration

| Test | Behavior |
|------|----------|
| `TestMiddleware_ValidSession_PassesThrough` | Existing valid session → next handler called |
| `TestMiddleware_NoSession_GET_CreatesGuest` | GET without session → guest session created, stored |
| `TestMiddleware_NoSession_POST_ReturnsPageExpired` | POST without session → 419 response |
| `TestMiddleware_ExpiredSession_RememberToken_Refreshes` | Expired session + valid remember → new session |
| `TestMiddleware_ExpiredSession_NoRemember_POST_PageExpired` | Expired + no remember + POST → 419 |
| `TestMiddleware_StaticAsset_NoSessionIssued` | GET `/static/foo` → no session, `c.Get("session")=nil` |
| `TestMiddleware_CSRF_ValidToken_Passes` | POST + valid CSRF → next handler |
| `TestMiddleware_CSRF_InvalidToken_PageExpired` | POST + bad CSRF → 419 |
| `TestMiddleware_CSRF_GET_Skipped` | GET request → no CSRF check |
| `TestMiddleware_SessionStoredInContext` | After middleware, `c.Get("session")` is populated |

### 6. `utils_test.go` - Utility Functions

| Test | Behavior |
|------|----------|
| `TestGenerateRandomToken_ReturnsURLSafeBase64` | No `+`, `/`, or `=` chars |
| `TestGenerateRandomToken_CorrectLength` | 32 bytes → ~43 char string |
| `TestGenerateRandomToken_Unique` | 100 calls → 100 unique values |
| `TestHashToken_Deterministic` | Same input → same hash |
| `TestHashToken_DifferentForDifferentInputs` | Different input → different hash |
| `TestHashSessionIDForLog_Truncated` | Returns 12-char hex string |
| `TestSession_HashedID` | Returns truncated hash (safe for logs) |

---

## Implementation Notes

1. **No mocking templates** - Handler tests only assert status codes, redirects, and cookie presence
2. **Event publisher** - Pass `nil` for `eventPublisher` in most tests (or mock if needed for specific publish assertions)
3. **Test helpers stay** - `testhelpers_test.go` remains intact with all setup functions
4. **Naming convention** - `Test<Category>_<Scenario>_<Expected>` for clarity

---

## TxRunner Interface Approach Analysis

### Current Design

```go
// db/conn.go
type TxRunner interface {
    WithTransaction(ctx context.Context, fn func(qtx *Queries) error) error
}
```

The `AuthService` depends on `TxRunner` interface, not the concrete `*DAO`:

```go
type AuthService struct {
    authConfig     cfg.AuthConfig
    db             db.TxRunner  // Interface, not *DAO
    eventPublisher *event.Publisher
}
```

### Why This Design Works Well

| Benefit | Explanation |
|---------|-------------|
| **Test isolation** | `TestDAO` implements `TxRunner` using savepoints instead of real commits. Tests roll back automatically. |
| **No mocking library needed** | The interface is minimal (1 method). Easy to implement a test double manually. |
| **Production code unchanged** | `*DAO` implements `TxRunner` naturally; no special test builds required. |
| **Transaction semantics preserved** | Even in tests, the auth code calls `WithTransaction` and gets proper transactional behavior (via savepoints). |

### Potential Improvements

#### 1. Add Direct Query Access (Optional)

If you frequently need to run queries *outside* a transaction (reads), you could expand the interface:

```go
type TxRunner interface {
    WithTransaction(ctx context.Context, fn func(qtx *Queries) error) error
    Queries() *Queries  // For non-transactional reads
}
```

**Tradeoff**: Increases interface surface. Only add if you have a real need.

#### 2. Context-Aware Transactions

Some projects pass the transaction through context to avoid callback nesting:

```go
type TxRunner interface {
    BeginTx(ctx context.Context) (context.Context, func() error, func() error)
}
```

Usage: `ctx, commit, rollback := db.BeginTx(ctx)` then `defer rollback()`.

**Tradeoff**: More flexible but easier to forget cleanup. Your current callback pattern is safer.

#### 3. Separate Read/Write Interfaces (CQRS-lite)

```go
type Reader interface {
    Queries() *Queries
}
type Writer interface {
    WithTransaction(ctx context.Context, fn func(qtx *Queries) error) error
}
type DB interface {
    Reader
    Writer
}
```

**Tradeoff**: Useful if you have read replicas. Overkill for this project.

### Verdict

**Your current approach is solid.** The `TxRunner` interface is:
- Minimal (1 method)
- Testable (savepoint-based `TestDAO`)
- Idiomatic Go (interface segregation)

No changes recommended unless you encounter a specific limitation. The "callback with `*Queries`" pattern keeps transaction boundaries explicit and prevents forgotten commits/rollbacks.

---

## Running Tests

```bash
# Run all auth tests
go test -v ./internal/auth/...

# Run specific test file
go test -v ./internal/auth/ -run TestSession

# Run with race detection
go test -race -v ./internal/auth/...
```

Note: First run will be slow (~30s) due to Testcontainers pulling the Postgres image. Subsequent runs reuse the image.
