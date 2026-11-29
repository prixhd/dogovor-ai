-- +goose Up
-- Bank of Russia key rates for the art. 395 calculator. Seeded once from
-- knowledge/key-rates.json; afterwards the admin keeps them up to date.
CREATE TABLE key_rates (
    start_date date PRIMARY KEY,
    rate_bp    int  NOT NULL CHECK (rate_bp BETWEEN 0 AND 10000),
    updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE key_rates;
