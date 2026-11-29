-- +goose Up
-- Address confirmation and consent. Accounts made before this release are
-- test accounts and count as confirmed; Yandex sign-ins are confirmed by Yandex.
ALTER TABLE users ADD COLUMN email_verified_at timestamptz;
ALTER TABLE users ADD COLUMN terms_accepted_at timestamptz;
UPDATE users SET email_verified_at = created_at;

-- One-time links sent by email: confirm the address, reset the password.
-- Only the SHA-256 of the token is stored.
CREATE TABLE email_tokens (
    token_hash  bytea PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('verify', 'reset')),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_tokens_user_idx ON email_tokens (user_id, kind);

-- Expired sessions are removed by the hourly cleanup.
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- +goose Down
DROP INDEX sessions_expires_idx;
DROP TABLE email_tokens;
ALTER TABLE users DROP COLUMN terms_accepted_at;
ALTER TABLE users DROP COLUMN email_verified_at;
