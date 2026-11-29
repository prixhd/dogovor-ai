-- +goose Up
-- A contract check is a template-less document (paragraphs in body) with the
-- risks found by AI and the user's decision on each of them.
ALTER TABLE documents ADD COLUMN check_findings jsonb;
ALTER TABLE documents ADD COLUMN check_decisions jsonb;

ALTER TABLE ai_conversations DROP CONSTRAINT ai_conversations_kind_check;
ALTER TABLE ai_conversations ADD CONSTRAINT ai_conversations_kind_check CHECK (kind IN ('chat', 'draft', 'check'));

-- +goose Down
DELETE FROM ai_conversations WHERE kind = 'check';
ALTER TABLE ai_conversations DROP CONSTRAINT ai_conversations_kind_check;
ALTER TABLE ai_conversations ADD CONSTRAINT ai_conversations_kind_check CHECK (kind IN ('chat', 'draft'));
ALTER TABLE documents DROP COLUMN check_decisions;
ALTER TABLE documents DROP COLUMN check_findings;
