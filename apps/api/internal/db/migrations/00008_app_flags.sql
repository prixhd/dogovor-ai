-- +goose Up
-- One-time actions (e.g. seeding key rates) remember that they ran, so an
-- admin who later empties a table does not get it silently refilled.
CREATE TABLE app_flags (
    key        text PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);
-- Databases seeded before this migration count as seeded.
INSERT INTO app_flags (key) SELECT 'key_rates_seeded' WHERE EXISTS (SELECT 1 FROM key_rates);

-- +goose Down
DROP TABLE app_flags;
