#!/bin/bash
# Disposable, offline drill. Never touch the developer's Compose project.
set -euo pipefail
cd "$(dirname "$0")/.."
prefix="recovery-$$-$RANDOM"
tmp=$(mktemp -d)
cleanup() {
  docker rm -fv "$prefix-api" "$prefix-ops" "$prefix-source" "$prefix-target" "$prefix-archive" >/dev/null 2>&1 || true
  docker network rm "$prefix" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
docker build -q -t dogovor-drill-api -f apps/api/Dockerfile .
docker build -q -t dogovor-drill-ops infra/ops
docker network create --internal "$prefix" >/dev/null
trap cleanup EXIT
SECONDS=0
printf '[erasure_writer]\nhost=%s-archive\ndbname=postgres\nsslmode=disable\n' "$prefix" > "$tmp/service"
chmod 644 "$tmp/service"
pg() {
  docker run -d --name "$prefix-$1" --network "$prefix" -e POSTGRES_HOST_AUTH_METHOD=trust \
    -e PGSERVICEFILE=/service -v "$tmp/service:/service:ro" -v "$PWD/infra/ops:/ops:ro" postgres:16-alpine >/dev/null
  docker exec "$prefix-$1" sh -ec 'for i in $(seq 1 40); do pg_isready -qh 127.0.0.1 -U postgres && exit 0; sleep 1; done; exit 1'
}
sql() { local db=$1; shift; docker exec -i "$prefix-$db" psql -XqAt -v ON_ERROR_STOP=1 -U postgres "$@"; }
ops() { docker exec -i "$prefix-ops" "$@"; }
api() {
  docker run -d --network "$prefix" --name "$prefix-api" --network-alias api \
    -e DATABASE_URL="postgres://postgres@$prefix-$1/app_test?sslmode=disable" \
    -e TEMPLATES_DIR=/app/templates -e KNOWLEDGE_DIR=/app/knowledge -e DB_MIGRATE="$2" -e LLM_PROVIDER=stub -e DATA_KEY -e MFA_KEY dogovor-drill-api >/dev/null
  ops curl --max-time 2 --retry 8 --retry-all-errors --retry-delay 1 -fs http://api:8080/readyz || {
    docker logs --tail 6 "$prefix-api"; exit 1
  }
}
get() { ops curl -fsS -b /tmp/jar "http://api:8080/$1"; }
post() {
  echo "POST $1" >&2
  ops curl -fsS -b /tmp/jar -c /tmp/jar -H 'Origin: http://localhost:3000' \
    -H 'Content-Type: application/json' -H "X-CSRF-Token: ${csrf:-}" -d "$2" "http://api:8080/$1"
}
credentials='{"email":"restore@example.test","password":"restore-test-password","consent":true}'
login() {
  post auth/login "${credentials%,*}}" >/dev/null
  csrf=$(ops awk '$6=="csrf_token" {print $7}' /tmp/jar)
  test -n "$csrf"
}
DATA_KEY=$(openssl rand -base64 32)
MFA_KEY=$(openssl rand -base64 32)
export DATA_KEY MFA_KEY
pg archive
pg source
sql archive -c 'CREATE ROLE erasure_writer LOGIN' -f /ops/ledger/independent.sql
sql source -c 'CREATE DATABASE app_test'
docker run -d --network "$prefix" --name "$prefix-ops" -e PGUSER=postgres -e LEDGER_MODE=independent \
  -e PGHOST="$prefix-source" -e PGDATABASE=app_test --entrypoint sleep dogovor-drill-ops 600 >/dev/null
