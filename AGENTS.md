# Agentic Coding Guidelines

This repository is a Go-based full-stack web application starter kit (inspired by Laravel) using Templ for server-side rendering, Vite for frontend asset bundling, HTMX for interactivity, and Tailwind CSS for styling.

See `.claude/plans/MASTER_PLAN.md` for the full feature roadmap and progress tracker.

## 1. Build, Test, and Lint Commands

### Go (Backend)
- **Build Binary:** `make build` (Output: `tmp/main`)
- **Build Worker:** `make worker.build` (Output: `tmp/worker`)
- **Run Locally:** `make run` / `make worker.run`
- **Run Tests:** `make test` or `go test ./... -v`
  - Tests use testcontainers-go (no docker-compose required for testing)
  - Tests use savepoints for per-test isolation with automatic rollback
  - *Single Test:* `go test -v ./internal/auth -run TestName`
  - *With race detection:* `go test -race ./...`
- **Lint & Format:** `make format`
  - Runs `gofumpt`, `golines` (-m 120), `sqlfluff` (SQL), `templ fmt`, and `rustywind`.
- **Database Seed:** `make seed` (creates default roles, permissions, admin user)

### Frontend (Assets)
- **Build Assets:** `pnpm run build` (runs `tsc && vite build`)
- **Dev Mode:** `pnpm run dev` (Vite watch)
- **Lint & Format:** `pnpm run format` (Prettier), `pnpm run lint` (ESLint), `pnpm run format-tailwind-classes`

### Infrastructure & Dev
- **Docker Deps:** `make docker-run` (starts DB, Redis, Mailpit, etc.)
- **Live Reload:** `make watch` (uses `air` for Go live reload)
- **Worker Live Reload:** `make worker.watch`
- **Migrations:** `make dbmate-migrate` / `make dbmate-new name=xyz`

## 2. Architecture Overview

### Directory Structure
```
cmd/app/              -- HTTP server entry point
cmd/worker/           -- Background worker entry point
cmd/seed/             -- Database seeder
internal/auth/        -- Authentication (login, register, logout, password reset, email verification)
internal/authz/       -- Authorization (RBAC: roles, permissions, middleware)
internal/cfg/         -- Configuration (env parsing via caarlos0/env)
internal/metrics/     -- Prometheus metrics
internal/middleware/   -- HTTP middleware (request ID, logging, security headers, rate limiting)
internal/ratelimit/   -- Redis-based rate limiter
internal/response/    -- HTMX-aware HTTP response helpers
internal/route-name/  -- Named route constants
internal/server/      -- Echo server setup, route registration
internal/testutil/    -- Test infrastructure (testcontainers, savepoints, factories)
internal/toast/       -- Toast notification types
internal/url-builder/ -- Type-safe URL builder from route names
internal/validation/  -- Form validation helpers (gookit/validate)
pkg/email/            -- Email service (SMTP, asynq handlers)
pkg/event/            -- Event/queue publisher (asynq-based)
pkg/logger/           -- Zerolog initialization (JSON/console, configurable level)
pkg/pagination/       -- Cursor and offset pagination helpers
pkg/storage/          -- File storage abstraction (local, S3)
pkg/ui/               -- All templ components:
  layouts/            --   Page layouts (base, authenticated app shell)
  pages/              --   Full page templates
  components/         --   Reusable UI partials (toast, input error, dialogs)
  emails/             --   Email body templates
  email-components/   --   Reusable inline-styled email building blocks
db/                   -- sqlc-generated code, migrations, SQL queries
resources/            -- Frontend source (Vite root): CSS, TypeScript
deploy/               -- Deployment configs (Prometheus, Grafana dashboards)
.claude/plans/        -- Design documents and roadmap
.claude/rules/        -- Coding rules (permissions, testing, HTTP responses)
```

### Request Flow
1. HTTP Request → Echo → Security Headers → Request ID → Request Logger → Session Middleware → Rate Limiter
2. Route match → Auth guard (`RequireAuth`/`RequireGuest`) → Permission check (`RequirePermission`) → Handler
3. Handler uses `internal/response/` for HTMX-aware responses (see `.claude/rules/http-handler-responses.md`)
4. State changes publish events via `pkg/event/` → Redis (asynq)
5. Worker process consumes events → sends emails, runs cleanup jobs

### Key Patterns
- **TxRunner interface** -- All DB operations use the `db.TxRunner` abstraction. Production uses real transactions; tests use savepoints with automatic rollback.
- **Event-driven side effects** -- State changes (register, password reset, etc.) publish typed events. The worker handles side effects (emails, notifications) asynchronously.
- **HTMX-aware responses** -- All response helpers detect HTMX vs full-page and respond appropriately (toast injection vs. full page render).
- **Session-based auth** -- Server-side sessions in PostgreSQL with CSRF synchronizer tokens, remember-me token rotation, and absolute expiry.
- **Permission resolution** -- Role permissions UNION per-user grants EXCEPT per-user revocations. Cached in session to avoid per-request DB queries.

