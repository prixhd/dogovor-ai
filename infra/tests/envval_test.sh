#!/usr/bin/env bash
# Tests for envval (infra/lib/envval.sh): values read from .env the way
# docker compose reads them. Run: infra/tests/envval_test.sh
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
# shellcheck source=../lib/envval.sh
. "$root/infra/lib/envval.sh"

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"
printf '%s\n' \
  'PLAIN=value' \
  'DQ="quoted value"' \
  "SQ='single'" \
  "UNPAIRED=\"x'" \
  'COMMENT=value # a comment' \
  'HASHQ="has # inside" # comment' \
  'EQUALS=a=b=c' \
  'NOSPACE=val#tail' \
  'EMPTY=' \
  'TWICE=1' \
  'TWICE=2' > .env
printf 'CRLF=windows\r\nCRLFQ="quoted"\r\n' >> .env

fails=0
check() {
  local got
  got=$(envval "$1")
  if [ "$got" != "$2" ]; then
    printf 'FAIL %s: got [%s], want [%s]\n' "$1" "$got" "$2"
    fails=$((fails + 1))
  fi
}
check PLAIN value
check DQ "quoted value"
check SQ single
check UNPAIRED "\"x'"
check COMMENT value
check HASHQ "has # inside"
check EQUALS a=b=c
check NOSPACE 'val#tail'
check EMPTY ""
check TWICE 2
check CRLF windows
check CRLFQ quoted
check MISSING ""
[ "$fails" -eq 0 ] && echo "envval: ok" || exit 1
