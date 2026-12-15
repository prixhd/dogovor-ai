-- +goose Up
CREATE TABLE ai_budget_reservations (
    id uuid PRIMARY KEY,
    day date NOT NULL,
    tokens bigint NOT NULL,
    cost_kopecks bigint NOT NULL
);
CREATE INDEX ai_budget_reservations_day ON ai_budget_reservations (day);

-- +goose Down
DROP TABLE ai_budget_reservations;
