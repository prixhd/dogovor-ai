-- +goose Up
-- AI spending per day, task and model: requests, tokens and cost. No users
-- and no texts — only what is needed for the monthly limits and statistics.
CREATE TABLE ai_usage_daily (
    day               date   NOT NULL,
    task              text   NOT NULL,
    provider          text   NOT NULL,
    model             text   NOT NULL,
    requests          int    NOT NULL DEFAULT 0,
    prompt_tokens     bigint NOT NULL DEFAULT 0,
    completion_tokens bigint NOT NULL DEFAULT 0,
    cost_kopecks      bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (day, task, provider, model)
);

-- +goose Down
DROP TABLE ai_usage_daily;
