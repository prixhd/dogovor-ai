-- +goose Up
ALTER TABLE users ADD COLUMN history_generation bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN history_generation;
