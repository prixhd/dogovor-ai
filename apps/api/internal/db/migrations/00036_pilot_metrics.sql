-- +goose Up
CREATE INDEX users_created_page ON users (created_at DESC, id DESC);

ALTER TABLE documents
    ADD COLUMN pilot_source text CHECK (pilot_source IN ('template', 'ai_suggestion', 'ai_draft')),
    ADD COLUMN pilot_ready_at timestamptz,
    ADD COLUMN pilot_exported_at timestamptz;

CREATE INDEX documents_pilot_created ON documents (created_at) WHERE pilot_source IS NOT NULL;

-- +goose Down
DROP INDEX documents_pilot_created;
ALTER TABLE documents DROP COLUMN pilot_exported_at, DROP COLUMN pilot_ready_at, DROP COLUMN pilot_source;
DROP INDEX users_created_page;
