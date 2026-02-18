# Authentication & Session Security Plan

## Overview
This plan implements secure server-side sessions (including **anonymous/guest sessions**) with **Absolute Session Expiration**, plus a separate **Persistent Login (Remember Me)** feature using **token rotation**. It follows OWASP Session Management + CSRF guidance: CSRF tokens use the synchronizer-token pattern and are available even before login.

## Goals
1.  **Absolute Session Expiration:** Sessions expire strictly after a fixed duration (e.g., 2 hours). No sliding window extension for the main session ID.
2.  **Guest Sessions (Pre-Auth):** Create an anonymous session for first-time visitors so CSRF tokens exist for routes like `GET /register`.
3.  **CSRF Protection:** Use the synchronizer token pattern (CSRF token stored server-side in the session; token submitted via form/header; validated on state-changing requests).
4.  **Session Rotation on Login:** Regenerate/renew the session ID after authentication (privilege change) and destroy the old session to prevent session fixation.
5.  **Persistent Login ("Remember Me"):** A separate, long-lived, high-entropy token allows users to establish a new short-lived session after the main session expires.
6.  **Token Rotation:** Every time a remember token is used, it is invalidated and replaced (limits the window for replay).
7.  **Secure Storage:** Remember tokens are stored hashed (`token_hash`) in the DB; raw token exists only in the user's cookie.
8.  **Clean State:** Explicitly clear invalid/expired cookies to prevent "zombie" states.

---

## 0. Guest Sessions + CSRF (OWASP)

OWASP explicitly supports pre-auth (anonymous) sessions and recommends server-side (stateful) apps use the synchronizer-token pattern for CSRF.

### Guest Session Rules
1.  **Create on first request:** If there is no valid `sid` cookie, create a new anonymous session and set the session cookie.
2.  **No persistence:** Guest sessions use the same cookie settings as authenticated sessions, but are non-persistent (no `Expires`/`Max-Age`).
3.  **No trust signals:** Do not treat IP/User-Agent as security boundaries; they are for detection/analytics only.
4.  **Strict session IDs:** If the client sends an unknown/invalid `sid`, do **not** create a session using that value; mint a new server-generated session ID (and treat the event as suspicious).

### CSRF Token Rules
1.  **Generate on session creation:** When creating a session (guest or authenticated), generate and store `csrf_token` server-side.
2.  **Embed on GET forms:** On `GET /register`, `GET /login`, etc., embed the CSRF token in the form.
3.  **Validate on state-changing methods:** Enforce CSRF validation for `POST/PUT/PATCH/DELETE` (and do not use GET for state changes).
4.  **Rotate on session rotation:** When you rotate the session ID (login / privilege change / remember-me refresh), generate a new CSRF token.

---

## 1. Database Schema Design (Refresh Tokens)

We need a dedicated table to manage "Remember Me" tokens. This separates long-term authentication credentials from short-term session state.

### Table: `remember_tokens`
| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id` | `UUID` | `PRIMARY KEY` | Unique identifier for the token record. |
| `user_id` | `UUID` | `NOT NULL, FK -> users(id)` | The user who owns this token. Cascade on delete. |
| `token_hash` | `TEXT` | `NOT NULL, UNIQUE` | SHA256 hash of the raw token. **Never store the raw token.** |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL` | Expiration time (e.g., 30 days from creation). |
| `created_at` | `TIMESTAMPTZ` | `DEFAULT NOW()` | Audit timestamp. |
| `last_used_at` | `TIMESTAMPTZ` | `NULLABLE` | Audit timestamp for usage analysis. |

The cookie value is the raw token.

### Indexes
*   `idx_remember_tokens_token_hash`: Fast lookup during authentication.
*   `idx_remember_tokens_user_id`: Fast revocation of all tokens for a user (e.g., "Log out of all devices").

---

## 2. "Remember Me" Workflow

### A. Login / Registration (Issue Token)
When a user logs in or registers and checks "Remember Me":
1.  **Rotate Session (Fixation Defense):** Regenerate the session ID after successful authentication and destroy the old session.
2.  **Generate:** Create a cryptographically secure random token (e.g., 32 bytes) using a CSPRNG. This is `raw_token`.
3.  **Hash:** Calculate `token_hash = SHA256(raw_token)`.
4.  **Store:** Save `token_hash` + `user_id` + `expires_at` (30 days) in the `remember_tokens` table.
5.  **Send:** Set a `remember_token` cookie containing `raw_token`.
    *   `HttpOnly`: Yes
    *   `Secure`: Yes
    *   `SameSite`: Lax
    *   `MaxAge`: 30 days
    *   `Path`: /
    *   `Domain`: (not set)

Session cookie (`sid`) settings:
*   `HttpOnly`: Yes
*   `Secure`: Yes
*   `SameSite`: Lax
*   `Path`: /
*   `Domain`: (not set)
*   `Expires`: Set to the absolute session expiration time (e.g., 2 hours from creation). This keeps the user logged in for the session duration even if they close the browser. The key distinction from the remember-me cookie is the *duration* (short-lived session vs. long-lived remember token), not the persistence mechanism.

