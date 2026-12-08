-- +goose Up
-- Account email and name at rest (09.12, deferred from group A): sealed
-- with DATA_KEY like documents. Sign-in finds an account by email_hash, an
-- HMAC of the normalized address under a key derived from DATA_KEY, so the
-- database alone cannot tell which addresses are registered. Older rows keep
-- the plain columns until the API moves them on start (EncryptLegacy).
ALTER TABLE users ADD COLUMN email_hash bytea UNIQUE;
ALTER TABLE users ADD COLUMN email_enc bytea;
ALTER TABLE users ADD COLUMN name_enc bytea;
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;

-- +goose Down
-- Down needs the rows decrypted first; it only restores the schema when no
-- row has been moved yet (a moved row has no plain email).
ALTER TABLE users ALTER COLUMN email SET NOT NULL;
ALTER TABLE users DROP COLUMN name_enc;
ALTER TABLE users DROP COLUMN email_enc;
ALTER TABLE users DROP COLUMN email_hash;
