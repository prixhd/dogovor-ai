-- +goose Up
-- Ratings of AI answers (owner, 09.12): no person, no address and no text,
-- only the rating, a reason from a fixed list and the cited articles known to
-- the norms base. Kept a year (daily cleanup).
CREATE TABLE ai_feedback (
    id bigserial PRIMARY KEY,
    task text NOT NULL CHECK (task IN ('chat')),
    rating smallint NOT NULL CHECK (rating IN (-1, 1)),
    reason text NOT NULL DEFAULT '' CHECK (reason IN ('', 'wrong', 'no_norms', 'refused', 'unclear', 'other')),
    norms text[] NOT NULL DEFAULT '{}' CHECK (cardinality(norms) <= 5),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_feedback_created ON ai_feedback (created_at);

-- +goose Down
DROP TABLE ai_feedback;
