-- +goose Up
-- Email queue shared by all API instances. A row says which email to send to
-- whom (user id) — never the address, the text or the link: the message is
-- built when it is sent. A reset job for an unknown address has no user and
-- is dropped by the sender. Sent jobs are deleted; failed ones are kept for
-- 7 days with the kind of error only.
CREATE TABLE mail_jobs (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    queue        text        NOT NULL DEFAULT 'main',
    kind         text        NOT NULL CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover')),
    user_id      uuid        REFERENCES users(id) ON DELETE CASCADE,
    run_at       timestamptz NOT NULL DEFAULT now(),
    locked_until timestamptz,
    attempts     int         NOT NULL DEFAULT 0,
    last_error   text,
    failed_at    timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mail_jobs_due ON mail_jobs (queue, run_at) WHERE failed_at IS NULL;
CREATE INDEX mail_jobs_user ON mail_jobs (user_id);

-- +goose Down
DROP TABLE mail_jobs;
