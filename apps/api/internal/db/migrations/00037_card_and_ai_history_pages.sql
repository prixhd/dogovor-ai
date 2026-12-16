-- +goose Up
CREATE INDEX parties_owner_page_idx ON parties (owner_id, updated_at DESC, id DESC);
CREATE INDEX ai_conversations_owner_page_idx ON ai_conversations (owner_id, updated_at DESC, id DESC);
DROP INDEX parties_owner_idx;
DROP INDEX ai_conversations_owner_idx;

-- +goose Down
CREATE INDEX parties_owner_idx ON parties (owner_id);
CREATE INDEX ai_conversations_owner_idx ON ai_conversations (owner_id, updated_at DESC);
DROP INDEX parties_owner_page_idx;
DROP INDEX ai_conversations_owner_page_idx;
