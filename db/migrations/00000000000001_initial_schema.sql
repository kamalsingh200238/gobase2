-- migrate:up
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    full_name text NOT NULL,
    email text UNIQUE NOT NULL,
    password_hash text NOT NULL,
    email_verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_users_id ON users (id);

CREATE TABLE sessions (
    id text PRIMARY KEY,
    user_id uuid REFERENCES users (id) ON DELETE CASCADE,
    ip_address text,
    user_agent text,
    payload text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX idx_sessions_id ON sessions (id);

CREATE TABLE remember_tokens (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_remember_tokens_token_hash ON remember_tokens (token_hash);
CREATE INDEX idx_remember_tokens_user_id ON remember_tokens (user_id);

CREATE TABLE password_reset_tokens (
    token_hash text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- migrate:down
DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS remember_tokens;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
