#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
id=$(docker run --rm --network none -d -e POSTGRES_HOST_AUTH_METHOD=trust -v "$PWD/replay.sh:/replay.sh:ro" postgres:16-alpine)
trap 'docker stop "$id" >/dev/null' EXIT
docker exec -i -e PGUSER=postgres -e PGDATABASE=source_test "$id" bash -se <<'TEST'
for i in {1..30}; do pg_isready -h 127.0.0.1 -d postgres && break; sleep 1; done
createdb source_test
createdb target_test
for db in source_test target_test; do
  psql -v ON_ERROR_STOP=1 -d "$db" -c 'CREATE TABLE deletion_ledger(kind text,target_id uuid,deleted_at timestamptz)'
done
for table in users parties documents lawyer_requests ai_conversations sessions email_tokens guest_erasure; do
  psql -v ON_ERROR_STOP=1 -d target_test -c "CREATE TABLE $table(id uuid); INSERT INTO $table VALUES ('00000000-0000-0000-0000-000000000001'),(gen_random_uuid())"
done
psql -d target_test -v ON_ERROR_STOP=1 -c 'CREATE TABLE usage_counters(subject text); ALTER TABLE users ADD COLUMN active_at timestamptz, ADD COLUMN inactive_stage int, ADD COLUMN inactive_sent_at timestamptz, ADD COLUMN inactive_failed_at timestamptz, ADD COLUMN inactive_delivery_verified boolean'
psql -v ON_ERROR_STOP=1 -c "INSERT INTO deletion_ledger SELECT unnest(array['users','parties','documents','lawyer_requests','ai_conversations']), '00000000-0000-0000-0000-000000000001', now()"
psql -d target_test -v ON_ERROR_STOP=1 <<'SQL'
ALTER TABLE lawyer_requests ADD PRIMARY KEY(id);
CREATE TABLE mail_jobs(kind text NOT NULL,request_id uuid REFERENCES lawyer_requests(id) ON DELETE CASCADE,
 failed_at timestamptz, locked_until timestamptz,last_error text);
INSERT INTO mail_jobs(kind) VALUES ('reset'),('verify'),('mfa_enroll');
INSERT INTO mail_jobs(kind,request_id,locked_until)
 SELECT unnest(array['lawyer_reply','support_reply','staff_notice','closing_warning']),id,now() FROM lawyer_requests;
SQL
if bash /replay.sh source_test; then exit 1; fi
if LEDGER_MODE=independent bash /replay.sh target_test; then exit 1; fi
bash /replay.sh target_test
bash /replay.sh target_test
for table in users parties documents lawyer_requests ai_conversations; do
  [[ $(psql -d target_test -Atc "SELECT count(*) FROM $table") == 1 ]]
done
for table in sessions email_tokens guest_erasure; do
  [[ $(psql -d target_test -Atc "SELECT count(*) FROM $table") == 0 ]]
done
[[ $(psql -d target_test -Atc 'SELECT count(*) FROM deletion_ledger') == 5 ]]
[[ $(psql -d target_test -Atc 'SELECT count(*) FROM mail_jobs') == 4 ]]
[[ $(psql -d target_test -Atc "SELECT count(DISTINCT kind) FROM mail_jobs WHERE failed_at IS NOT NULL AND locked_until IS NULL AND last_error='restore_review'") == 4 ]]
TEST
echo 'replay tests passed'
