-- +goose Up
-- Second factor for staff: a TOTP secret (encrypted by the app) per user.
-- enabled_at is NULL while enrolment is started but not confirmed.
CREATE TABLE user_mfa (
    user_id     uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret_enc  bytea NOT NULL,
    enabled_at  timestamptz,
    last_step   bigint NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Single-use recovery codes, stored as SHA-256 of the normalised code.
CREATE TABLE user_mfa_backup_codes (
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash  bytea NOT NULL,
    used_at    timestamptz,
    PRIMARY KEY (user_id, code_hash)
);

-- When the second factor was confirmed in this session.
ALTER TABLE sessions ADD COLUMN mfa_at timestamptz;

-- +goose Down
ALTER TABLE sessions DROP COLUMN mfa_at;
DROP TABLE user_mfa_backup_codes;
DROP TABLE user_mfa;
