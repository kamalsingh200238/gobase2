-- name: CreateSession :one
INSERT INTO
sessions (id, user_id, ip_address, user_agent, payload, expires_at)
VALUES
($1, $2, $3, $4, $5, $6)
RETURNING
    *;

-- name: GetSessionByID :one
SELECT *
FROM
    sessions
WHERE
    id = $1;

-- name: UpdateSession :one
UPDATE sessions
SET
    payload = $1,
    updated_at = $2,
    expires_at = $3
WHERE
    id = $4
RETURNING
    *;

-- name: DeleteSessionByID :exec
DELETE FROM sessions
WHERE
    id = $1;

-- name: DeleteAllSessionsForUser :exec
DELETE FROM sessions
WHERE
    user_id = $1;

-- name: DeleteOtherSessionsForUser :exec
DELETE FROM sessions
WHERE
    user_id = $1
    AND id != $2;