api source true
sql source -d app_test -f /ops/ledger/attach.sql
post auth/register "$credentials" >/dev/null
login
sql source -d app_test -c 'UPDATE users SET email_verified_at=now()'
post parties '{"kind":"person","title":"Test","data":{"name":"Учебный Пробников"}}' >/dev/null
payload=$(python3 - <<'PY'
import json
with open('templates/testdata/zaym.json') as f:
    data = json.load(f)
data['amount'] = '4862075'
print(json.dumps(dict(templateSlug='zaym', title='Restore', data=data,
    edits=dict(inserted=[dict(id='restore', after='return-1', style='para', text='RecoveryMarker')]))))
PY
)
id=$(post documents "$payload" | python3 -c 'import json,sys,uuid; print(uuid.UUID(json.load(sys.stdin)["document"]["id"]))')
sql source -d app_test <<'SQL'
INSERT INTO users(id,email) VALUES(gen_random_uuid(),'remove@example.test');
INSERT INTO documents(id,owner_id,template_slug,template_version,title)
 SELECT gen_random_uuid(),id,'zaym',1,'remove' FROM users;
INSERT INTO ai_conversations(id,owner_id,kind,title)
 SELECT gen_random_uuid(),id,'chat',unnest(ARRAY['remove','keep']) FROM users;
INSERT INTO ai_messages(id,conversation_id,role,content) SELECT gen_random_uuid(),id,'user',title FROM ai_conversations;
SQL
image=0123456789abcdef0123456789abcdef.png
echo 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=' | docker exec -i "$prefix-api" sh -c "base64 -d > /app/uploads/$image"
get "uploads/$image" > "$tmp/original"
docker exec -u 0 "$prefix-ops" install -d -o 10001 /uploads
docker exec "$prefix-api" cat "/app/uploads/$image" | ops sh -c "cat > /uploads/$image"
ops bash -ec 'age-keygen -o /tmp/key 2>/dev/null; export BACKUP_AGE_RECIPIENT=$(age-keygen -y /tmp/key); bash /ops/backup.sh'
ops sh -ec 'rm /uploads/*.png'
sql source -d app_test -c "DELETE FROM users WHERE email='remove@example.test'; DELETE FROM documents WHERE title='remove'; DELETE FROM ai_conversations WHERE title='remove'" -f /ops/ledger/check.sql
docker rm -fv "$prefix-api" "$prefix-source" >/dev/null
begin=$SECONDS
pg target
docker exec -e PGHOST="$prefix-target" -e PGDATABASE=missing_test -e AGE_IDENTITY=/tmp/key "$prefix-ops" \
  bash -ec 'bash /ops/restore.sh /backups/dogovor-*.dump.age app_test'
sql target -d app_test -f /ops/ledger/check.sql
[[ $(sql target -d app_test -c 'SELECT count(*) FROM users') == 1 ]]
[[ $(sql target -d app_test -c 'SELECT count(*) FROM parties') == 1 ]]
[[ $(sql target -d app_test -c 'SELECT id FROM documents') == "$id" ]]
[[ $(sql target -d app_test -c 'SELECT title FROM ai_conversations') == keep ]]
[[ $(sql target -d app_test -c 'SELECT content FROM ai_messages') == keep ]]
api target false
ops age -d -i /tmp/key "$(ops sh -c 'echo /backups/uploads-*.tar.age')" | docker exec -i "$prefix-api" tar -xf - -C /app/uploads
docker exec "$prefix-api" /app/admin -check-data
login
get "documents/$id" | python3 -c 'import json,sys; assert str(json.load(sys.stdin)["document"]["data"]["amount"])=="4862075"'
get "documents/$id/export?format=docx" > "$tmp/test.docx"
python3 -c 'import sys,zipfile; z=zipfile.ZipFile(sys.argv[1]); assert not z.testzip() and b"RecoveryMarker" in z.read("word/document.xml")' "$tmp/test.docx"
get "documents/$id/export?format=pdf" | docker exec -i "$prefix-api" pdftotext - - | grep RecoveryMarker
get "uploads/$image" | cmp "$tmp/original" -
echo "Full recovery passed in $((SECONDS-begin))s, total ${SECONDS}s"
