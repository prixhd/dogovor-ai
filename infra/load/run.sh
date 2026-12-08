#!/bin/bash
# Load test on the local production stack with VPS-sized limits (P6).
#   make load-test [VUS=200] [HOLD=3m] [PDF_VUS=5]
# Results: infra/load/results/<time>-summary.txt and <time>-stats.txt.
set -euo pipefail
cd "$(dirname "$0")/../.."
[ -f infra/prod-local.env ] || infra/prod-local.sh
# Settings of the local stack plus higher registration and AI limits and no
# per-address request limit: all the
# load comes from one address, and the AI here is the stub.
envf=infra/load/.load.env
{ cat infra/prod-local.env
  echo "AUTH_REGISTER_PER_HOUR=100000"
  echo "API_PER_MINUTE_IP=0"
  echo "AI_DAILY_GUEST_LIMIT=1000000"
  echo "AI_DAILY_USER_LIMIT=1000000"
  echo "AI_DAILY_GLOBAL_LIMIT=10000000"
} > "$envf"
export ENV_FILE=load/.load.env
compose=(docker compose --env-file "$envf" -f infra/docker-compose.prod.yml -f infra/load/limits.yml -p dogovor-prodlocal)

echo "== Stack with load limits (2 CPU, 2 GB)"
"${compose[@]}" up -d --build --wait --wait-timeout 300 >/dev/null 2>&1
# Caddy has no health check: wait until the site answers through it.
for _ in $(seq 60); do curl -skf -o /dev/null https://localhost/ && break; sleep 1; done
# One account per virtual user: real people do not share accounts, and a
# shared one would hit the per-account AI limit (8 a minute).
users=${USERS:-$(( ${VUS:-200} + ${PDF_VUS-5} ))}
echo "== Test accounts ($users)"
infra/load/prepare-users.sh "$users" https://localhost "${compose[@]}"

res=infra/load/results; mkdir -p "$res"
ts=$(date +%Y%m%d-%H%M%S)
caddy_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$("${compose[@]}" ps -q caddy)")
network=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{end}}' "$("${compose[@]}" ps -q caddy)")

# Container CPU and memory every 10 s while k6 runs.
( while sleep 10; do date +%T; docker stats --no-stream --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' | grep dogovor-prodlocal; done ) > "$res/$ts-stats.txt" &
stats=$!
trap 'kill $stats 2>/dev/null || true' EXIT

echo "== k6: ${VUS:-200} users, hold ${HOLD:-3m}"
set +e
docker run --rm --network "$network" -v "$PWD/infra/load:/scripts:ro" \
  -e CADDY_IP="$caddy_ip" -e VUS="${VUS:-200}" -e HOLD="${HOLD:-3m}" -e PDF_VUS="${PDF_VUS-5}" \
  grafana/k6:0.54.0 run --quiet /scripts/scenario.js 2>&1 | tee "$res/$ts-summary.txt"
rc=${PIPESTATUS[0]}
set -e
echo "Results: $res/$ts-summary.txt, $res/$ts-stats.txt (thresholds $( [ "$rc" = 0 ] && echo met || echo MISSED ))"
exit "$rc"
