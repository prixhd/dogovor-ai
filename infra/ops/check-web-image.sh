#!/usr/bin/env bash
# Checks a built web image: build copies of cached pages (prerendered .html)
# must be dated in the past, so Next.js treats them as stale and regenerates
# them on the first request. Usage: check-web-image.sh <image>
set -euo pipefail
img=${1:?usage: check-web-image.sh <image>}
run() { docker run --rm --entrypoint sh "$img" -c "$1"; }
# find runs alone (not in a pipe), so its failure fails the check; the image's
# BusyBox find has -mtime but not -newermt.
total=$(run 'find .next/server/app -name "*.html" >/tmp/all && wc -l </tmp/all')
fresh=$(run 'find .next/server/app -name "*.html" -mtime -3650 >/tmp/new && wc -l </tmp/new')
if [ "$total" -eq 0 ]; then echo "no prerendered pages in $img" >&2; exit 1; fi
if [ "$fresh" -ne 0 ]; then
  echo "$fresh of $total prerendered pages in $img are not dated in the past (see apps/web/Dockerfile)" >&2
  exit 1
fi
echo "web image OK: $total prerendered pages dated in the past"
