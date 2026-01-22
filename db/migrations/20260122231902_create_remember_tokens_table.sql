-- migrate:up
CREATE TABLE remember_tokens (
    id uuid PRIMARY KEY DEFAULT generate_uuid_v7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);

CREATE INDEX idx_remember_tokens_token_hash ON remember_tokens (token_hash);
CREATE INDEX idx_remember_tokens_user_id ON remember_tokens (user_id);

-- migrate:down
DROP TABLE IF EXISTS remember_tokens;
