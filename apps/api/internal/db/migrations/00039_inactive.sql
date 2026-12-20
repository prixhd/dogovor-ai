-- +goose Up
-- Existing users get a full grace period. Expiring sessions are not an
-- authoritative record of past activity.
ALTER TABLE users
    ADD COLUMN active_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN inactive_stage smallint NOT NULL DEFAULT 0 CHECK (inactive_stage BETWEEN 0 AND 3),
    ADD COLUMN inactive_sent_at timestamptz,
    ADD COLUMN inactive_failed_at timestamptz,
    ADD COLUMN inactive_delivery_verified boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT verified_after_warnings CHECK (NOT inactive_delivery_verified OR inactive_stage = 3);
CREATE INDEX users_active_at ON users(active_at) WHERE role = 'user';

-- +goose StatementBegin
CREATE FUNCTION mark_account_active() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE users SET active_at = greatest(active_at, now()), inactive_stage = 0,
        inactive_sent_at = NULL, inactive_failed_at = NULL, inactive_delivery_verified = false
        WHERE id = NEW.user_id;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER mark_account_active AFTER INSERT OR UPDATE OF last_seen_at ON sessions
    FOR EACH ROW EXECUTE FUNCTION mark_account_active();

-- +goose Down
DROP TRIGGER mark_account_active ON sessions;
DROP FUNCTION mark_account_active();
DROP INDEX users_active_at;
ALTER TABLE users DROP COLUMN active_at, DROP COLUMN inactive_stage, DROP COLUMN inactive_sent_at,
    DROP COLUMN inactive_failed_at, DROP COLUMN inactive_delivery_verified;
