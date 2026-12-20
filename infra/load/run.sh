#!/bin/bash
# Disposable local stack. Never reuse the developer's cookies, data, mail
# configuration, Telegram settings, or occupied HTTPS port.
set -euo pipefail
cd "$(dirname "$0")/../.."
umask 077
res="$PWD/infra/load/results"
mkdir -p "$res"
work=$(mktemp -d "$res/run.XXXXXXXX")
ts=$(date +%Y%m%d-%H%M%S)
project="dogovor-load-$$-$RANDOM"
export ENV_FILE="$work/env" LOAD_USERS_FILE="$work/.users.json"
compose=(docker compose --env-file "$ENV_FILE" -f infra/docker-compose.prod.yml -f infra/load/limits.yml -p "$project")
cleanup() {
  if [[ -n ${stats:-} ]]; then kill "$stats" 2>/dev/null || true; fi
  "${compose[@]}" down -v --remove-orphans >/dev/null || echo "Check test project $project" >&2
  rm -rf "$work"
}
cat > "$ENV_FILE" <<SETTINGS
DOMAIN=localhost
POSTGRES_PASSWORD=$(openssl rand -hex 16)
POSTGRES_APP_PASSWORD=$(openssl rand -hex 16)
MFA_KEY=$(openssl rand -base64 32)
DATA_KEY=$(openssl rand -base64 32)
LLM_PROVIDER=stub
SMTP_HOST=mailpit
SMTP_PORT=1025
SMTP_TLS=none
SMTP_FROM=договор.ai <no-reply@dogovor.local>
AUTH_REGISTER_PER_HOUR=100000
AUTH_LOGIN_PER_IP=100000
API_PER_MINUTE_IP=0
AI_DAILY_GUEST_LIMIT=1000000
AI_DAILY_USER_LIMIT=1000000
AI_DAILY_GLOBAL_LIMIT=10000000
SETTINGS
# Force the local domain even when the calling shell defines DOMAIN.
export DOMAIN=localhost
trap cleanup EXIT
echo "== Isolated stack $project (two shared cores)"
"${compose[@]}" up -d --build --wait --wait-timeout 300 mailpit caddy
LOAD_PORT=$("${compose[@]}" port caddy 443 | cut -d: -f2)
export LOAD_PORT
[[ "$LOAD_PORT" =~ ^[0-9]+$ ]] || exit 1
curl -ksSf --retry 10 --retry-connrefused --connect-to "localhost:443:127.0.0.1:$LOAD_PORT" https://localhost/ -o /dev/null
users=${USERS:-$(( ${VUS:-200} + ${PDF_VUS:-5} ))}
infra/load/prepare-users.sh "$users" https://localhost "${compose[@]}"
ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$("${compose[@]}" ps -q caddy)")
(while sleep 10; do
  date +%T
  docker stats --no-stream --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' | grep "$project"
done) > "$res/$ts-stats.txt" &
stats=$!
rc=0
# Only mount the scenario and its own temporary sessions, never the env file.
docker run --rm --user "$(id -u):$(id -g)" --network "${project}_edge" \
  -v "$PWD/infra/load/scenario.js:/scripts/scenario.js:ro" -v "$LOAD_USERS_FILE:/scripts/.users.json:ro" \
  -e CADDY_IP="$ip" -e VUS="${VUS:-200}" -e HOLD="${HOLD:-3m}" -e PDF_VUS="${PDF_VUS:-5}" \
  -e RAMP="${RAMP:-1m}" -e DOWN="${DOWN:-30s}" \
  grafana/k6:0.54.0 run --quiet /scripts/scenario.js 2>&1 | tee "$res/$ts-summary.txt" || rc=$?
for service in caddy web api postgres; do
  count=$(docker inspect -f '{{.RestartCount}}' "$("${compose[@]}" ps -aq "$service")")
  echo "$service restarts: $count" | tee -a "$res/$ts-summary.txt"
  if [[ "$count" != 0 ]]; then rc=1; fi
done
exit "$rc"
