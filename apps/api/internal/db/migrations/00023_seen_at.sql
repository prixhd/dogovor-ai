-- +goose Up
-- seen_at: when the check read what is in seen. A failed check moves only
-- checked_at, so an admin confirming the read they saw is not told it went
-- stale, and the match is dated by the read, not by the failed attempt.
ALTER TABLE duty_rates ADD COLUMN seen_at timestamptz;
ALTER TABLE duty_requisites ADD COLUMN seen_at timestamptz;
UPDATE duty_rates SET seen_at = coalesce(checked_at, now()) WHERE seen IS NOT NULL;
UPDATE duty_requisites SET seen_at = coalesce(checked_at, now()) WHERE seen IS NOT NULL;

-- +goose Down
ALTER TABLE duty_requisites DROP COLUMN seen_at;
ALTER TABLE duty_rates DROP COLUMN seen_at;
