# GoBase Starter Kit -- Master Plan

A production-ready Go web application starter kit with auth, RBAC, queues, emails, monitoring, and more. Inspired by Laravel, built idiomatically in Go.

> **Legend:** `[x]` Done | `[-]` Partial | `[ ]` Not Started

---

## Current State Assessment

### What Is Built

| Area | Status | Notes |
|---|---|---|
| Session Management | Done | OWASP-compliant, server-side in Postgres, CSRF synchronizer token pattern, token rotation |
| Registration | Done | bcrypt, strong password validation, anti-enumeration, remember-me at signup |
| Login | Done | Session fixation protection, CSRF validation, session regeneration, intended URL redirect |
| Auth Guards | Done | RequireAuth (with intended URL), RequireGuest, route group protection |
| Remember Me | Done | SHA-256 hashed storage, token rotation on use, hard absolute expiry |
| CSRF Protection | Done | Constant-time comparison, header + form field support, auto guest sessions |
| Database Layer | Done | sqlc + pgxpool, `TxRunner` abstraction, savepoint-based test isolation |
| Queue Publisher | Done | Asynq-based event publisher, 2 event types (`user:registered`, `user:forgotPassword`) |
| Queue Worker | Done | Separate binary, consumes events, sends emails |
| Email Sending | Done | SMTP with TLS/non-TLS, templ-rendered HTML bodies |
| Email Components | Done | Full inline-styled component library (layout, button, panel, table, typography, lists) |
| Logout | Done | Handler, route, 4 tests covering session/cookie/token clearing + redirect |
| Update Password | Done | OWASP-compliant: re-auth with current password, bcrypt, invalidate other sessions, delete remember tokens, session regeneration |
| Auth Tests | Done | ~60 tests covering login, register, logout, session, CSRF, middleware, remember tokens, update password |
| Test Isolation | Done | Transaction-per-test with savepoint rollback via `testutil.TestDAO` |
| Test Factories | Done | UserFactory (testutil), SessionFactory + RememberTokenFactory (auth testhelpers) |
| Test Assertions | Done | AssertStatus, AssertCookieExists, AssertCookieCleared, AssertRedirect, AssertBodyContains, AssertBodyNotContains |
| Testcontainers | Done | Ephemeral Postgres 18 + Redis 8, auto-migrations, shared per test package |
| Frontend Stack | Done | Vite 7 + Tailwind v4 + HTMX 2 + Alpine.js + Web Awesome beta |
| Dev Infrastructure | Done | docker-compose (Postgres 18, Redis 8, Mailpit, dbmate), air live reload |
| Config Management | Done | `caarlos0/env` struct tags, `.env` file support, separate app/worker configs |
| Response Helpers | Done | HTMX-aware Render, Redirect, InternalServerError, PageExpired |
| URL Builder | Done | Type-safe URL construction from Echo named routes |
| Validation | Done | `gookit/validate` with custom password validator, `StopOnError=false` |
| Toast System | Done | 5 variants (primary, success, neutral, warning, danger), Alpine.js auto-dismiss |
| Graceful Shutdown | Done | Signal handling (SIGINT/SIGTERM), 5s timeout, resource cleanup |

### What Is Scaffolded But Incomplete

| Area | Status | What Exists | What's Missing |
|---|---|---|---|
| Forgot Password | Partial | DB table, sqlc queries, event type, publisher, worker handler, email template, UI pages | Go handler functions, route registration |
| Password Reset | Partial | Route names defined, UI components exist | Handler functions, route registration |
| Email Verification | Partial | `email_verified_at` DB column, event data has `EmailVerificationLink` field | Everything else (handler, route, token, email template) |
| Error Pages | Partial | 403, 500 pages exist as stubs | Proper styling, 404 page, 419 page. ForbiddenPage title bug ("Internal Server Error") |

### What Is Completely Missing

| Area | Impact |
|---|---|
| ~~Auth guard middleware (`RequireAuth`, `RequireGuest`)~~ | ~~All routes publicly accessible~~ (DONE — guards + route groups implemented) |
| Roles & Permissions (RBAC) | No authorization whatsoever |
| Rate Limiting | Vulnerable to brute-force on auth endpoints |
| Health Check Endpoints | Cannot deploy behind load balancers |
| Prometheus Metrics | Zero observability into request rates, errors, latencies |
| Request Logging Middleware | HTTP traffic is invisible |
| Request ID / Correlation ID | Cannot trace requests across logs |
| Security Headers | No HSTS, CSP, X-Frame-Options, etc. |
| Structured JSON Logging | Console-only, unsuitable for log aggregation |
| Error Tracking (Sentry) | Errors lost in stdout |
| pprof Endpoints | No production profiling capability |
| CI/CD Pipeline | No automated testing or deployment |
| Dockerfile | Cannot containerize for deployment |
| ~~Testcontainers~~ | ~~Tests require pre-running docker-compose~~ (DONE — testcontainers integrated) |
| Test coverage outside auth | Server, response, email, event packages untested |
| Queue monitoring | No asynqmon, no retry tuning, no dead-letter handling |
| Scheduled tasks | No periodic job runner (session cleanup, token pruning) |
| Multiple queue priorities | All tasks go to single default queue |
| Email templates beyond 2 | Only welcome + password reset |
| Email preview route | No way to visually test emails in browser |
| Database seeders | No dev data generation |
| Pagination | No cursor or offset pagination helpers |
| File storage | No upload/download abstraction |
| Authenticated layout | Only `BaseLayout` exists (no navbar/sidebar) |
| Dashboard page | Home page is a stub |
| Profile management | No profile update or account deletion |
| Dark mode | Single light theme only |
| OAuth / Social Login | No third-party auth |
| 2FA / MFA | No multi-factor authentication |
| Admin panel | No user management UI |

---

## Phase 0: Testing Foundation

> **Priority:** Critical -- every subsequent phase depends on this.
> **Goal:** Migrate to testcontainers-go so tests are self-contained. No docker-compose required for `make test`.

### 0.1 Testcontainers Setup

- [x] Add `github.com/testcontainers/testcontainers-go` and Postgres module to `go.mod`
- [x] Create `internal/testutil/postgress_container.go`:
  - [x] `startPostgresContainer` -- starts ephemeral Postgres 18 via testcontainers
  - [x] Run dbmate migrations automatically against the container
  - [x] Shared container per test package via `sync.OnceValues` (avoid per-test container overhead)
- [x] Create `internal/testutil/redis_container.go`:
  - [x] `startRedisContainer` -- ephemeral Redis 8 for queue tests
  - [x] `GetTestRedisAddr(t)` -- returns Redis host:port
  - [x] `SetupTestPublisher(t)` -- creates real event.Publisher connected to test Redis
  - [x] Shared per package via `sync.OnceValues`
- [x] Create `internal/testutil/echo_helpers.go`:
  - [x] `TestContext` struct wrapping Echo context, recorder, and Echo instance
  - [x] `NewTestContext`, `NewTestContextWithForm`, `AddCookie`, `SetCSRFHeader`, `GetCookie`

### 0.2 Update Test Isolation

