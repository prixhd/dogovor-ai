-- +goose Up
-- Staff sessions end after 12 hours or 2 hours without activity (audit
-- 09.12); last_seen_at records the activity.
ALTER TABLE sessions ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE sessions DROP COLUMN last_seen_at;
