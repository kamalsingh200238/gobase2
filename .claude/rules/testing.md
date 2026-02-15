# Testing Rules

## Rule: Transaction Isolation with Savepoints

Every test that touches the database MUST use `testutil.SetupTestTx(t)` for isolation.

### Why?
- Tests run in parallel safely -- each gets its own savepoint
- Zero data pollution -- automatic rollback via `t.Cleanup()`
- Nested `WithTransaction()` calls in business logic use savepoints, preserving real transactional behavior

### Pattern

```go
func TestSomething(t *testing.T) {
    dao := testutil.SetupTestTx(t)
    svc := NewMyService(dao)

    // ... test logic ...
    // No cleanup needed -- automatic rollback on t.Cleanup()
}
```

### Nested Transactions

The `TestDAO` uses savepoints for `WithTransaction()` calls inside the code under test. This means your business logic gets real transactional semantics (commit/rollback within the savepoint) while the outer test transaction ensures nothing persists.

```
Test Transaction (auto-rollback)
  └─ Savepoint sp1 (business logic transaction via WithTransaction)
       └─ Savepoint sp2 (nested transaction, if any)
```

---

## Rule: Use Factories for Test Data

Never create test data with raw SQL inserts or direct `Queries` calls in tests. Use the builder-pattern factories from `internal/testutil/factory.go`.

### Why?
- Schema changes require updating only the factory, not every test
- Sensible defaults mean tests only specify what they care about
- Consistent, readable test setup

### Pattern

```go
// Minimal -- uses all defaults
user := testutil.NewUserFactory(t, dao).Create()

// Override specific fields
user := testutil.NewUserFactory(t, dao).
    WithEmail("specific@example.com").
    WithPassword("Test123!@#").
    EmailVerified().
    Create()

// Session for a user
session := testutil.NewSessionFactory(t, dao).
    ForUser(user).
    Create()
```

### Factory Requirements
- All factories accept `testing.TB` and `db.TxRunner`
- All factories call `t.Helper()`
- All factories call `t.Fatal()` on error (no error returns)
- Default values must be valid and pass all validation/constraints

---

## Rule: No Database Mocks

Tests MUST use testcontainers with real PostgreSQL. Do not mock the database layer.

### Why?
- Catches real SQL errors, constraint violations, and type mismatches
- sqlc-generated code is already type-safe; mocking it adds zero value and hides real bugs
- The savepoint isolation pattern makes real DB tests fast (~1ms per test) and safe

### Exception
If a test is purely about business logic that does not touch the DB (e.g., token hashing, password validation), it does not need a database connection.

---

## Rule: Test Naming Convention

Tests follow `TestCategory_Scenario_Expected` format.

### Examples
```
TestLogin_ValidCredentials_CreatesSession
TestLogin_InvalidPassword_Returns401
TestRegister_DuplicateEmail_ReturnsError
TestRequirePermission_UserLacksPermission_Returns403
TestSessionMiddleware_ExpiredSession_RefreshesViaRememberToken
```

---

## Rule: No Testify

Use the Go standard library `testing` package. Use `testutil.Assert*` helpers for common assertions.

### Why?
- Fewer dependencies
- Explicit failure messages force better test documentation
- `t.Helper()` + `t.Fatalf()` give clear stack traces

### Pattern

```go
// Good
if got != want {
    t.Errorf("GetUser() email = %q, want %q", got, want)
}

// Good -- using helpers
testutil.AssertStatus(t, rec, http.StatusOK)
testutil.AssertCookieExists(t, rec, "session")

// Bad -- do not use
assert.Equal(t, want, got)
```

---

## Rule: Email Testing with MailCapture

Tests that trigger emails MUST use `testutil.MailCapture` instead of connecting to a real SMTP server or Redis queue.

### Why?
- Tests run without SMTP infrastructure
- Assertions verify email content, recipients, and subject
- No side effects (no actual emails sent)

### Pattern

```go
func TestRegister_SendsWelcomeEmail(t *testing.T) {
    dao := testutil.SetupTestTx(t)
    capture := testutil.NewMailCapture()
    svc := NewAuthService(dao, capture)

    // ... trigger registration ...

    testutil.AssertEmailSent(t, capture, "user@example.com", "Welcome")
    testutil.AssertEmailCount(t, capture, 1)
}
```

---

## Rule: Logging in Tests

Use `testing.TB` methods (`t.Log`, `t.Logf`, `t.Errorf`, `t.Fatalf`) for all diagnostic output in test code. Fall back to zerolog only when `testing.TB` is not available.

### Why?
- `t.Log` output is buffered per-test and only shown on failure or with `-v` -- keeps passing runs clean
- Output is associated with the specific test that produced it
- zerolog writes to stderr immediately on every run, creating noise unrelated to any specific test

### When to use `t.Log` / `t.Logf`
Any code that has access to `testing.TB` -- test functions, helpers, `TestDAO` methods, factories, cleanup funcs where `t` was captured.

```go
// Good -- uses t.Logf, shown only on failure or -v
t.Cleanup(func() {
    if err := tx.Rollback(ctx); err != nil {
        t.Logf("failed to rollback test transaction: %v", err)
    }
})
```

### When to use zerolog
Infrastructure code inside `sync.OnceValues` or other closures where no `testing.TB` is available (e.g., shared container startup, temp file cleanup).

```go
// Acceptable -- no t available in sync.OnceValues closure
var startContainer = sync.OnceValues(func() (*Pool, error) {
    // ...
    return name, func() {
        if err := os.Remove(name); err != nil {
            log.Error().Err(err).Str("file", name).Msg("failed to remove temp file")
        }
    }, nil
})
```

### Never use
- `fmt.Fprintf(os.Stderr, ...)` -- use zerolog instead for consistency
- `fmt.Println` / `log.Println` -- use zerolog or `t.Log`
