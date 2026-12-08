-- +goose Up
-- Titles at rest: document, card and lawyer request titles are sealed with
-- DATA_KEY like the rest of their content. New rows keep '' in the plain
-- column; older rows are moved by EncryptLegacy on start.
ALTER TABLE documents ADD COLUMN title_enc bytea;
ALTER TABLE parties ADD COLUMN title_enc bytea;
ALTER TABLE lawyer_requests ADD COLUMN title_enc bytea;

-- +goose Down
ALTER TABLE documents DROP COLUMN title_enc;
ALTER TABLE parties DROP COLUMN title_enc;
ALTER TABLE lawyer_requests DROP COLUMN title_enc;
