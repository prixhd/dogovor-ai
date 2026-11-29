-- +goose Up
-- Encrypted copies of user content (AES-GCM, key DATA_KEY, sealed by the app).
-- The API moves old rows into these columns on start and empties the plain
-- ones; a later migration drops the plain columns.
ALTER TABLE parties ADD COLUMN data_enc bytea;

ALTER TABLE documents ADD COLUMN data_enc bytea;
ALTER TABLE documents ADD COLUMN edits_enc bytea;
ALTER TABLE documents ADD COLUMN body_enc bytea;
ALTER TABLE documents ADD COLUMN findings_enc bytea;
ALTER TABLE documents ADD COLUMN decisions_enc bytea;

-- Rows still waiting to be encrypted (startup pass).
CREATE INDEX parties_legacy_idx ON parties (id) WHERE data_enc IS NULL;
CREATE INDEX documents_legacy_idx ON documents (id) WHERE data_enc IS NULL;

-- +goose Down
DROP INDEX documents_legacy_idx;
DROP INDEX parties_legacy_idx;
ALTER TABLE documents DROP COLUMN decisions_enc;
ALTER TABLE documents DROP COLUMN findings_enc;
ALTER TABLE documents DROP COLUMN body_enc;
ALTER TABLE documents DROP COLUMN edits_enc;
ALTER TABLE documents DROP COLUMN data_enc;
ALTER TABLE parties DROP COLUMN data_enc;
