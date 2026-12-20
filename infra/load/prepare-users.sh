#!/bin/bash
# Registers N test accounts through the site and marks their email confirmed
# in the database (downloads need it). Writes infra/load/.users.json with each
# account's cookies for k6. Usage: prepare-users.sh <N> <site> <compose...>
set -euo pipefail
n=$1 site=$2; shift 2
[[ "$site" == https://localhost ]] || exit 2
out="${LOAD_USERS_FILE:-$(dirname "$0")/.users.json}"
tag="load-$(date +%s)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

register() { # index
  local jar="$tmp/$1.jar" code
  local request="{\"email\":\"$tag-$1@example.test\",\"password\":\"load-test-password-$1\",\"consent\":true}"
  local args=(-skS --connect-to "localhost:443:127.0.0.1:${LOAD_PORT:-443}" -H "Content-Type: application/json" -H "Origin: $site" -c "$jar")
  code=$(curl "${args[@]}" -o /dev/null -w '%{http_code}' -X POST "$site/api/auth/register" -d "$request")
  [ "$code" = 202 ] || { echo "register $1: HTTP $code" >&2; return 1; }
  code=$(curl "${args[@]}" -o "$tmp/$1.json" -w '%{http_code}' "$site/api/auth/login" -d "{\"email\":\"$tag-$1@example.test\",\"password\":\"load-test-password-$1\"}")
  [ "$code" = 200 ] || { echo "login $1: HTTP $code" >&2; return 1; }
}
export -f register
export tmp tag site
seq 1 "$n" | xargs -P 8 -I{} bash -c 'register {}'

# Only confirm the just-created IDs. Email addresses are encrypted at rest.
python3 - "$tmp" "$n" "$tag" <<'PYTHON' | "$@" exec -T postgres psql -X -U dogovor -v ON_ERROR_STOP=1 -q
import json, pathlib, sys, uuid
d, n, tag = sys.argv[1:]
for i in range(1, int(n)+1):
    user = json.loads((pathlib.Path(d) / f"{i}.json").read_text())["user"]
    if user["email"] != f"{tag}-{i}@example.test":
        raise RuntimeError("unexpected test account")
    print(f"UPDATE users SET email_verified_at=now() WHERE id='{uuid.UUID(user['id'])}';")
PYTHON

# Netscape cookie jars → [{"cookies": {name: value}}]
python3 - "$tmp" "$n" > "$out" <<'PY'
import json, sys, pathlib
d, n = pathlib.Path(sys.argv[1]), int(sys.argv[2])
users = []
for i in range(1, n + 1):
    c = {}
    for line in (d / f"{i}.jar").read_text().splitlines():
        if line.startswith("#HttpOnly_"):
            line = line[len("#HttpOnly_"):]
        if not line or line.startswith("#"):
            continue
        f = line.split("\t")
        if len(f) == 7:
            c[f[5]] = f[6]
    users.append({"cookies": c})
print(json.dumps(users))
PY
echo "$n accounts ready ($tag-*@example.test)"