- [x] Update `internal/testutil/db.go`:
  - [x] Replace hardcoded docker-compose connection string with testcontainer DSN
  - [x] Keep the savepoint-based `TestDAO` pattern (it's excellent)
  - [x] Ensure `SetupTestTx(t)` connects to testcontainer and returns `TestDAO` with auto-rollback
- [x] Verify nested `WithTransaction()` calls still use savepoints correctly

### 0.3 Test Factories

- [-] Create `internal/testutil/factory.go`:
  - [x] `UserFactory` -- builder pattern (in `internal/testutil/user_factory.go`):
    ```go
    user := testutil.NewUserFactory(t, dao).
        WithEmail("test@example.com").
        WithPassword("Test123!@#").
        WithFullName("Test User").
        EmailVerified().
        Create()
    ```
  - [x] `SessionFactory` -- create authenticated/guest sessions with sensible defaults (in `internal/auth/testhelpers_test.go`, uses unexported session helpers)
  - [x] `RememberTokenFactory` -- create remember tokens with raw+hashed pairs (in `internal/auth/testhelpers_test.go`, uses unexported token helpers)
  - [ ] `PasswordResetTokenFactory` -- create reset tokens
  - [x] All factories use `t.Helper()` and fail on error

### 0.4 Test Assertion Helpers

- [-] Create `internal/testutil/assertions.go`:
  - [x] `AssertStatus(t, recorder, expectedStatus)` -- check HTTP status code
  - [x] `AssertCookieExists(t, tc, cookieName)` -- check cookie presence
  - [x] `AssertCookieCleared(t, tc, cookieName)` -- check cookie cleared (named `AssertCookieCleared`)
  - [x] `AssertRedirect(t, recorder, expectedStatus)` -- check redirect status
  - [x] `AssertBodyContains(t, rec, substring)` -- check response body (named `AssertBodyContains`)
  - [x] `AssertBodyNotContains(t, rec, substring)` (named `AssertBodyNotContains`)
  - [ ] `AssertJSONPath(t, body, path, expected)` -- for JSON responses (future API use)

### 0.5 Email Test Helpers

- [ ] Create `internal/testutil/mail.go`:
  - [ ] `MailCapture` struct -- in-memory email recorder (implements a send interface)
  - [ ] `AssertEmailSent(t, capture, to, subject)` -- verify an email was sent
  - [ ] `AssertEmailCount(t, capture, n)` -- verify count
  - [ ] `AssertEmailBodyContains(t, capture, to, substring)` -- check email content
  - [ ] `NoEmailsSent(t, capture)` -- verify no emails sent

### 0.6 Migrate Existing Tests

- [x] Update all `internal/auth/*_test.go` to use testcontainer instead of docker-compose
- [x] Update `testhelpers_test.go` to use factory pattern (SessionFactory, RememberTokenFactory implemented in `testhelpers_test.go`)
- [x] Run all existing tests -- must pass with zero changes to test logic
- [x] Verify `make test` works without running `docker compose up` first

### 0.7 CI/CD Pipeline

- [ ] Create `.github/workflows/ci.yml`:
  - [ ] Trigger: push to main, pull requests
  - [ ] Jobs:
    - [ ] `lint`: Run `make format` and check for diff (formatting is enforced)
    - [ ] `test`: Run `make test` (testcontainers auto-start Postgres)
    - [ ] `build-go`: Run `make build` + `make worker.build`
    - [ ] `build-frontend`: Run `pnpm install && pnpm run build`
  - [ ] Use Go cache and pnpm cache for speed
- [ ] Add badge to README (if README exists)

---

## Phase 1: Complete Auth System

> **Priority:** Critical -- core auth features are half-built.
> **Goal:** Finish all auth flows. Protect routes. Add RequireAuth/RequireGuest middleware.
> **Depends on:** Phase 0 (testcontainers for testing new handlers)

### 1.1 Logout

- [x] Create `Logout` handler in `internal/auth/logout.go`:
  - [x] Accept `POST /auth/logout` only (state-changing)
  - [x] Delete current session from DB
  - [x] Delete remember token (hash cookie value, delete by token_hash)
  - [x] Call `ClearAuthCookies()`
  - [x] HTMX-aware redirect to login page
- [x] Register route in `internal/server/routes.go`
- [x] Tests: `TestLogout_Success_ClearsSession`, `TestLogout_Success_ClearsRememberToken`, `TestLogout_Success_ClearsCookies`, `TestLogout_Success_RedirectsToLogin`

### 1.2 Forgot Password Flow

- [ ] Create `ShowForgotPasswordPage` handler:
  - [ ] Renders `forgot-password-page.templ` with CSRF token
- [ ] Create `ForgotPassword` handler (POST):
  - [ ] Validate email format
  - [ ] Look up user by email (silent failure if not found -- anti-enumeration)
  - [ ] Generate password reset token (crypto random, SHA-256 hash stored)
  - [ ] Set expiry (15 minutes)
  - [ ] Publish `UserForgotPasswordEvent` with reset link
  - [ ] Always show "If an account exists, we sent a reset link" (regardless of email existence)
  - [ ] HTMX: swap confirmation component into `#forgot-password-message`
- [ ] Register routes: `GET /auth/forgot-password`, `POST /auth/forgot-password`
- [ ] Tests: valid email, invalid email (still succeeds silently), validation errors, rate limiting (Phase 5), HTMX response

### 1.3 Password Reset Flow

- [ ] Create `ShowPasswordResetPage` handler:
  - [ ] `GET /auth/password-reset?token=X`
  - [ ] Validate token exists and not expired
  - [ ] If expired: render `password-reset-token-expired.templ` (currently a stub -- implement it)
  - [ ] If valid: render password reset form with new password + confirm fields
- [ ] Create `ResetPassword` handler (POST):
  - [ ] Validate token, new password, confirm password
  - [ ] Update user's `password_hash`
  - [ ] Delete the used password reset token
  - [ ] Delete ALL sessions for this user (force re-login everywhere)
  - [ ] Delete ALL remember tokens for this user
  - [ ] Redirect to login with success flash message
- [ ] Implement `password-reset-token-expired.templ` properly (currently just text)
- [ ] Implement `password-reset-successfull.templ` properly (currently just text)
- [ ] Register routes: `GET /auth/password-reset`, `POST /auth/password-reset`
- [ ] Tests: valid reset, expired token, invalid token, password validation, session invalidation

### 1.4 Update Password (Authenticated)

- [x] Add `DeleteOtherSessionsForUser` SQL query to `db/queries/session.sql`
- [x] Create `UpdatePassword` handler in `internal/auth/update_password.go`:
  - [x] Requires authentication (user ID from session only -- prevents IDOR)
  - [x] Validate: current password (bcrypt verify), new password (min 8 + strong password rule), confirm password
  - [x] Hash new password outside transaction (avoid holding DB lock during bcrypt)
  - [x] Transaction: update `password_hash`, delete other sessions, delete all remember tokens, regenerate session ID
  - [x] HTMX: re-render dialog with errors (422) on failure, success toast (200) on success
- [x] Register route: `POST /auth/update-password` in auth-required group
- [x] Tests (8): valid update, wrong current password, weak new password (5 subtests), password mismatch, other sessions invalidated, remember tokens deleted, session regeneration, no session error

### 1.5 Email Verification

- [ ] Add sqlc query: `CreateEmailVerificationToken`, `GetUserByEmailVerificationToken`, `DeleteEmailVerificationToken`, `MarkEmailVerified`
  - [ ] Option A: Reuse `password_reset_tokens` table with a `type` column
  - [ ] Option B: New `email_verification_tokens` table (preferred for clarity)
- [ ] Create migration for email verification tokens table (if Option B)
- [ ] Create `EmailVerificationEmail` templ template in `pkg/ui/emails/`:
  - [ ] Uses email-components (Layout, Logo, H2, Paragraph, Button, SubCopy, Footer)
  - [ ] CTA: "Verify Email Address" button linking to verification URL
  - [ ] SubCopy: fallback link text
- [ ] Create `SendEmailVerificationEmail` asynq handler in `pkg/email/`
- [ ] Add event type `UserEmailVerification` in `pkg/event/types.go`
- [ ] Add `PublishEmailVerification` publisher method
- [ ] Register worker handler in `cmd/worker/main.go`
- [ ] Create `VerifyEmail` handler:
  - [ ] `GET /auth/verify-email?token=X`
  - [ ] Validate token, mark `email_verified_at = NOW()`
  - [ ] Delete token
  - [ ] Redirect to dashboard with success toast
- [ ] Create `ResendVerificationEmail` handler:
  - [ ] `POST /auth/resend-verification`
  - [ ] Requires authentication
  - [ ] Generate new token, publish event
  - [ ] Throttle: max 1 per 60 seconds
- [ ] Update register handler: generate verification token, include link in `UserRegisteredEvent`
- [ ] Register routes: `GET /auth/verify-email`, `POST /auth/resend-verification`
- [ ] Tests: verification success, expired token, already verified, resend throttling

### 1.6 Auth Guard Middleware

- [x] Create `RequireAuth` middleware in `internal/auth/guards.go`:
  - [x] Check `session.UserID != nil`
  - [x] If not authenticated:
    - [x] Store intended URL in session payload (`IntendedURL` field)
    - [x] 302 redirect to login
  - [x] If authenticated: call `next(c)`
  - [x] Handle nil session (no session at all)
- [x] Create `RequireGuest` middleware:
  - [x] Check `session.UserID == nil`
  - [x] If authenticated: redirect to home/dashboard
  - [x] If guest: call `next(c)`
  - [x] Handle nil session (treated as guest)
- [ ] Create `RequireVerifiedEmail` middleware:
  - [ ] Check `user.EmailVerifiedAt != nil`
  - [ ] If not verified: redirect to "please verify your email" page
- [x] Implement post-login redirect:
  - [x] After successful login, check `session.Payload.IntendedURL`
  - [x] Validate with `isValidIntendedURL` (prevents open redirect)
  - [x] If valid: redirect there
  - [x] If absent/invalid: redirect to home/dashboard
- [x] Tests: RequireAuth (authenticated, guest, nil session, intended URL persistence), RequireGuest (guest, authenticated, nil session), intended URL redirect after login, external URL rejection, isValidIntendedURL

### 1.7 Route Protection

- [x] Update `internal/server/routes.go`:
  - [x] Guest-only routes (RequireGuest group): `/auth/login`, `/auth/register`
  - [x] Auth-required routes (RequireAuth group): `/` (home/dashboard), `/auth/logout`
  - [ ] Add remaining guest routes when implemented: `/auth/forgot-password`, `/auth/password-reset`
  - [x] Add `/auth/update-password` to auth-required group
  - [ ] Add remaining auth routes when implemented: `/auth/resend-verification`
  - [ ] Public routes: `/healthz`, `/readyz`, `/static/*`
- [ ] Verify HTMX flows still work correctly with middleware (test 401/302 handling)

---

## Phase 2: Permissions & RBAC

> **Priority:** High -- needed for any multi-user application.
> **Goal:** Full RBAC with multi-role assignment, per-user permission grants and revocations.
> **Depends on:** Phase 1 (auth guards, authenticated sessions)

### 2.1 Database Schema

- [ ] Create migration `XXXXXX_add_rbac_tables.sql`:
  ```sql
  -- Roles (e.g., admin, editor, viewer)
  CREATE TABLE roles (
      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      name TEXT NOT NULL UNIQUE,          -- 'admin', 'editor'
      display_name TEXT NOT NULL,         -- 'Administrator', 'Editor'
      description TEXT,
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );

  -- Permissions (e.g., users.create, posts.delete)
  CREATE TABLE permissions (
      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      name TEXT NOT NULL UNIQUE,          -- 'users.create'
      display_name TEXT NOT NULL,         -- 'Create Users'
      group_name TEXT NOT NULL,           -- 'Users' (for UI grouping)
      description TEXT,
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );

  -- Many-to-many: which permissions each role has
  CREATE TABLE role_permissions (
      role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
      permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
      PRIMARY KEY (role_id, permission_id)
  );

  -- Many-to-many: which roles each user has
  CREATE TABLE user_roles (
      user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
      role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
      assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      PRIMARY KEY (user_id, role_id)
  );

  -- Per-user permission overrides (grant or revoke specific permissions)
  CREATE TABLE user_permissions (
      user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
      permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
      granted BOOLEAN NOT NULL,           -- true = extra grant, false = revocation
      assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      PRIMARY KEY (user_id, permission_id)
  );
  ```
- [ ] Run migration via dbmate

### 2.2 SQL Queries (sqlc)

- [ ] Create `db/queries/role.sql`:
  - [ ] `CreateRole` (:one)
  - [ ] `GetRoleByID` (:one)
  - [ ] `GetRoleByName` (:one)
  - [ ] `ListRoles` (:many)
  - [ ] `UpdateRole` (:one)
  - [ ] `DeleteRole` (:exec)
- [ ] Create `db/queries/permission.sql`:
  - [ ] `CreatePermission` (:one)
  - [ ] `GetPermissionByID` (:one)
  - [ ] `GetPermissionByName` (:one)
  - [ ] `ListPermissions` (:many)
  - [ ] `ListPermissionsByGroup` (:many)
  - [ ] `DeletePermission` (:exec)
- [ ] Create `db/queries/role_permission.sql`:
  - [ ] `AssignPermissionToRole` (:exec)
  - [ ] `RemovePermissionFromRole` (:exec)
  - [ ] `GetPermissionsForRole` (:many)
- [ ] Create `db/queries/user_role.sql`:
  - [ ] `AssignRoleToUser` (:exec)
  - [ ] `RemoveRoleFromUser` (:exec)
  - [ ] `GetRolesForUser` (:many)
  - [ ] `GetUsersWithRole` (:many)
- [ ] Create `db/queries/user_permission.sql`:
  - [ ] `SetUserPermissionOverride` (:exec) -- upsert: grant or revoke
  - [ ] `RemoveUserPermissionOverride` (:exec) -- delete the override row
  - [ ] `GetUserPermissionOverrides` (:many)
- [ ] Create `db/queries/effective_permissions.sql`:
  - [ ] `GetEffectivePermissions` (:many) -- returns final permission list:
    ```sql
    -- All permissions from user's roles
    -- UNION permissions explicitly granted to user
    -- EXCEPT permissions explicitly revoked from user
    SELECT DISTINCT p.name
    FROM permissions p
    JOIN role_permissions rp ON rp.permission_id = p.id
    JOIN user_roles ur ON ur.role_id = rp.role_id
    WHERE ur.user_id = $1
      AND p.name NOT IN (
          SELECT p2.name FROM permissions p2
          JOIN user_permissions up ON up.permission_id = p2.id
          WHERE up.user_id = $1 AND up.granted = false
      )
    UNION
    SELECT p3.name
    FROM permissions p3
    JOIN user_permissions up2 ON up2.permission_id = p3.id
    WHERE up2.user_id = $1 AND up2.granted = true;
    ```
- [ ] Run `sqlc generate`

### 2.3 Authorization Service

- [ ] Create `internal/authz/authz.go`:
  - [ ] `AuthzService` struct (holds `db.TxRunner`)
  - [ ] `AssignRoleToUser(ctx, userID, roleName)` -- assign a role
  - [ ] `RemoveRoleFromUser(ctx, userID, roleName)` -- remove a role
  - [ ] `GrantPermission(ctx, userID, permissionName)` -- per-user grant
  - [ ] `RevokePermission(ctx, userID, permissionName)` -- per-user revocation
  - [ ] `RemovePermissionOverride(ctx, userID, permissionName)` -- remove override (revert to role default)
  - [ ] `GetUserRoles(ctx, userID)` -- list roles
  - [ ] `GetEffectivePermissions(ctx, userID)` -- resolved permission list
  - [ ] `HasPermission(ctx, userID, permissionName)` -- bool check
  - [ ] `HasRole(ctx, userID, roleName)` -- bool check

### 2.4 Session Permission Cache

- [ ] Extend session payload to include `Permissions []string` and `Roles []string`
- [ ] On login: load effective permissions and roles into session payload
- [ ] On role/permission change: provide `InvalidateUserSessions(userID)` to force re-auth or session refresh
- [ ] Add `PermissionsFromContext(ctx)` helper -- reads permissions from session (no DB call per request)
- [ ] Add `HasPermissionFromContext(ctx, permName)` helper -- checks session cache

### 2.5 Authorization Middleware

- [ ] Create `RequirePermission(permissionName string)` middleware:
  - [ ] Reads permissions from session payload (cached)
  - [ ] If permission not found: return 403 (HTMX: toast, Standard: ForbiddenPage)
  - [ ] Uses `response.Forbidden(c)` helper (new response helper)
- [ ] Create `RequireRole(roleName string)` middleware:
  - [ ] Reads roles from session payload
  - [ ] If role not found: return 403
- [ ] Create `RequireAnyPermission(perms ...string)` middleware -- user needs at least one
- [ ] Create `RequireAllPermissions(perms ...string)` middleware -- user needs all
- [ ] Add `response.Forbidden(c)` to `internal/response/`:
  - [ ] HTMX: retarget to `#toast-wrapper`, render "Access denied" toast
  - [ ] Standard: render ForbiddenPage (with fixed title)

### 2.6 Templ Helpers

- [ ] Create helpers accessible from templ templates:
  - [ ] `HasPermission(ctx, "permission.name") bool`
  - [ ] `HasRole(ctx, "role_name") bool`
  - [ ] Usage in templates: conditionally show/hide UI elements (edit buttons, admin links, etc.)

### 2.7 Default Seed Data

- [ ] Create `cmd/seed/main.go`:
  - [ ] Default roles: `super_admin`, `admin`, `user`
  - [ ] Default permissions (grouped):
    - Users: `users.view`, `users.create`, `users.update`, `users.delete`, `users.manage_roles`
    - Roles: `roles.view`, `roles.create`, `roles.update`, `roles.delete`
    - Permissions: `permissions.view`, `permissions.assign`
    - (Add more groups as features grow)
  - [ ] Assign all permissions to `super_admin`
  - [ ] Assign user-management permissions to `admin`
  - [ ] Assign basic read permissions to `user`
  - [ ] Create a default admin user (email/password from env vars)
  - [ ] Idempotent: skip if already seeded (check by name)
- [ ] Add `make seed` target to Makefile

### 2.8 Tests

- [ ] `TestAssignRoleToUser` -- role assignment and retrieval
- [ ] `TestRemoveRoleFromUser` -- role removal
- [ ] `TestGrantPermission_PerUser` -- extra permission beyond roles
- [ ] `TestRevokePermission_PerUser` -- revoke a specific role permission for one user
- [ ] `TestRemovePermissionOverride` -- revert to role default
- [ ] `TestGetEffectivePermissions` -- resolves roles + grants - revocations correctly
- [ ] `TestGetEffectivePermissions_MultipleRoles` -- user with 2+ roles, permissions merged
- [ ] `TestGetEffectivePermissions_RevokeOverridesRole` -- role has perm, user revocation removes it
- [ ] `TestGetEffectivePermissions_GrantAddsToRole` -- user gets extra perm not in any role
- [ ] `TestHasPermission` -- true/false checks
- [ ] `TestRequirePermissionMiddleware_Allowed` -- user with permission passes through
- [ ] `TestRequirePermissionMiddleware_Denied` -- user without permission gets 403
- [ ] `TestRequireRoleMiddleware_Allowed`
- [ ] `TestRequireRoleMiddleware_Denied`
- [ ] `TestSessionPermissionCache` -- permissions loaded from session, not DB

---

## Phase 3: Observability Stack

> **Priority:** High -- zero visibility into production behavior currently.
> **Goal:** Health checks, metrics, structured logging, request tracing, error tracking.
> **Depends on:** None (can be done in parallel with Phase 1/2)

### 3.1 Health Check Endpoints

- [ ] Create `internal/server/health.go`:
  - [ ] `GET /healthz` -- liveness probe. Always returns `200 {"status": "ok"}`. No dependency checks.
  - [ ] `GET /readyz` -- readiness probe. Checks:
    - [ ] Database: `SELECT 1` ping via pgxpool
    - [ ] Redis: `PING` via go-redis
    - [ ] Returns `200` if all healthy, `503` with details if any fail
- [ ] Register routes (no auth required, no session middleware)
- [ ] Tests: healthy, DB down, Redis down

### 3.2 Request ID Middleware

- [ ] Create request ID middleware:
  - [ ] Check for incoming `X-Request-ID` header (from load balancer)
  - [ ] If absent: generate UUID v4
  - [ ] Store in `echo.Context` and `context.Context`
  - [ ] Set `X-Request-ID` response header
  - [ ] Make available to zerolog via context (`log.Ctx(ctx)`)
- [ ] Register as first middleware (before everything else)

### 3.3 Request Logging Middleware

- [ ] Create zerolog-based request logger middleware:
  - [ ] Log on response completion (not request start)
  - [ ] Fields: `method`, `path`, `status`, `duration_ms`, `request_id`, `user_id` (if authenticated), `ip`, `user_agent`, `bytes_written`
  - [ ] Skip logging for `/healthz`, `/readyz`, `/static/*` (configurable)
  - [ ] Log level: `Info` for 2xx/3xx, `Warn` for 4xx, `Error` for 5xx
- [ ] Register after request ID middleware

### 3.4 Structured Logging

- [ ] Update `pkg/logger/logger.go`:
  - [ ] `APP_ENV=production`: JSON output to stdout (machine-parseable for log aggregation)
  - [ ] `APP_ENV=development`: Console writer with colors (current behavior)
  - [ ] `LOG_LEVEL` env var: configure minimum log level (debug/info/warn/error)
- [ ] Add `LOG_LEVEL` to `internal/cfg/config.go` and `.env.example`
- [ ] Update all existing log calls to use contextual logger where request context is available

### 3.5 Security Headers Middleware

- [ ] Create security headers middleware:
  - [ ] `X-Frame-Options: DENY`
  - [ ] `X-Content-Type-Options: nosniff`
  - [ ] `Referrer-Policy: strict-origin-when-cross-origin`
  - [ ] `X-XSS-Protection: 0` (modern browsers, CSP preferred)
  - [ ] `Content-Security-Policy`: configurable via env var, sensible default
  - [ ] `Strict-Transport-Security: max-age=31536000; includeSubDomains` (production only)
  - [ ] `Permissions-Policy: camera=(), microphone=(), geolocation=()`
- [ ] Register after recovery middleware, before session middleware

### 3.6 Prometheus Metrics

- [ ] Add `github.com/prometheus/client_golang` to `go.mod`
- [ ] Create `internal/metrics/metrics.go`:
  - [ ] `http_requests_total` (counter) -- labels: method, path, status
  - [ ] `http_request_duration_seconds` (histogram) -- labels: method, path
  - [ ] `http_requests_in_flight` (gauge)
  - [ ] `db_pool_total_conns` (gauge) -- from pgxpool.Stat()
  - [ ] `db_pool_idle_conns` (gauge)
  - [ ] `db_pool_acquired_conns` (gauge)
  - [ ] `asynq_tasks_processed_total` (counter) -- labels: task_type, status (success/failure)
  - [ ] `asynq_tasks_in_queue` (gauge) -- labels: queue_name
- [ ] Create metrics middleware for Echo (increment counters, observe duration)
- [ ] Expose `GET /metrics` endpoint (no auth, separate from main middleware chain)
- [ ] Add periodic DB pool stats collector (background goroutine, every 15s)

### 3.7 pprof Endpoints

- [ ] Conditionally register `net/http/pprof` handlers in development:
  - [ ] `GET /debug/pprof/`
  - [ ] `GET /debug/pprof/profile`
  - [ ] `GET /debug/pprof/heap`
  - [ ] `GET /debug/pprof/goroutine`
  - [ ] Only when `APP_ENV=development`

### 3.8 Error Tracking (Sentry)

- [ ] Add `github.com/getsentry/sentry-go` and Echo integration to `go.mod`
- [ ] Initialize Sentry in `cmd/app/main.go` and `cmd/worker/main.go`:
  - [ ] Only if `SENTRY_DSN` env var is set (optional)
  - [ ] Configure: environment, release version, sample rate
  - [ ] `defer sentry.Flush(2 * time.Second)` before shutdown
- [ ] Add Sentry middleware to Echo (captures panics and errors)
- [ ] Add Sentry to worker error handler (captures failed task errors)
- [ ] Add `SENTRY_DSN` to `.env.example`

### 3.9 Monitoring Infrastructure (docker-compose)

- [ ] Add Prometheus service to `docker-compose.yaml`:
  - [ ] Scrapes `/metrics` from the app server
  - [ ] `prometheus.yml` config file in `deploy/prometheus/`
- [ ] Add Grafana service:
  - [ ] Pre-configured datasource (Prometheus)
  - [ ] Dashboard JSON in `deploy/grafana/dashboards/`
  - [ ] Dashboard: request rate, error rate, latency percentiles, DB pool stats, queue depth
- [ ] Add asynqmon service:
  - [ ] Web UI at `localhost:8080` for queue monitoring
  - [ ] Connected to Redis

---

## Phase 4: Queue & Email System

> **Priority:** High -- production queue hardening and comprehensive email templates.
> **Goal:** Production-grade queue config, monitoring, scheduled tasks, and a full email template library.
> **Depends on:** Phase 3 (metrics for queue monitoring)

### 4.1 Queue Configuration

- [ ] Update `cmd/worker/main.go`:
  - [ ] Named queues with priorities:
    ```go
    asynq.Config{
        Queues: map[string]int{
            "critical": 6,  // email verification, password reset
            "default":  3,  // welcome emails, notifications
            "low":      1,  // analytics, cleanup jobs
        },
    }
    ```
  - [ ] `RetryDelayFunc`: exponential backoff (`min(retry^4, 3600) seconds`)
  - [ ] `ErrorHandler`: log failures with zerolog + increment Prometheus counter
  - [ ] `IsFailure`: configure which errors are retryable vs permanent
- [ ] Update event publisher to accept queue option:
  - [ ] `publish()` accepts `asynq.Option` variadic (queue name, max retry, etc.)
  - [ ] Critical events (password reset): `asynq.Queue("critical"), asynq.MaxRetry(5)`
  - [ ] Default events (welcome email): `asynq.Queue("default"), asynq.MaxRetry(3)`

### 4.2 Scheduled Tasks

- [ ] Add `asynq.Scheduler` to worker:
  - [ ] `@every 1h`: Clean up expired sessions (`DELETE FROM sessions WHERE expires_at < NOW()`)
  - [ ] `@every 1h`: Clean up expired password reset tokens
  - [ ] `@every 1h`: Clean up expired remember tokens
  - [ ] `@every 24h`: Clean up expired email verification tokens
- [ ] Create handler functions for each cleanup task
- [ ] Add sqlc queries: `DeleteExpiredSessions`, `DeleteExpiredPasswordResetTokens`, `DeleteExpiredRememberTokens`

### 4.3 Graceful Worker Shutdown

- [ ] Add signal handling to `cmd/worker/main.go`:
  - [ ] Listen for `SIGINT`, `SIGTERM` (matching app server pattern)
  - [ ] Call `asynqServer.Shutdown()` for graceful task completion
  - [ ] Log shutdown events
  - [ ] Close scheduler if running

### 4.4 Email Templates

All templates use the existing `pkg/ui/email-components/` library for consistent styling.

- [ ] `pkg/ui/emails/email-verification-email.templ`:
  - [ ] Props: `userName`, `verificationLink`
  - [ ] Content: greeting, explanation, "Verify Email" CTA button (primary), SubCopy with fallback link
  - [ ] Footer with app name

- [ ] `pkg/ui/emails/password-changed-email.templ`:
  - [ ] Props: `userName`, `changedAt`
  - [ ] Content: security notification, "if this wasn't you, reset your password immediately"
  - [ ] Warning panel with support contact info
  - [ ] No CTA button (informational only)

- [ ] `pkg/ui/emails/account-locked-email.templ`:
  - [ ] Props: `userName`, `lockedUntil`, `unlockLink`
  - [ ] Content: security alert, reason (too many failed attempts), unlock instructions
  - [ ] Error panel with lockout details
  - [ ] "Unlock Account" CTA button

- [ ] `pkg/ui/emails/login-new-device-email.templ`:
  - [ ] Props: `userName`, `deviceInfo`, `ipAddress`, `loginTime`, `secureAccountLink`
  - [ ] Content: "New login detected" heading, device/location info in a table
  - [ ] Warning panel: "If this wasn't you..."
  - [ ] "Secure Your Account" CTA button (error variant)

- [ ] `pkg/ui/emails/account-deletion-email.templ`:
  - [ ] Props: `userName`, `deletionDate`, `cancelLink`
  - [ ] Content: confirmation of deletion request, grace period info
  - [ ] Warning panel with deletion date
  - [ ] "Cancel Deletion" CTA button (error variant)

- [ ] `pkg/ui/emails/team-invitation-email.templ`:
  - [ ] Props: `inviterName`, `teamName`, `inviteLink`
  - [ ] Content: "You've been invited to join [team]" heading
  - [ ] "Accept Invitation" CTA button (primary)
  - [ ] SubCopy with fallback link

- [ ] `pkg/ui/emails/invoice-email.templ`:
  - [ ] Props: `userName`, `invoiceNumber`, `items []InvoiceItem`, `total`, `downloadLink`
  - [ ] Content: invoice details in a table (using email table components)
  - [ ] "Download Invoice" CTA button (primary)
  - [ ] Footer with payment terms

### 4.5 Email Asynq Handlers

- [ ] Create handler for each new email template in `pkg/email/`
- [ ] Define event types in `pkg/event/types.go` for each
- [ ] Register all handlers in `cmd/worker/main.go`
- [ ] Each handler: unmarshal event data, call `sendEmail()` with the templ component

### 4.6 Email Preview Route (Dev Only)

- [ ] Create `GET /dev/emails/:template` route (only in development):
  - [ ] Renders email templates with sample/fixture data in the browser
  - [ ] Templates: `welcome`, `password-reset`, `email-verification`, `password-changed`, `account-locked`, `login-new-device`, `account-deletion`, `team-invitation`, `invoice`
  - [ ] No layout wrapper (raw email HTML for accurate preview)
  - [ ] List page: `GET /dev/emails` shows links to all templates
- [ ] Protected by `APP_ENV=development` check

### 4.7 Tests

- [ ] Email rendering tests: each template renders without error
- [ ] Queue handler tests: event deserialization, email service called with correct args
- [ ] Scheduled task tests: cleanup queries delete correct rows
- [ ] Use `testutil.MailCapture` for email assertion tests

---

## Phase 5: Rate Limiting & Security Hardening

> **Priority:** Medium -- important for production but not blocking.
> **Goal:** Protect auth endpoints from brute-force, add account lockout, detect new device logins.
> **Depends on:** Phase 1 (auth system), Phase 3 (metrics), Phase 4 (security email templates)

### 5.1 Rate Limiter Core

- [ ] Create `internal/ratelimit/` package:
  - [ ] Redis-based sliding window rate limiter
  - [ ] `RateLimiter` struct wrapping `go-redis`
  - [ ] `Allow(key string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, err error)`
  - [ ] Uses Redis `MULTI`/`EXEC` or Lua script for atomicity
- [ ] Create `RateLimitMiddleware(limiter, keyFunc, limit, window)` Echo middleware:
  - [ ] Returns `429 Too Many Requests` with `Retry-After` header
  - [ ] HTMX: render toast with "Too many attempts" message
  - [ ] Standard: render rate limit error page

### 5.2 Auth Endpoint Throttling

- [ ] Login: 5 attempts per email per 15 minutes
  - [ ] Key: `login:{email}`
  - [ ] On failure: increment counter
  - [ ] On success: reset counter
- [ ] Registration: 3 per IP per hour
  - [ ] Key: `register:{ip}`
- [ ] Forgot password: 3 per email per hour
  - [ ] Key: `forgot_password:{email}`
- [ ] Email verification resend: 1 per user per 60 seconds
  - [ ] Key: `resend_verification:{user_id}`

### 5.3 Account Lockout

- [ ] Create migration: `login_attempts` table
  ```sql
  CREATE TABLE login_attempts (
      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      email TEXT NOT NULL,
      ip_address TEXT NOT NULL,
      user_agent TEXT,
      attempted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      successful BOOLEAN NOT NULL DEFAULT false
  );
  CREATE INDEX idx_login_attempts_email ON login_attempts(email, attempted_at);
  ```
- [ ] Track login attempts in `Login` handler
- [ ] Lock account after 10 consecutive failed attempts:
  - [ ] Add `locked_until` column to `users` table (nullable `TIMESTAMPTZ`)
  - [ ] Set `locked_until = NOW() + 30 minutes`
  - [ ] Send `AccountLockedEmail`
  - [ ] Login handler checks `locked_until` before password verification
- [ ] Unlock: automatic after `locked_until` passes, or via email link
- [ ] sqlc queries: `RecordLoginAttempt`, `GetRecentFailedAttempts`, `LockUser`, `UnlockUser`

### 5.4 New Device Detection

- [ ] Create migration: `known_devices` table
  ```sql
  CREATE TABLE known_devices (
      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
      user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
      device_hash TEXT NOT NULL,  -- SHA-256 of user_agent
      ip_address TEXT,
      first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
      UNIQUE(user_id, device_hash)
  );
  ```
- [ ] On successful login:
  - [ ] Hash user agent, check against `known_devices`
  - [ ] If new: insert device, publish `LoginFromNewDeviceEvent`, send email
  - [ ] If known: update `last_seen_at`
- [ ] sqlc queries: `UpsertKnownDevice`, `GetKnownDevice`, `ListUserDevices`

### 5.5 Global Rate Limit

- [ ] Apply global rate limit middleware to all routes:
  - [ ] Authenticated: 120 requests per minute per user ID
  - [ ] Guest: 60 requests per minute per IP
  - [ ] Exclude: `/healthz`, `/readyz`, `/metrics`, `/static/*`

### 5.6 Tests

- [ ] Rate limiter unit tests: allow/deny, window expiry, counter reset
- [ ] Login throttling integration tests
- [ ] Account lockout tests: lock after N failures, auto-unlock after duration
- [ ] New device detection tests
- [ ] Rate limit middleware tests: 429 response, Retry-After header

---

## Phase 6: Application Infrastructure

> **Priority:** Medium -- developer experience and deployment readiness.
> **Goal:** Seeders, pagination, file storage, Dockerfiles, soft deletes.
> **Depends on:** Phase 2 (seeder needs roles/permissions), Phase 3 (Dockerfile needs health checks)

### 6.1 Database Seeders

- [ ] Implement `cmd/seed/main.go` (started in Phase 2.7):
  - [ ] `--fresh` flag: truncate all tables before seeding
  - [ ] `--only=roles,users` flag: seed specific categories
  - [ ] Seed categories:
    - [ ] Roles and permissions (from Phase 2.7)
    - [ ] Admin user (email/password from `SEED_ADMIN_EMAIL` / `SEED_ADMIN_PASSWORD` env vars)
    - [ ] Sample users (10 users with random data for development)
  - [ ] Idempotent by default (skip existing)
- [ ] Add `make seed` and `make seed-fresh` to Makefile

### 6.2 Pagination

- [ ] Create `pkg/pagination/` package:
  - [ ] `OffsetPagination` struct: `Page`, `PerPage`, `Total`, `TotalPages`, `HasNext`, `HasPrev`
  - [ ] `NewFromRequest(c echo.Context, defaultPerPage int) OffsetPagination` -- parses `?page=X&per_page=Y`
  - [ ] `CursorPagination` struct: `Cursor`, `PerPage`, `HasMore`
  - [ ] `NewCursorFromRequest(c echo.Context) CursorPagination` -- parses `?cursor=X&per_page=Y`
  - [ ] Templ component: `PaginationNav(pagination)` -- renders page navigation UI
  - [ ] Helper: `ApplyOffset(query, pagination) query` -- adds LIMIT/OFFSET to sqlc queries
- [ ] sqlc query pattern for paginated lists:
  ```sql
  -- name: ListUsers :many
  SELECT *, COUNT(*) OVER() AS total_count
  FROM users
  ORDER BY created_at DESC
  LIMIT $1 OFFSET $2;
  ```

### 6.3 File Storage

- [ ] Create `pkg/storage/` package:
  - [ ] `Storage` interface: `Put(ctx, path, reader) error`, `Get(ctx, path) (io.ReadCloser, error)`, `Delete(ctx, path) error`, `URL(path) string`, `Exists(ctx, path) bool`
  - [ ] `LocalStorage` implementation: stores files in `./storage/` directory
  - [ ] `S3Storage` implementation: uses `aws-sdk-go-v2` (or `minio-go`)
  - [ ] Factory: `NewStorage(driver, config)` -- creates the right implementation based on `STORAGE_DRIVER` env var
- [ ] Add storage config to `internal/cfg/config.go`:
  - [ ] `STORAGE_DRIVER` (local/s3), `STORAGE_PATH`, `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT`
- [ ] Add `.env.example` entries

### 6.4 Dockerfile

- [ ] Create `Dockerfile` (multi-stage):
  ```dockerfile
  # Stage 1: Build frontend
  FROM node:22-alpine AS frontend
  # pnpm install + build

  # Stage 2: Build Go binaries
  FROM golang:1.24-alpine AS backend
  # go build cmd/app + cmd/worker

  # Stage 3: Runtime
  FROM alpine:3.21
  # Copy binaries + dist/ + migrations
  # Health check: curl /healthz
  # Entrypoint: /app
  ```
- [ ] Create `Dockerfile.worker` (or use build arg to select binary)
- [ ] Create `.dockerignore`
- [ ] Create `docker-compose.prod.yaml`:
  - [ ] App server, worker, Postgres, Redis, Prometheus, Grafana
  - [ ] Uses Dockerfile for app/worker images
  - [ ] Proper networking, volume mounts, restart policies
- [ ] Add `make docker-build`, `make docker-up-prod` to Makefile

### 6.5 Soft Deletes (Optional Pattern)

- [ ] Document the soft delete pattern for future use:
  - [ ] Add `deleted_at TIMESTAMPTZ` nullable column
  - [ ] sqlc queries: `WHERE deleted_at IS NULL` by default
  - [ ] `SoftDelete` query: `UPDATE SET deleted_at = NOW()`
  - [ ] `Restore` query: `UPDATE SET deleted_at = NULL`
  - [ ] `ForceDelete` query: actual `DELETE`
  - [ ] Apply to `users` table first (for account deletion flow)

### 6.6 Audit Columns (Optional Pattern)

- [ ] Document the audit pattern:
  - [ ] `created_by UUID REFERENCES users(id)` -- who created this record
  - [ ] `updated_by UUID REFERENCES users(id)` -- who last updated
  - [ ] Middleware/helper to auto-populate from session user ID
  - [ ] Apply to tables as needed

---

## Phase 7: UI & Layout

> **Priority:** Medium -- visual completeness and admin functionality.
> **Goal:** Authenticated app shell, error pages, profile management, admin panel.
> **Depends on:** Phase 1 (auth guards), Phase 2 (RBAC for admin)

### 7.1 Authenticated Layout

- [ ] Create `pkg/ui/layouts/app-layout.templ`:
  - [ ] Wraps `BaseLayout`
  - [ ] Top navbar:
    - [ ] App logo + name (left)
    - [ ] User menu dropdown (right): user name, profile link, logout button
  - [ ] Optional sidebar (passed as slot/children)
  - [ ] Main content area
  - [ ] Toast wrapper (`#toast-wrapper`)
  - [ ] Dialog wrapper (`#dialog-wrapper`)
  - [ ] Mobile-responsive (hamburger menu)

### 7.2 Dashboard Page

- [ ] Create `pkg/ui/pages/dashboard-page.templ`:
  - [ ] Uses `AppLayout`
  - [ ] Welcome message with user name
  - [ ] Quick stats cards (placeholder content)
  - [ ] Recent activity section (placeholder)
- [ ] Update home route handler to render dashboard for authenticated users, landing for guests

### 7.3 Profile Page

- [ ] Create `pkg/ui/pages/profile-page.templ`:
  - [ ] Uses `AppLayout`
  - [ ] Sections:
    - [ ] Profile info: update full name, email (with re-verification trigger)
    - [ ] Change password: current password, new password, confirm (reuse `UpdatePasswordDialog` pattern)
    - [ ] Active sessions: list of active sessions with "revoke" button
    - [ ] Danger zone: delete account button (with confirmation dialog)
- [ ] Create handlers:
  - [ ] `GET /profile` -- show profile page
  - [ ] `POST /profile` -- update name/email
  - [ ] `POST /profile/delete` -- soft delete account (with password confirmation)
  - [ ] `POST /profile/sessions/:id/revoke` -- delete a specific session
- [ ] Register routes with `RequireAuth`

### 7.4 Error Pages

- [ ] Fix `ForbiddenPage` title bug (says "Internal Server Error", should say "Forbidden")
- [ ] Create `pkg/ui/pages/not-found-page.templ` -- styled 404 page
- [ ] Style `InternalServerErrorPage` properly (currently just text):
  - [ ] Centered error illustration/icon
  - [ ] "Something went wrong" heading
  - [ ] "Go back home" button
- [ ] Style `ForbiddenPage` properly:
  - [ ] "Access Denied" heading
  - [ ] "You don't have permission" message
  - [ ] "Go back" and "Go home" buttons
- [ ] Implement proper `PageExpiredPage` for 419 errors
- [ ] Register 404 handler in Echo (`e.HTTPErrorHandler`)

### 7.5 Auth Pages Polish

- [ ] Login page:
  - [ ] Add "Remember me" checkbox (currently only on register)
  - [ ] Improve styling consistency with register page
- [ ] Register page:
  - [ ] Add link to login ("Already have an account? Log in")
- [ ] Login page:
  - [ ] Add link to register ("Don't have an account? Sign up")
- [ ] Add email verification banner:
  - [ ] Show on all pages if logged in but email not verified
  - [ ] "Please verify your email. [Resend verification email]"

### 7.6 Admin Panel (Basic)

- [ ] Create admin route group: `/admin/*` -- protected by `RequireRole("admin")`
- [ ] User management:
  - [ ] `GET /admin/users` -- paginated user list (uses Phase 6.2 pagination)
  - [ ] `GET /admin/users/:id` -- user detail page (roles, permissions, sessions)
  - [ ] `POST /admin/users/:id/roles` -- assign/remove roles
  - [ ] `POST /admin/users/:id/permissions` -- grant/revoke per-user permissions
- [ ] Pages:
  - [ ] `pkg/ui/pages/admin/user-list-page.templ`
  - [ ] `pkg/ui/pages/admin/user-detail-page.templ`
- [ ] All with HTMX for inline editing (role toggles, permission checkboxes)

---

## Phase 8: Future Enhancements (Backlog)

> Not planned for initial release. Tracked here for reference.

### 8.1 OAuth / Social Login
- [ ] Google OAuth
- [ ] GitHub OAuth
- [ ] Generic OAuth2/OIDC provider support
- [ ] Account linking (social + password)

### 8.2 Two-Factor Authentication (2FA)
- [ ] TOTP (Google Authenticator, Authy)
- [ ] Recovery codes
- [ ] 2FA enforcement per role
- [ ] Step-up auth for sensitive operations

### 8.3 API Token Authentication
- [ ] Personal access tokens (like Laravel Sanctum)
- [ ] Token scoping (per-permission)
- [ ] Token expiry and revocation
- [ ] API rate limiting per token

### 8.4 Multi-Tenancy
- [ ] Organizations/teams
- [ ] Tenant-scoped data (row-level security or schema-per-tenant)
- [ ] Team member invitations
- [ ] Tenant-level roles and permissions

### 8.5 Notifications System
- [ ] In-app notification center (DB-backed)
- [ ] Read/unread tracking
- [ ] Notification preferences (per channel: email, in-app, push)
- [ ] WebSocket/SSE for real-time delivery

### 8.6 Dark Mode
- [ ] CSS custom property toggle
- [ ] `prefers-color-scheme` media query support
- [ ] Manual toggle with preference persistence
- [ ] Update all templ components for dark mode tokens

### 8.7 Feature Flags
- [ ] Simple DB-backed feature flag system
- [ ] Per-user, per-role, percentage rollout
- [ ] Templ helper: `IsFeatureEnabled(ctx, "feature_name")`

### 8.8 Internationalization (i18n)
- [ ] Message catalog system
- [ ] Per-user language preference
- [ ] Templ helper: `T(ctx, "key")`
- [ ] Email template localization

---

## Dependency Graph

```
Phase 0: Testing Foundation
    |
    v
Phase 1: Complete Auth ──────────> Phase 5: Rate Limiting & Security
    |                                  |
    v                                  v
Phase 2: Permissions & RBAC ───> Phase 7: UI & Layout (Admin Panel)
                                       |
Phase 3: Observability ────────> Phase 6: Infrastructure (Dockerfile)
    |
    v
Phase 4: Queue & Email System ─> Phase 5: Security (email templates)
```

**Recommended execution order:**
1. Phase 0 (testing) -- foundation for everything
2. Phase 1 + Phase 3 in parallel (auth + observability are independent)
3. Phase 2 (RBAC, depends on Phase 1)
4. Phase 4 (queue/email, depends on Phase 3 for metrics)
5. Phase 5 (rate limiting, depends on Phase 1 + 4 for email templates)
6. Phase 6 (infrastructure, depends on Phase 3 for health checks)
7. Phase 7 (UI, depends on Phase 1 + 2)
8. Phase 8 (future, no timeline)

---

## File Impact Summary

### New Files to Create

| File | Phase | Purpose |
|---|---|---|
| `internal/testutil/containers.go` | 0 | Testcontainers Postgres setup |
| `internal/testutil/redis_container.go` | 0 | Testcontainers Redis setup |
| `internal/testutil/factory.go` | 0 | Test data factories |
| `internal/testutil/assertions.go` | 0 | Test assertion helpers |
| `internal/testutil/mail.go` | 0 | Email capture for tests |
| `.github/workflows/ci.yml` | 0 | CI/CD pipeline |
| `internal/auth/logout.go` | 1 | Logout handler |
| `internal/auth/forgot_password.go` | 1 | Forgot password handlers |
| `internal/auth/password_reset.go` | 1 | Password reset handlers |
| `internal/auth/update_password.go` | 1 | Update password handler |
| `internal/auth/email_verification.go` | 1 | Email verification handlers |
| `internal/auth/guards.go` | 1 | ~~RequireAuth, RequireGuest~~ (DONE), RequireVerifiedEmail middleware |
| `internal/authz/authz.go` | 2 | Authorization service |
| `internal/authz/middleware.go` | 2 | RequirePermission, RequireRole middleware |
| `internal/authz/helpers.go` | 2 | HasPermission, HasRole templ helpers |
| `internal/authz/authz_test.go` | 2 | Authorization tests |
| `cmd/seed/main.go` | 2 | Database seeder |
| `internal/server/health.go` | 3 | Health check endpoints |
| `internal/middleware/request_id.go` | 3 | Request ID middleware |
| `internal/middleware/request_logger.go` | 3 | Request logging middleware |
| `internal/middleware/security_headers.go` | 3 | Security headers middleware |
| `internal/metrics/metrics.go` | 3 | Prometheus metrics |
| `deploy/prometheus/prometheus.yml` | 3 | Prometheus config |
| `deploy/grafana/dashboards/gobase.json` | 3 | Grafana dashboard |
| `internal/ratelimit/ratelimit.go` | 5 | Rate limiter core |
| `internal/ratelimit/middleware.go` | 5 | Rate limit middleware |
| `pkg/pagination/pagination.go` | 6 | Pagination helpers |
| `pkg/storage/storage.go` | 6 | File storage interface |
| `pkg/storage/local.go` | 6 | Local filesystem storage |
| `pkg/storage/s3.go` | 6 | S3-compatible storage |
| `Dockerfile` | 6 | Production container image |
| `.dockerignore` | 6 | Docker build exclusions |
| `docker-compose.prod.yaml` | 6 | Production compose file |
| `pkg/ui/layouts/app-layout.templ` | 7 | Authenticated layout |
| `pkg/ui/pages/dashboard-page.templ` | 7 | Dashboard page |
| `pkg/ui/pages/profile-page.templ` | 7 | Profile management page |
| `pkg/ui/pages/not-found-page.templ` | 7 | 404 error page |
| `pkg/ui/pages/admin/user-list-page.templ` | 7 | Admin user list |
| `pkg/ui/pages/admin/user-detail-page.templ` | 7 | Admin user detail |
| `pkg/ui/emails/email-verification-email.templ` | 4 | Email verification email |
| `pkg/ui/emails/password-changed-email.templ` | 4 | Password changed notification |
| `pkg/ui/emails/account-locked-email.templ` | 4 | Account locked alert |
| `pkg/ui/emails/login-new-device-email.templ` | 4 | New device login alert |
| `pkg/ui/emails/account-deletion-email.templ` | 4 | Account deletion confirmation |
| `pkg/ui/emails/team-invitation-email.templ` | 4 | Team invitation |
| `pkg/ui/emails/invoice-email.templ` | 4 | Invoice/receipt |
| `rules/testing.md` | 0 | Testing rules for agents |
| `rules/permissions.md` | 2 | Permission rules for agents |

### Files to Modify

| File | Phase | Changes |
|---|---|---|
| `go.mod` | 0,3,5 | Add testcontainers, prometheus, sentry, rate limiter deps |
| `internal/testutil/db.go` | 0 | Connect to testcontainer instead of docker-compose |
| `internal/auth/*_test.go` | 0 | Use testcontainer connection |
| `internal/auth/register.go` | 1 | Generate email verification token on register |
| `internal/auth/session.go` | 2 | Extend payload with Permissions and Roles |
| `internal/auth/login.go` | 1,2,5 | Post-login redirect, load permissions, track attempts |
| `internal/server/routes.go` | 1,2,3,5,7 | Register all new routes and middleware |
| `internal/response/` | 2 | Add Forbidden response helper |
| `internal/cfg/config.go` | 3,5,6 | Add LOG_LEVEL, SENTRY_DSN, rate limit, storage config |
| `.env.example` | 3,5,6 | Add new env vars |
| `pkg/logger/logger.go` | 3 | Structured JSON output, configurable level |
| `cmd/app/main.go` | 3 | Sentry init, metrics init |
| `cmd/worker/main.go` | 4 | Queue priorities, scheduler, error handler, signal handling |
| `pkg/event/types.go` | 1,4,5 | New event types |
| `pkg/event/publisher.go` | 4 | Accept queue options |
| `docker-compose.yaml` | 3 | Add Prometheus, Grafana, asynqmon |
| `Makefile` | 2,6 | Add seed, docker-build, ci targets |
| `AGENTS.md` | all | Updated architecture and conventions |
| `pkg/ui/pages/forbidden-page.templ` | 7 | Fix title bug, proper styling |
| `pkg/ui/pages/internal-server-error-page.templ` | 7 | Proper styling |
| `db/queries/session.sql` | 4 | Add DeleteExpiredSessions |
| `db/queries/remember_token.sql` | 4 | Add DeleteExpiredRememberTokens |
| `db/queries/user.sql` | 5 | Add LockUser, UnlockUser, locked_until column |

### New Migrations

| Migration | Phase | Tables |
|---|---|---|
| `XXXXXX_add_rbac_tables.sql` | 2 | roles, permissions, role_permissions, user_roles, user_permissions |
| `XXXXXX_add_email_verification_tokens.sql` | 1 | email_verification_tokens |
| `XXXXXX_add_login_attempts.sql` | 5 | login_attempts |
| `XXXXXX_add_known_devices.sql` | 5 | known_devices |
| `XXXXXX_add_user_locked_until.sql` | 5 | ALTER users ADD locked_until |
| `XXXXXX_add_user_soft_delete.sql` | 6 | ALTER users ADD deleted_at |
