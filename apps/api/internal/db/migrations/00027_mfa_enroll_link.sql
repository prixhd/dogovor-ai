-- +goose Up
-- First 2FA enrolment of staff needs a one-time link sent to their email
-- (audit 09.12): a password alone must not let someone enrol their own app.
ALTER TABLE email_tokens DROP CONSTRAINT email_tokens_kind_check;
ALTER TABLE email_tokens ADD CONSTRAINT email_tokens_kind_check CHECK (kind IN ('verify', 'reset', 'mfa_enroll'));
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'account_exists', 'mfa_enroll', 'yandex_linked', 'yandex_takeover', 'lawyer_reply', 'support_reply', 'staff_notice'));

-- +goose Down
DELETE FROM mail_jobs WHERE kind = 'mfa_enroll';
DELETE FROM email_tokens WHERE kind = 'mfa_enroll';
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'account_exists', 'yandex_linked', 'yandex_takeover', 'lawyer_reply', 'support_reply', 'staff_notice'));
ALTER TABLE email_tokens DROP CONSTRAINT email_tokens_kind_check;
ALTER TABLE email_tokens ADD CONSTRAINT email_tokens_kind_check CHECK (kind IN ('verify', 'reset'));
