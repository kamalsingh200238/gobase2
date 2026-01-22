-- name: CreateSession :one
INSERT INTO
sessions (id, user_id, ip_address, user_agent, payload, last_activity, expires_at)
VALUES
($1, $2, $3, $4, $5, $6, $7)
RETURNING
    *;

-- name: GetSessionByID :one
SELECT *
FROM
    sessions
WHERE
    id = $1
    AND expires_at > now();

-- name: UpdateSession :one
UPDATE sessions
SET
    payload = $1,
    last_activity = $2,
    expires_at = $3
WHERE
    id = $4
RETURNING
    *;

-- name: DeleteSessionByID :exec
DELETE FROM sessions
WHERE
    id = $1;
