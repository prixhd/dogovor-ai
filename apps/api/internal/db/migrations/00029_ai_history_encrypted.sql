-- +goose Up
-- AI history at rest (audit 09.12): message text and conversation titles
-- (the first question) are sealed with DATA_KEY like documents. Older rows
-- keep the plain columns until they are read and are not rewritten here.
ALTER TABLE ai_messages ADD COLUMN content_enc bytea;
ALTER TABLE ai_conversations ADD COLUMN title_enc bytea;

-- +goose Down
ALTER TABLE ai_messages DROP COLUMN content_enc;
ALTER TABLE ai_conversations DROP COLUMN title_enc;
