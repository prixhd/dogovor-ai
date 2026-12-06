-- +goose Up
-- Help widget (05.12): requests get a topic (lawyer / support) and the answer
-- to the widget's second question (category). A guest may write to support:
-- the request has no owner and keeps the guest's email, an AES-GCM
-- ciphertext, for the reply. A guest never writes to the lawyer and never
-- attaches a document; a support request never has a document.
ALTER TABLE lawyer_requests
    ADD COLUMN topic text NOT NULL DEFAULT 'lawyer' CHECK (topic IN ('lawyer', 'support')),
    ADD COLUMN category text NOT NULL DEFAULT 'document_chat',
    ADD COLUMN guest_email_enc bytea,
    ALTER COLUMN user_id DROP NOT NULL,
    ADD CONSTRAINT lawyer_requests_guest CHECK (user_id IS NOT NULL OR (topic = 'support' AND guest_email_enc IS NOT NULL AND document_id IS NULL)),
    ADD CONSTRAINT lawyer_requests_support_no_doc CHECK (topic = 'lawyer' OR document_id IS NULL);
CREATE INDEX lawyer_requests_topic ON lawyer_requests (topic, updated_at DESC);

-- Mail about a request (the guest's reply, the staff notice fallback): the
-- job names the request; the address and text are read when it is sent.
ALTER TABLE mail_jobs ADD COLUMN request_id uuid REFERENCES lawyer_requests(id) ON DELETE CASCADE;
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover', 'lawyer_reply', 'support_reply', 'staff_notice'));

-- +goose Down
-- Before 00018 every request was a lawyer request: dropping topic would turn
-- signed-in users' support requests into lawyer requests. Stop instead and
-- leave them to the operator (move or delete by hand); nothing is deleted
-- here but guest requests, which cannot exist without 00018.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lawyer_requests WHERE topic = 'support' AND user_id IS NOT NULL) THEN
        RAISE EXCEPTION 'rollback of 00018: signed-in users have support requests; move or delete them by hand first';
    END IF;
END
$$;
-- +goose StatementEnd
DELETE FROM mail_jobs WHERE kind IN ('support_reply', 'staff_notice');
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover', 'lawyer_reply'));
ALTER TABLE mail_jobs DROP COLUMN request_id;
DELETE FROM lawyer_requests WHERE user_id IS NULL;
DROP INDEX lawyer_requests_topic;
ALTER TABLE lawyer_requests
    DROP CONSTRAINT lawyer_requests_support_no_doc,
    DROP CONSTRAINT lawyer_requests_guest,
    ALTER COLUMN user_id SET NOT NULL,
    DROP COLUMN guest_email_enc,
    DROP COLUMN category,
    DROP COLUMN topic;
