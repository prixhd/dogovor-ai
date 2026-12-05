-- +goose Up
-- When the requisites last matched the court's slip: the payment slip shows
-- this date («Реквизиты сверены …»), not the time of a failed check.
ALTER TABLE duty_requisites ADD COLUMN matched_at timestamptz;

-- +goose Down
ALTER TABLE duty_requisites DROP COLUMN matched_at;
