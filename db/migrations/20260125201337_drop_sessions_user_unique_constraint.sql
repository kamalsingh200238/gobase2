-- migrate:up
DROP INDEX IF EXISTS idx_sessions_users;

-- migrate:down
CREATE UNIQUE INDEX idx_sessions_users ON sessions (user_id);
