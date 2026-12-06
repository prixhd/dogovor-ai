-- +goose Up
-- The state duty rates the calculator, the AI chat and the payment slip
-- count by (one row). ours: what the site counts by; seen: what the daily
-- check last read on the arbitration court's calculator (its scale and
-- fixed sums), shown to an admin, who applies it. Seeded with the rates of
-- Federal Law No. 259-FZ (internal/calc/rates_default.json; a test keeps
-- the two equal). Courts of general jurisdiction are not on the court's
-- calculator: their rates change by a migration.
CREATE TABLE duty_rates (
    id           text PRIMARY KEY DEFAULT 'current' CHECK (id = 'current'),
    ours         jsonb NOT NULL,
    seen         jsonb,
    status       text NOT NULL DEFAULT 'ok' CHECK (status IN ('ok', 'mismatch', 'check_failed')),
    fail_count   int NOT NULL DEFAULT 0,
    checked_at   timestamptz,
    matched_at   timestamptz,
    confirmed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    confirmed_at timestamptz
);

INSERT INTO duty_rates (ours) VALUES ('{"general": {"bands": [{"upTo": 100000, "base": 4000, "over": 0, "rate": 0}, {"upTo": 300000, "base": 4000, "over": 100000, "rate": 0.03}, {"upTo": 500000, "base": 10000, "over": 300000, "rate": 0.025}, {"upTo": 1000000, "base": 15000, "over": 500000, "rate": 0.02}, {"upTo": 3000000, "base": 25000, "over": 1000000, "rate": 0.01}, {"upTo": 8000000, "base": 45000, "over": 3000000, "rate": 0.007}, {"upTo": 24000000, "base": 80000, "over": 8000000, "rate": 0.0035}, {"upTo": 50000000, "base": 136000, "over": 24000000, "rate": 0.003}, {"upTo": 100000000, "base": 214000, "over": 50000000, "rate": 0.002}, {"upTo": null, "base": 314000, "over": 100000000, "rate": 0.0015}], "cap": 900000, "orderFloor": 0, "orderShare": 0.5, "writShare": 0.3}, "arbitration": {"bands": [{"upTo": 100000, "base": 10000, "over": 0, "rate": 0}, {"upTo": 1000000, "base": 10000, "over": 100000, "rate": 0.05}, {"upTo": 10000000, "base": 55000, "over": 1000000, "rate": 0.03}, {"upTo": 50000000, "base": 325000, "over": 10000000, "rate": 0.01}, {"upTo": null, "base": 725000, "over": 50000000, "rate": 0.005}], "cap": 10000000, "orderFloor": 8000, "orderShare": 0.5, "writShare": 0.3}, "fixed": {"appeal": {"person": 10000, "org": 30000}, "cassation": {"person": 20000, "org": 50000}, "supreme": {"person": 30000, "org": 80000}, "nonproperty": {"person": 15000, "org": 50000}}}');

-- +goose Down
DROP TABLE duty_rates;
