#!/bin/bash
# All databases and keys belong to this isolated drill. No published ports.
set -euo pipefail
cd "$(dirname "$0")/.."
prefix="ledger-$$-$RANDOM"
archive="$prefix-archive"
source_db="$prefix-source"
target="$prefix-target"
ops="$prefix-ops"
tmp=$(mktemp -d)
cleanup() {
  docker rm -fv "$archive" "$source_db" "$target" "$ops" >/dev/null 2>&1 || true
  docker network rm "$prefix" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT

docker network create --internal "$prefix" >/dev/null
printf '[erasure_writer]\nhost=%s\ndbname=postgres\nsslmode=disable\n' "$archive" > "$tmp/service"
chmod 644 "$tmp/service"
start() {
  docker run -d --name "$1" --network "$prefix" -e POSTGRES_HOST_AUTH_METHOD=trust \
    -e PGSERVICEFILE=/service -v "$tmp/service:/service:ro" -v "$PWD:/ops:ro" postgres:16-alpine >/dev/null
  docker exec "$1" sh -ec 'for i in $(seq 1 40); do pg_isready -qh 127.0.0.1 -U postgres && exit 0; sleep 1; done; exit 1'
}
sql() { local container=$1; shift; docker exec -i "$container" psql -XqAt -v ON_ERROR_STOP=1 -U postgres "$@"; }
reject() { if "$@" >"$tmp/rejected" 2>&1; then echo "unexpected success: $1" >&2; exit 1; fi; }
start "$archive"
start "$source_db"
if [[ -n ${OPS_TEST_IMAGE:-} ]]; then
  docker run -d --name "$ops" --network "$prefix" -v "$PWD:/ops:ro" \
    -e PGUSER=postgres -e LEDGER_MODE=independent --entrypoint sleep "$OPS_TEST_IMAGE" 600 >/dev/null
fi
sql "$archive" -c 'CREATE ROLE erasure_writer LOGIN' -f /ops/ledger/independent.sql
sql "$source_db" -c 'CREATE DATABASE app_test'
for f in ../../apps/api/internal/db/migrations/*.sql; do
  sed '/^-- +goose Down/,$d' "$f"
  echo
done | sql "$source_db" -d app_test
primary() { sql "$source_db" -d app_test "$@"; }
primary <<'SQL'
CREATE ROLE dogovor_app;
GRANT SELECT,DELETE ON documents TO dogovor_app;
INSERT INTO users(id,email) VALUES ('00000000-0000-0000-0000-000000000001','fixture@example.test');
INSERT INTO documents(id,owner_id,template_slug,template_version,title)
 SELECT gen_random_uuid(),id,'fixture',1,unnest(ARRAY['before','remove','keep','rollback']) FROM users;
INSERT INTO users(id,email) VALUES ('00000000-0000-0000-0000-000000000002','removed@example.test');
INSERT INTO documents(id,owner_id,template_slug,template_version,title)
 SELECT gen_random_uuid(),id,'fixture',1,'cascade' FROM users WHERE email='removed@example.test';
INSERT INTO lawyer_requests(id,user_id,template_slug,template_version,title,data_enc,edits_enc,complete)
 SELECT gen_random_uuid(),id,'fixture',1,'fixture','','',false FROM users WHERE email='fixture@example.test';
INSERT INTO mail_jobs(kind,request_id,locked_until) SELECT 'staff_notice',id,now()+interval '1 minute' FROM lawyer_requests;
INSERT INTO mail_jobs(kind,request_id,warning_version) SELECT 'closing_warning',id,updated_at FROM lawyer_requests;
INSERT INTO mail_jobs(kind) VALUES ('reset'),('mfa_enroll');
DELETE FROM documents WHERE title='before';
SQL
primary -f /ops/ledger/attach.sql -f /ops/ledger/check.sql
[[ $(sql "$archive" -c 'SELECT entries FROM erasure.state') == 1 ]]
reject sql "$archive" -c 'SET ROLE erasure_writer; DELETE FROM erasure.events'
if [[ -n ${OPS_TEST_IMAGE:-} ]]; then
  docker exec -e PGHOST="$source_db" -e PGDATABASE=app_test "$ops" bash -ec '
    age-keygen -o /tmp/key 2>/dev/null
    export BACKUP_AGE_RECIPIENT=$(age-keygen -y /tmp/key)
    bash /ops/backup.sh'
fi
docker exec "$source_db" pg_dump -U postgres -Fc --no-owner app_test >"$tmp/backup"
primary -c "BEGIN; DELETE FROM documents WHERE title='rollback'; ROLLBACK;"
primary -c "SET ROLE dogovor_app; DELETE FROM documents WHERE title='remove'; RESET ROLE;" -f /ops/ledger/check.sql
[[ $(sql "$archive" -c 'SELECT entries FROM erasure.state') == 2 ]]
primary -c "DELETE FROM users WHERE email='removed@example.test'" -f /ops/ledger/check.sql
[[ $(sql "$archive" -c 'SELECT entries FROM erasure.state') == 4 ]]
docker stop -t 2 "$archive" >/dev/null
reject primary -c "DELETE FROM documents WHERE title='keep'"
[[ $(primary -c "SELECT count(*) FROM documents WHERE title='keep'") == 1 ]]
# Destroy the entire source container and its anonymous data volume.
docker rm -fv "$source_db" >/dev/null
start "$target"
sql "$target" -c 'CREATE ROLE dogovor_app' -c 'CREATE DATABASE restored_test'
docker exec -i "$target" pg_restore -U postgres --no-owner --exit-on-error -d restored_test <"$tmp/backup"
restored() { sql "$target" -d restored_test "$@"; }
replay() { docker exec -e PGUSER=postgres -e PGDATABASE=missing_test -e LEDGER_MODE=independent "$target" bash /ops/replay.sh restored_test; }
reject replay
docker start "$archive" >/dev/null
docker exec "$archive" sh -ec 'for i in $(seq 1 40); do pg_isready -qh 127.0.0.1 -U postgres && exit 0; sleep 1; done; exit 1'
origin=$(restored -c 'SELECT origin FROM erasure.binding')
restored -c 'UPDATE erasure.binding SET origin=gen_random_uuid()'
reject replay
restored -c "UPDATE erasure.binding SET origin='$origin'"
sql "$archive" -c 'UPDATE erasure.state SET entries=entries+1'
reject replay
sql "$archive" -c 'UPDATE erasure.state SET entries=entries-1'
[[ $(restored -c 'SELECT count(*) FROM documents') == 4 ]]
if [[ -n ${OPS_TEST_IMAGE:-} ]]; then
  docker exec -e PGHOST="$target" -e PGDATABASE=missing_test -e AGE_IDENTITY=/tmp/key "$ops" \
    bash -ec 'bash /ops/restore.sh /backups/dogovor-*.dump.age encrypted_test'
  [[ $(sql "$target" -d encrypted_test -c "SELECT string_agg(title,',' ORDER BY title) FROM documents") == keep,rollback ]]
  [[ $(sql "$target" -d encrypted_test -c 'SELECT count(*) FROM users') == 1 ]]
fi
replay
replay
[[ $(restored -c "SELECT string_agg(title,',' ORDER BY title) FROM documents") == keep,rollback ]]
[[ $(restored -c 'SELECT count(*) FROM mail_jobs') == 2 ]]
[[ $(restored -c "SELECT count(*) FROM mail_jobs WHERE failed_at IS NOT NULL AND locked_until IS NULL AND last_error='restore_review'") == 2 ]]
restored -f /ops/ledger/check.sql
restored -c "DELETE FROM documents WHERE title='rollback'"
[[ $(sql "$archive" -c 'SELECT entries FROM erasure.state') == 5 ]]
echo "independent recovery passed in ${SECONDS}s"
