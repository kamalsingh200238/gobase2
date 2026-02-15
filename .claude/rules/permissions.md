# Permission Rules

## Rule: Permission Naming Convention

Permissions follow `resource.action` format.

### Examples
```
users.view
users.create
users.update
users.delete
users.manage_roles
roles.view
roles.create
roles.update
roles.delete
permissions.view
permissions.assign
posts.create
posts.publish
posts.delete
```

The `resource` is always plural. The `action` is a verb.

---

## Rule: Check Permissions, Not Roles

Handlers and templates MUST check permissions, not roles. Roles are collections of permissions -- they are an organizational tool, not a security boundary.

### Why?
- Roles can be reconfigured by admins without code changes
- Per-user permission overrides (grants and revocations) only work at the permission level
- Checking roles creates brittle code that breaks when role definitions change

### Wrong

```go
// Brittle: breaks if "admin" role is renamed or permissions change
if authz.HasRole(ctx, "admin") {
    // allow delete
}
```

### Correct

```go
// Resilient: works regardless of which roles have this permission
if authz.HasPermission(ctx, "users.delete") {
    // allow delete
}
```

### Exception

`RequireRole` middleware is acceptable for protecting entire route groups where the intent is genuinely role-based (e.g., the entire `/admin/*` panel requires the `admin` role). Even then, individual actions within the admin panel should check specific permissions.

---

## Rule: Permission Resolution Order

Effective permissions for a user are resolved as:

```
(All permissions from all assigned roles)
UNION (permissions explicitly granted to the user)
EXCEPT (permissions explicitly revoked from the user)
```

This means:
1. A user with the `editor` role gets all `editor` permissions
2. An admin can grant an extra permission (e.g., `posts.delete`) to a specific `editor` user
3. An admin can revoke a specific permission (e.g., `posts.publish`) from a specific `editor` user, even though their role normally includes it

### Per-user overrides take precedence over role assignments.

---

## Rule: Always Protect Routes

Every non-public route MUST have either `RequireAuth` or `RequirePermission` middleware.

### Public routes (no middleware):
- `/healthz`, `/readyz`
- `/static/*`
- `/metrics`

### Guest-only routes (`RequireGuest`):
- `/auth/login`
- `/auth/register`
- `/auth/forgot-password`
- `/auth/password-reset`

### Auth-required routes (`RequireAuth`):
- `/` (dashboard)
- `/auth/logout`
- `/auth/update-password`
- `/profile`

### Permission-protected routes (`RequirePermission`):
- `/admin/users` → `users.view`
- `/admin/users/:id/roles` → `users.manage_roles`

---

## Rule: Cache Permissions in Session

Permissions MUST be loaded into the session payload on login (and on permission/role changes). Do NOT query the database on every request to check permissions.

### Why?
- Permission checks happen on every request; DB queries add latency
- Session payload is already loaded by the session middleware
- Cache invalidation happens by refreshing the session or forcing re-login

### Invalidation

When a user's roles or permissions change:
1. Update the database (role assignment, permission grant/revoke)
2. Invalidate the user's session(s) so they re-load permissions on next request
3. This can be done by deleting their sessions (force re-login) or setting a "permissions_stale" flag that triggers a refresh

---

## Rule: Seed Permissions in Code

All permissions MUST be defined in the database seeder (`cmd/seed/main.go`). The seeder is the source of truth for what permissions exist.

### Why?
- Permissions are structural (like migrations), not user data
- Code can reference permission names as constants
- The seeder is idempotent: running it again adds new permissions without duplicating existing ones

### Pattern

```go
// Define permission constants in a central location
const (
    PermUsersView       = "users.view"
    PermUsersCreate     = "users.create"
    PermUsersUpdate     = "users.update"
    PermUsersDelete     = "users.delete"
    PermUsersManageRoles = "users.manage_roles"
)
```
