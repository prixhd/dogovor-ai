-- +goose Up
-- A known value sealed with each encryption key: the API refuses to start
-- when the configured key cannot open it (a wrong DATA_KEY would otherwise
-- leave the database encrypted under two keys).
CREATE TABLE key_checks (
    name       text PRIMARY KEY,
    sealed     bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE key_checks;
