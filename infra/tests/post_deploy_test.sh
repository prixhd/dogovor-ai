#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
cd "$sandbox"
mkdir -p infra/lib infra/ops bin
cp "$root/infra/deploy.sh" infra/
cp "$root/infra/lib/envval.sh" infra/lib/
export CHECK_SCRIPT="$root/infra/ops/post-deploy.py"
export PREVIOUS=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
export NEXT=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
export PATH="$sandbox/bin:$PATH"

cat > .env <<'CONFIG'
DOMAIN=example.test
DEPLOY_CHECK_EMAIL=check@example.test
DEPLOY_CHECK_PASSWORD='test password'
CONFIG

cat > bin/git <<'MOCK'
#!/bin/bash
case "$1" in
  rev-parse) echo "$PREVIOUS" ;;
  fetch) ;;
  merge-base) [[ "$4" == origin/main ]] ;;
  show) cat "$CHECK_SCRIPT" ;;
  reset) printf '%s\n' "$4" > revision ;;
  *) exit 99 ;;
esac
MOCK
cat > bin/docker <<'MOCK'
#!/bin/bash
echo "$*" >> docker-calls
MOCK

cat > bin/curl <<'MOCK'
#!/bin/bash
url="${!#}"
path="${url#https://example.test}"
method=GET
while (( $# > 1 )); do
  case "$1" in
    --cookie-jar) jar="$2"; shift ;;
    --request) method="$2"; shift ;;
    --header|--cookie|--connect-to|--connect-timeout|--max-time|--write-out|--noproxy|--data-binary) shift ;;
  esac
  shift
done
printf '%s %s\n' "$method" "$path" >> requests
case "$path" in
  /api/readyz) printf '{"status":"ready"}\n200' ;;
  /api/support/config) printf '{"enabled":%s}\n200' "${SUPPORT_ENABLED:-false}" ;;
  /api/templates) printf '{"templates":[{"slug":"fixture"}]}\n200' ;;
  /api/templates/fixture/preview) printf '{"document":{"blocks":[{}]}}\n200' ;;
  /api/auth/login)
    [[ $(cat) == '{"email": "check@example.test", "password": "test password"}' ]] || exit 99
    printf 'example.test\tFALSE\t/\tTRUE\t0\t__Host-csrf_token\ttest-csrf\n' > "$jar"
    printf '{"user":{"role":"user"}}\n200'
    ;;
  /api/documents)
    [[ $(cat) == *'"copy": true'* ]] || exit 99
    printf '{"document":{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}}\n201'
    ;;
  /api/documents/*)
    if [[ "$method" == DELETE ]]; then
      printf '\n204'
    elif [[ "${FAIL_READ:-0}" == 1 ]]; then
      printf '{"error":"test"}\n500'
    else
      printf '{"document":{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","templateSlug":"fixture"}}\n200'
    fi
    ;;
  /api/auth/logout) printf '\n204' ;;
  /contacts)
    if [[ $(cat revision) == "$NEXT" ]]; then
      printf '<html></html>\n%s' "${CONTACT_STATUS:-200}"
    else
      printf '<html></html>\n200'
    fi
    ;;
  /catalog)
    if [[ "${FAIL_WEB:-0}" == 1 && $(cat revision) == "$NEXT" ]]; then
      printf 'unavailable\n503'
    else
      printf '<html></html>\n200'
    fi
    ;;
  *) printf '<html></html>\n200' ;;
esac
MOCK

printf '#!/bin/bash\nexit 0\n' > infra/ops/notify.sh
chmod +x bin/* infra/ops/notify.sh

bash infra/deploy.sh "$NEXT" > result 2>&1
grep -q 'document create/read/delete passed' result
grep -q '^deployed bbbbbbb$' result
! grep -Eq '^GET /(lawyer|court)$' requests
[[ $(cat revision) == "$NEXT" ]]

: > requests
if FAIL_WEB=1 SUPPORT_ENABLED=true bash infra/deploy.sh "$NEXT" > result 2>&1; then
  echo 'expected deployment to fail on a broken catalog' >&2
  exit 1
fi
[[ $(cat revision) == "$PREVIOUS" ]]
grep -q '^GET /lawyer$' requests
grep -q '^GET /court$' requests
grep -q 'public checks passed' result
! grep -q '^POST /api/auth/login$' requests

: > requests
if FAIL_READ=1 bash infra/deploy.sh "$NEXT" > result 2>&1; then
  echo 'expected deployment to fail on a broken document read' >&2
  exit 1
fi
[[ $(cat revision) == "$PREVIOUS" ]]
grep -q '^DELETE /api/documents/' requests
grep -q '^POST /api/auth/logout$' requests

check_contacts() {
  local status=$1 expected=$2
  if CONTACT_STATUS="$status" bash infra/deploy.sh "$NEXT" > result 2>&1; then
    [[ "$expected" == pass && $(cat revision) == "$NEXT" ]]
  else
    [[ "$expected" == fail && $(cat revision) == "$PREVIOUS" ]]
    grep -q "GET /contacts: expected HTTP 200, got $status" result
    grep -q 'public checks passed' result
  fi
}

check_contacts 404 pass
check_contacts 503 fail
for contact in 'CONTACT_EMAIL=team@example.test' 'CONTACT_PHONE="+7 (999) 000-00-00"' 'CONTACT_TELEGRAM=https://t.me/TeamFixture'; do
  cp .env empty-contacts.env
  printf '%s\n' "$contact" >> .env
  check_contacts 200 pass
  check_contacts 404 fail
  check_contacts 503 fail
  mv empty-contacts.env .env
done
printf '%s\n' 'CONTACT_EMAIL=invalid' 'CONTACT_PHONE=12' 'CONTACT_TELEGRAM=https://t.me/addlist' >> .env
check_contacts 404 pass
! grep -q 'docker-compose.ledger.yml' docker-calls
echo 'LEDGER_MODE=independent' >> .env
check_contacts 404 pass
grep -q -- '-f infra/docker-compose.prod.yml -f infra/docker-compose.ledger.yml up' docker-calls
grep -q -- 'exec -T backup psql .* /ops/ledger/check.sql' docker-calls
echo 'post-deploy checks: OK'
