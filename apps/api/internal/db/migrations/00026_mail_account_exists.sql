-- +goose Up
-- Sign-up with a taken address (audit 09.12): the owner gets «you already
-- have an account» instead of the form telling the visitor.
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'account_exists', 'yandex_linked', 'yandex_takeover', 'lawyer_reply', 'support_reply', 'staff_notice'));

-- +goose Down
DELETE FROM mail_jobs WHERE kind = 'account_exists';
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check
    CHECK (kind IN ('verify', 'reset', 'yandex_linked', 'yandex_takeover', 'lawyer_reply', 'support_reply', 'staff_notice'));