## 3. Code Style & Conventions

### Go (Backend)
- **Formatting:** Strict adherence to `gofumpt` and `golines` (max 120 chars).
- **Logging:** Use `github.com/rs/zerolog`.
  - Pattern: `log.Error().Err(err).Msg("message")`
  - Always include request context where available (request ID, user ID).
  - Never log raw session IDs or tokens; use hashed versions.
  - Do not panic; handle errors gracefully.
- **Error Handling:**
  - Return errors to the caller.
  - Wrap errors with context if helpful, but prefer structured logging at the handling point.
  - HTTP handlers MUST use `internal/response/` helpers, never raw `return err` (see `.claude/rules/http-handler-responses.md`).
- **Database:**
  - Use `sqlc` for type-safe SQL generation (`sqlc.yaml`).
  - Run `make format` to lint SQL files with `sqlfluff`.
  - All write operations must use `WithTransaction`.
  - Use UUIDv7 for primary keys.
- **Queues:** Use `github.com/hibiken/asynq` for background tasks.
  - Define event types in `pkg/event/types.go`.
  - Create typed publisher methods in `pkg/event/`.
  - Create handler functions in `pkg/email/` or relevant package.
  - Register handlers in `cmd/worker/main.go`.
- **Permissions:**
  - Check permissions via `HasPermission(ctx, "resource.action")` (see `.claude/rules/permissions.md`).
  - Protect routes with `RequirePermission("resource.action")` middleware.
  - Use `HasPermission` / `HasRole` templ helpers for conditional UI rendering.
  - Permission format: `resource.action` (e.g., `users.create`, `posts.delete`).

### Frontend (UI & templ)
- **Templ:**
  - UI components reside in `pkg/ui/`.
  - Run `templ fmt .` (via `make format`) after modifying `.templ` files.
  - Page components accept `echo.Context` as first arg for URL building and session access.
- **Email Templates:**
  - Use components from `pkg/ui/email-components/` (Layout, Button, Panel, etc.).
  - All styles MUST be inline (no Tailwind) for email client compatibility.
  - Test visual rendering via the dev email preview route (`/dev/emails/:template`).
- **JavaScript/TypeScript:**
  - Located in `resources/js/`.
  - Use strict TypeScript.
  - HTMX handles page interactions; Alpine.js for lightweight client-side state.
  - Keep JS minimal; prefer server-side logic where possible.
- **Styling:**
  - Use Tailwind CSS utility classes with `tw:` prefix.
  - Sort classes using `rustywind` (via `make format`).
  - Use CSS custom properties from `resources/css/main.css` for theme consistency.

### Testing
- **Infrastructure:** testcontainers-go provides ephemeral Postgres per test suite. No docker-compose required for `make test`.
- **Isolation:** Every test runs in a transaction; `t.Cleanup()` rolls it back via savepoint. See `.claude/rules/testing.md`.
- **Factories:** Use `testutil.NewUserFactory(t, dao)`, `testutil.NewSessionFactory(t, dao)` etc. for test data. Builder pattern with sensible defaults.
- **Assertions:** Use stdlib `testing` -- no testify. Use `testutil.Assert*` helpers for common checks.
- **Email testing:** Use `testutil.MailCapture` to assert emails sent without SMTP.
- **Naming:** `TestCategory_Scenario_Expected` (e.g., `TestLogin_InvalidPassword_Returns401`).
- **Coverage:** Every handler and middleware must have tests. Every permission check must be tested.

### General
- **Imports:** Group standard library first, then 3rd party, then internal imports.
- **Naming:**
  - Go: CamelCase for exported, camelCase for unexported.
  - Files: snake_case for Go files.
  - Templ files: kebab-case (e.g., `login-page.templ`).
- **Commit Messages:** Clear and descriptive.

## 4. Workflow for Agents
1. **Explore:** Always check `Makefile` and `package.json` for custom scripts.
2. **Plan:** For multi-step features, check `.claude/plans/` for design documents and `.claude/plans/MASTER_PLAN.md` for the roadmap.
3. **Test first:** Run existing tests before making changes. Write tests for new code.
4. **Verify:** Before submitting changes, run `make format` and `make test`.
5. **UI Changes:** If modifying `.templ` files, run `make format` to regenerate/format and `make build` to check compilation.
6. **DB Changes:** If adding tables/queries, create migration via `make dbmate-new name=xyz`, update `db/queries/*.sql`, then run `sqlc generate`.
7. **Queue Changes:** If adding new event types, update `pkg/event/types.go`, create publisher method, create handler, register in `cmd/worker/main.go`.
8. **Rules:** Check `.claude/rules/*.md` for coding rules that must be followed (HTTP responses, testing patterns, permissions).
