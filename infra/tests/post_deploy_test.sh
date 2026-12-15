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
echo 'post-deploy checks: OK'
