-- +goose Up
-- Requests to the site's lawyer («Наш юрист»): a snapshot of the document the
-- user chose to send and the conversation. The snapshot and every message are
-- AES-GCM ciphertexts bound to the owner, column and request (like documents).
-- Only the owner and admins can read them. Deleting the source document keeps
-- the snapshot; deleting the request or the account removes everything.
CREATE TABLE lawyer_requests (
    id               uuid PRIMARY KEY,
    user_id          uuid        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document_id      uuid        REFERENCES documents(id) ON DELETE SET NULL,
    template_slug    text        NOT NULL,
    template_version int         NOT NULL,
    title            text        NOT NULL,
    data_enc         bytea       NOT NULL,
    edits_enc        bytea       NOT NULL,
    complete         boolean     NOT NULL,
    status           text        NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'answered', 'closed')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
-- One request still open per saved document.
CREATE UNIQUE INDEX lawyer_requests_open_doc ON lawyer_requests (user_id, document_id)
    WHERE status <> 'closed' AND document_id IS NOT NULL;
CREATE INDEX lawyer_requests_user ON lawyer_requests (user_id, updated_at DESC);
CREATE INDEX lawyer_requests_status ON lawyer_requests (status, updated_at DESC);

CREATE TABLE lawyer_messages (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id uuid        NOT NULL REFERENCES lawyer_requests(id) ON DELETE CASCADE,
    author     text        NOT NULL CHECK (author IN ('user', 'staff')),
    staff_id   uuid        REFERENCES users(id) ON DELETE SET NULL,
    text_enc   bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX lawyer_messages_request ON lawyer_messages (request_id, id);

-- «Юрист ответил» email.
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover', 'lawyer_reply'));

-- +goose Down
DELETE FROM mail_jobs WHERE kind = 'lawyer_reply';
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover'));
DROP TABLE lawyer_messages;
DROP TABLE lawyer_requests;
