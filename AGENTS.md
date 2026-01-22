# Agentic Coding Guidelines

This repository is a Go-based web application using Templ for server-side rendering, Vite for frontend asset bundling, and Tailwind CSS for styling.

## 1. Build, Test, and Lint Commands

### Go (Backend)
- **Build Binary:** `make build` (Output: `tmp/main`)
- **Run Locally:** `make run`
- **Run Tests:** `make test` or `go test ./... -v`
  - *Single Test:* `go test -v ./internal/pkg/mypkg -run TestName`
- **Lint & Format:** `make format`
  - Runs `gofumpt`, `golines` (-m 120), `sqlfluff` (SQL), and `templ fmt`.

### Frontend (Assets)
- **Build Assets:** `pnpm run build` (runs `tsc && vite build`)
- **Dev Mode:** `pnpm run dev` (Vite watch)
- **Lint & Format:** `pnpm run format` (Prettier), `pnpm run lint` (ESLint), `pnpm run format-tailwind-classes`

### Infrastructure & Dev
- **Docker Deps:** `make docker-run` (starts DB, Redis, etc.)
- **Live Reload:** `make watch` (uses `air` for Go live reload)

## 2. Code Style & Conventions

### Go (Backend)
- **Formatting:** Strict adherence to `gofumpt` and `golines` (max 120 chars).
- **Structure:**
  - `cmd/`: Entry points (app, worker).
  - `internal/`: Private application code (business logic, config).
  - `pkg/`: Public library code (UI components, generic utilities).
  - `db/`: Database migrations and queries.
- **Logging:** Use `github.com/rs/zerolog`.
  - Pattern: `log.Error().Err(err).Msg("message")`
  - Do not panic; handle errors gracefully.
- **Error Handling:**
  - Return errors to the caller.
  - Wrap errors with context if helpful, but prefer structured logging at the handling point.
- **Database:**
  - Use `sqlc` for type-safe SQL generation (`sqlc.yaml`).
  - Run `make format` to lint SQL files with `sqlfluff`.
- **Queues:** Use `github.com/hibiken/asynq` for background tasks.

### Frontend (UI & templ)
- **Templ:**
  - UI components reside in `pkg/ui/`.
  - Run `templ fmt .` (via `make format`) after modifying `.templ` files.
- **JavaScript/TypeScript:**
  - Located in `resources/js/`.
  - Use strict TypeScript.
  - Prefer `prettier` and `eslint` for formatting/linting.
- **Styling:**
  - Use Tailwind CSS utility classes.
  - Sort classes using `rustywind` (via `make format`).
- **Interactivity:**
  - Use Alpine.js for lightweight client-side interactivity within Templ components.
  - Keep JS minimal; prefer server-side logic where possible.

### General
- **Imports:** Group standard library first, then 3rd party, then internal imports.
- **Naming:**
  - Go: CamelCase for exported, camelCase for unexported.
  - Files: snake_case for Go files (idiomatic) or consistent with existing pattern.
  - Templ files: kebab-case (e.g., `login-page.templ`).
- **Commit Messages:** Clear and descriptive. No strict conventional commit enforcement, but consistency is key.

## 3. Workflow for Agents
1. **Explore:** Always check `Makefile` and `package.json` for custom scripts.
2. **Verify:** Before submitting changes, run `make format` and `make test`.
3. **UI Changes:** If modifying `.templ` files, ensure you run `make format` to regenerate/format code and run the build to check for compilation errors.
