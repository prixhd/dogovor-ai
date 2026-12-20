-- +goose Up
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check CHECK (kind IN
 ('verify','reset','account_exists','mfa_enroll','yandex_linked','yandex_takeover','lawyer_reply','support_reply','staff_notice','closing_warning'));
ALTER TABLE mail_jobs ADD COLUMN warning_version timestamptz,
 ADD CONSTRAINT warning_target CHECK (kind <> 'closing_warning' OR (request_id IS NOT NULL AND warning_version IS NOT NULL));
CREATE UNIQUE INDEX one_closing_warning ON mail_jobs(request_id,warning_version) WHERE kind='closing_warning';

-- +goose Down
DELETE FROM mail_jobs WHERE kind='closing_warning';
ALTER TABLE mail_jobs DROP CONSTRAINT mail_jobs_kind_check, DROP COLUMN warning_version;
ALTER TABLE mail_jobs ADD CONSTRAINT mail_jobs_kind_check CHECK (kind IN
 ('verify','reset','account_exists','mfa_enroll','yandex_linked','yandex_takeover','lawyer_reply','support_reply','staff_notice'));
