-- +goose Up
CREATE TABLE refresh_sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,

    CONSTRAINT refresh_sessions_token_hash_unique UNIQUE (refresh_token_hash),
    CONSTRAINT refresh_sessions_token_hash_length CHECK (octet_length(refresh_token_hash) = 32),
    CONSTRAINT refresh_sessions_expiration_after_creation CHECK (expires_at > created_at)
);

CREATE INDEX refresh_sessions_user_id_idx ON refresh_sessions (user_id);
CREATE INDEX refresh_sessions_expires_at_idx ON refresh_sessions (expires_at);

-- +goose Down
DROP TABLE refresh_sessions;
