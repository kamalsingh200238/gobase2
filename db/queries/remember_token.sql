-- name: CreateRememberToken :one
INSERT INTO remember_tokens (
    token_hash, user_id, expires_at, last_used_at
) VALUES (
    $1, $2, $3, $4
)
RETURNING *;

-- name: GetRememberTokenByHash :one
SELECT * FROM remember_tokens
WHERE
    token_hash = $1
    AND expires_at > now();

-- name: DeleteRememberToken :exec
DELETE FROM remember_tokens
WHERE id = $1;

-- name: DeleteAllRememberTokensForUser :exec
DELETE FROM remember_tokens
WHERE user_id = $1;
