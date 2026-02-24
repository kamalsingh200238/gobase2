-- name: CreateUser :one
INSERT INTO
users (id, full_name, email, password_hash)
VALUES
($1, $2, $3, $4)
RETURNING
    *;

-- name: GetUserByEmail :one
SELECT *
FROM users
WHERE email = $1;

-- name: GetUserByID :one
SELECT *
FROM
    users
WHERE
    id = $1;

-- name: UpdateUserPassword :one
UPDATE users
SET
    password_hash = $1,
    updated_at = now()
WHERE
    id = $2
RETURNING
    *;

-- name: CreatePasswordResetToken :one
INSERT INTO
password_reset_tokens (token_hash, user_id, expires_at)
VALUES
($1, $2, $3)
RETURNING
    *;

-- name: GetUserByPasswordResetToken :one
SELECT u.*
FROM
    users AS u
INNER JOIN password_reset_tokens AS prt ON u.id = prt.user_id
WHERE
    prt.token_hash = $1
    AND prt.expires_at > now();

-- name: DeletePasswordResetToken :exec
DELETE FROM password_reset_tokens
WHERE
    token_hash = $1;

-- name: CountPasswordResetTokensSince :one
SELECT count(*)
FROM
    password_reset_tokens AS prt
INNER JOIN users AS u ON prt.user_id = u.id
WHERE
    u.email = $1
    AND prt.created_at > $2;
