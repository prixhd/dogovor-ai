#!/bin/bash
# Registers N test accounts through the site and marks their email confirmed
# in the database (downloads need it). Writes infra/load/.users.json with each
# account's cookies for k6. Usage: prepare-users.sh <N> <site> <compose...>
set -euo pipefail
n=$1 site=$2; shift 2
out="$(dirname "$0")/.users.json"
tag="load-$(date +%s)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

register() { # index
  local jar="$tmp/$1.jar" code
  code=$(curl -sk -c "$jar" -o /dev/null -w '%{http_code}' -X POST "$site/api/auth/register" \
    -H "Content-Type: application/json" -H "Origin: $site" \
    -d "{\"email\":\"$tag-$1@example.test\",\"password\":\"load-test-password-$1\",\"consent\":true}")
  [ "$code" = 200 ] || { echo "register $1: HTTP $code" >&2; return 1; }
}
export -f register
export tmp tag site
seq 1 "$n" | xargs -P 8 -I{} bash -c 'register {}'

"$@" exec -T postgres psql -U dogovor -qc \
  "UPDATE users SET email_verified_at = now() WHERE email LIKE '$tag-%@example.test'" >/dev/null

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
