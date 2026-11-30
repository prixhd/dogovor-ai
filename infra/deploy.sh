#!/bin/bash
# Deploys main on the server (run as deploy in /opt/dogovor; CI calls it over
# SSH). Builds the new version and waits for every health check; if it does
# not come up, goes back to the previous commit and reports to Telegram.
set -euo pipefail
cd "$(dirname "$0")/.."
compose() { docker compose --env-file .env -f infra/docker-compose.prod.yml "$@"; }
# Only the two Telegram lines are read from .env (never sourced as a script:
# values like "договор.ai <no-reply@…>" are not shell syntax).
envval() { grep -E "^$1=" .env 2>/dev/null | tail -1 | cut -d= -f2- || true; }
notify() {
  TELEGRAM_BOT_TOKEN=$(envval TELEGRAM_BOT_TOKEN) TELEGRAM_CHAT_ID=$(envval TELEGRAM_CHAT_ID) infra/ops/notify.sh "$1" || true
}

prev=$(git rev-parse HEAD)
git fetch --quiet origin main
next=$(git rev-parse origin/main)
if [ "$prev" = "$next" ] && [ "${FORCE:-0}" != 1 ]; then
  echo "already at $next"
  exit 0
fi
git reset --quiet --hard "$next"
echo "deploying ${next:0:7} (was ${prev:0:7})"
if compose up -d --build --wait --wait-timeout 300; then
  docker image prune -f >/dev/null
  echo "deployed ${next:0:7}"
  notify "🚀 Выложена версия ${next:0:7} договор.ai"
  exit 0
fi
echo "new version did not become healthy: rolling back to ${prev:0:7}" >&2
compose logs --tail 50 api web >&2 || true
git reset --quiet --hard "$prev"
compose up -d --build --wait --wait-timeout 300 || true
notify "🔴 Выкладка ${next:0:7} не удалась, возвращена версия ${prev:0:7}. Подробности: docker compose logs"
exit 1