### B. Session Middleware (The Refresh Logic)
This logic runs on every request.

1.  **Load Session:** If `sid` cookie exists, load the server-side session.
    *   **Valid:** Proceed.
    *   **Missing/Expired/Invalid:** Attempt remember-me refresh (below). If refresh fails or is absent, create a new guest session.
2.  **Remember-Me Refresh (only if there is no valid session):**
    *   **If `remember_token` missing:** Create guest session and proceed unauthenticated.
    *   **If present:**
        1.  Read `raw_token`.
        2.  Compute `token_hash = SHA256(raw_token)`.
        3.  **DB Lookup:** `SELECT * FROM remember_tokens WHERE token_hash = ? AND expires_at > NOW()`.
3.  **Validate & Rotate (Critical Security Step):**
    *   **If valid:**
        1.  **Rotate remember token:** Delete the old token row (or update it in-place) and issue a new `raw_token_new`.
            *   Store `SHA256(raw_token_new)` in DB with the same `expires_at` (do not extend indefinitely).
            *   Set a new `remember_token` cookie.
            *   Update `last_used_at`.
        2.  **Rotate session:** Create a brand new short-lived session for the user and destroy any previous session.
        3.  **Rotate CSRF:** Generate a new CSRF token in the new session.
    *   **If invalid/expired:**
        1.  **Cleanup:** Clear `sid` and `remember_token` cookies.
        2.  **Mitigation:** Revoke that token row if it exists (by `token_hash`). If you want strong replay detection, add a stable token identifier (selector/series) or keep a short-lived denylist of recently-rotated token hashes.
        3.  **Proceed:** Create a guest session.

### C. Logout
1.  Delete the current Session.
2.  Delete the specific `remember_token` used by this device from the DB (by hashing the cookie value and deleting by `token_hash`).
3.  Clear both cookies from the browser.

---

## 3. Implementation Steps

### Step 1: Database Migration
*   Create migration file for `remember_tokens` table.
*   Add indexes.
*   Run migration.

### Step 2: Repository Layer (SQLC)
*   Create `db/queries/remember_token.sql`.
*   Define queries: `CreateToken`, `GetTokenByHash`, `UpdateTokenHashByHash` (or delete+create), `DeleteTokenByHash`, `DeleteTokensByUserID`.
*   Generate Go code.

### Step 3: Token Service Logic (`internal/auth/token.go`)
*   Implement helper functions:
    *   `GenerateRandomToken() string`
    *   `HashToken(token string) string`

### Step 4: Login/Register Update
*   Update `Login` and `Register` handlers to accept `remember_me` boolean.
*   If true, call `CreateToken` and set the long-lived cookie.
*   Always rotate session ID on successful login (privilege change) and generate a new CSRF token.

### Step 5: Middleware Update (`SessionMiddleware`)
*   Implement the "Refresh Logic" flow described in section 2B.
*   Ensure rigorous "Client-Side Cleanup" (Step 2 of user request) is triggered on failure.
*   Ensure a guest session exists when unauthenticated so CSRF tokens are available on GET forms.

### Step 6: Cleanup & Security Verification
*   Verify absolute expiration (Session ID dies after 2 hours).
*   Verify token rotation (Refreshing a session changes the remember token).
*   Verify hash storage (DB never sees raw token).
*   Verify session rotation on login (old session ID becomes invalid).
*   Verify CSRF works pre-auth (e.g., `GET /register` includes token; `POST /register` validates).

---

## 4. Security Considerations (OWASP)

*   **Session ID Quality:** Use a CSPRNG and high-entropy, meaningless session IDs (>= 128 bits is a safe baseline).
*   **Session Fixation Defense:** Rotate session ID after authentication (privilege change) and destroy the old session. Never accept session IDs from URLs/body; cookie-only.
*   **Cookie Scope:** Do not set `Domain`; set `Path=/`; consider the `__Host-` prefix (requires `Secure`, `Path=/`, no `Domain`).
*   **Session vs Remember-Me Duration:** The main session cookie has a short absolute expiration (e.g., 2 hours) while the remember-me cookie has a longer expiration (e.g., 30 days). Both are persistent cookies with `Expires` set; the security distinction is in the duration and rotation behavior.
*   **Theft/Replays:** Token rotation limits replay, but with token-hash-only lookup you cannot reliably attribute a missing/invalid token to a user. If you need strong replay detection, add a stable identifier (selector/series) or track recently-rotated token hashes.
*   **Least Privilege:** Remember-me restores a session but should not bypass step-up auth (password/MFA) for sensitive actions.
*   **IP/User-Agent Binding:** Useful for detection; not a trustworthy defense boundary. If stored, set from the current request when creating the new session.
*   **Logging:** Log session lifecycle events (creation/renewal/destruction). Do not log raw session IDs; log a salted hash if you need correlation.
