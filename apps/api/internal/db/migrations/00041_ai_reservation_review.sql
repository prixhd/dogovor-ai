-- +goose Up
ALTER TABLE ai_budget_reservations
 ADD COLUMN started_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN task text NOT NULL DEFAULT 'unknown',
 ADD COLUMN provider text NOT NULL DEFAULT 'unknown',
 ADD COLUMN model text NOT NULL DEFAULT 'unknown';

CREATE TABLE ai_budget_reviews (
 reservation_id uuid PRIMARY KEY,
 settled_at timestamptz NOT NULL DEFAULT now(),
 settled_by text NOT NULL DEFAULT session_user,
 day date NOT NULL,
 reserved_tokens bigint NOT NULL,
 reserved_cost_kopecks bigint NOT NULL,
 prompt_tokens bigint NOT NULL,
 completion_tokens bigint NOT NULL,
 cost_kopecks bigint NOT NULL
);

-- Operator only. Invoke after comparing the specific reservation with billing.
-- +goose StatementBegin
CREATE FUNCTION reconcile_ai_reservation(rid uuid, prompt bigint, completion bigint, cost bigint)
RETURNS boolean LANGUAGE plpgsql STRICT AS $$
DECLARE r ai_budget_reservations%ROWTYPE;
BEGIN
 IF least(prompt,completion,cost)<0 THEN RAISE EXCEPTION 'negative usage'; END IF;
 PERFORM pg_advisory_xact_lock(7302101);
 DELETE FROM ai_budget_reservations WHERE id=rid AND started_at<=now()-interval '15 minutes' RETURNING * INTO r;
 IF NOT FOUND THEN RETURN false; END IF;
 INSERT INTO ai_budget_reviews(reservation_id,day,reserved_tokens,reserved_cost_kopecks,prompt_tokens,completion_tokens,cost_kopecks)
 VALUES(r.id,r.day,r.tokens,r.cost_kopecks,prompt,completion,cost);
 INSERT INTO ai_usage_daily(day,task,provider,model,requests,prompt_tokens,completion_tokens,cost_kopecks)
 VALUES(r.day,r.task,r.provider,r.model,1,prompt,completion,cost)
 ON CONFLICT(day,task,provider,model) DO UPDATE SET
 requests=ai_usage_daily.requests+1,prompt_tokens=ai_usage_daily.prompt_tokens+excluded.prompt_tokens,
 completion_tokens=ai_usage_daily.completion_tokens+excluded.completion_tokens,
 cost_kopecks=ai_usage_daily.cost_kopecks+excluded.cost_kopecks;
 RETURN true;
END $$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION reconcile_ai_reservation(uuid,bigint,bigint,bigint) FROM PUBLIC;

-- +goose Down
DROP FUNCTION reconcile_ai_reservation(uuid,bigint,bigint,bigint);
DROP TABLE ai_budget_reviews;
ALTER TABLE ai_budget_reservations DROP COLUMN started_at,DROP COLUMN task,DROP COLUMN provider,DROP COLUMN model;
