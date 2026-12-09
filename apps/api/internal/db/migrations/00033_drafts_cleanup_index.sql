-- +goose Up
-- The daily cleanup deletes drafts unchanged for 30 days (owner, 09.12).
CREATE INDEX documents_draft_updated ON documents (updated_at) WHERE draft;

-- +goose Down
DROP INDEX documents_draft_updated;
