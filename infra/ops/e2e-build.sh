#!/usr/bin/env bash
# The full e2e suite on a production build of the site, as CI runs it.
# `next start` compiles nothing on the fly, so it needs far less CPU than
# `next dev`; on a busy machine dev answers slowly and tests flicker
# (testing strategy 08.12). Postgres and Mailpit come from infra/docker-compose.yml.
#
# Ports: WEB_PORT/API_PORT (3000/8080 by default). Next to a running
# `make dev`, pick free ones: WEB_PORT=3001 API_PORT=8081.
# Extra arguments go to Playwright (a spec, -g "...").
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
web=${WEB_PORT:-3000}
api=${API_PORT:-8080}
# Not test-results: Playwright empties that folder when it starts.
logs=${E2E_LOGS:-$root/apps/web/e2e-build-logs}
mkdir -p "$logs"

pids=()
cleanup() { for p in ${pids[@]+"${pids[@]}"}; do kill "$p" 2>/dev/null || true; done; }
trap cleanup EXIT

wait_for() { # url, what
  for _ in $(seq 120); do curl -sf -o /dev/null "$1" && return 0; sleep 1; done
  echo "$2 did not start: $1" >&2
  return 1
}

# The API as in `make dev`, with the stub model, a generous sign-up limit (the
# suite registers many users from one address) and large daily AI quotas: the
# counters live in the database, and every guest of every run shares the
# localhost per-IP counter (4 × the guest limit), so a few local runs in one
# day used them up and AI tests got 429 (08.12).
(cd "$root/apps/api" && go build -o "$logs/e2e-api" ./cmd/api)
(cd "$root/apps/api" && API_ADDR=":$api" APP_URL="http://localhost:$web" LLM_PROVIDER=stub \
  AUTH_REGISTER_PER_HOUR=1000 AUTH_LOGIN_PER_IP=1000 SUPPORT_GUEST_PER_HOUR=1000 API_PER_MINUTE_IP=0 AI_DAILY_GUEST_LIMIT=1000 AI_DAILY_GLOBAL_LIMIT=100000 SUPPORT_NOTIFY_EMAIL=support@dogovor.local \
  TELEGRAM_BOT_TOKEN='' TELEGRAM_CHAT_ID='' SUPPORT_NOTIFY_CHAT_ID='' \
  exec "$logs/e2e-api" >"$logs/e2e-api.log" 2>&1) &
pids+=($!)
wait_for "http://localhost:$api/healthz" API

# Rewrites to the API are compiled in, and cached pages read the catalog
# while building: the API must already answer.
cd "$root/apps/web"
# Server-side fetches read API_INTERNAL_URL at run time too, not only the
# rewrites at build time.
export API_INTERNAL_URL="http://localhost:$api"
# Next keeps fetch results between builds: a page built now must read this
# run's API (its limits), not an answer cached by an earlier build.
rm -rf .next/cache/fetch-cache
npx next build
(exec ./node_modules/.bin/next start -p "$web" >"$logs/e2e-web.log" 2>&1) &
pids+=($!)
wait_for "http://localhost:$web/" site

# E2E_DEV_URL/E2E_API_URL (not E2E_BASE_URL): every spec runs, and the
# webServer entries see both servers up and reuse them.
E2E_DEV_URL="http://localhost:$web" E2E_API_URL="http://localhost:$api" npx playwright test "$@"
