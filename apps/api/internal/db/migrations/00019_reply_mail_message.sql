-- +goose Up
-- A reply mailed to a guest names its own message: two quick replies (or a
-- retry after a second one) each send the text that was written, not the
-- latest one.
ALTER TABLE mail_jobs ADD COLUMN message_id bigint REFERENCES lawyer_messages(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE mail_jobs DROP COLUMN message_id;
