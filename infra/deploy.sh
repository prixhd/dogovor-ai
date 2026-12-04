#!/bin/bash
# Deploys main on the server (run as deploy in /opt/dogovor; CI calls it over
# SSH). Builds the new version and waits for every health check; if it does
# not come up, goes back to the previous commit and reports to Telegram.
set -euo pipefail
cd "$(dirname "$0")/.."
compose() { docker compose --env-file .env -f infra/docker-compose.prod.yml "$@"; }
# Only the two Telegram lines are read from .env (never sourced as a script:
# values like "договор.ai <no-reply@…>" are not shell syntax).
# envval NAME: a value from .env, without the quotes compose would strip too.
envval() {
  local v
  v=$(grep -E "^$1=" .env 2>/dev/null | tail -1 | cut -d= -f2- || true)
  v=${v%\"}; v=${v#\"}; v=${v%\'}; v=${v#\'}
  printf '%s' "$v"
}
notify() {
  TELEGRAM_BOT_TOKEN=$(envval TELEGRAM_BOT_TOKEN) TELEGRAM_CHAT_ID=$(envval TELEGRAM_CHAT_ID) infra/ops/notify.sh "$1" || true
}

# Cached public pages were first rendered during the build, without the API
# (empty catalog). The first request after start serves that copy and starts a
# regeneration with live data; the second, a moment later, gets it. Done here
# so visitors don't see the build copy. A failure only warns: the pages refresh
# on their own within a minute anyway.
warm_cache() {
  local domain path
  domain=$(envval DOMAIN)
  [ -n "$domain" ] || { echo "warm-up skipped: no DOMAIN in .env" >&2; return 0; }
  # --connect-to sends every request to this server whatever the host's form
  # (a Cyrillic domain is converted by curl itself; --resolve would need the
  # punycode form). The first request regenerates the build copy (dated in the
  # past, see apps/web/Dockerfile), the second checks the fresh page answers.
  for path in / /catalog /tariffs /contacts /lawyer /court; do
    curl -fsS -o /dev/null --max-time 10 --connect-to "::127.0.0.1:443" "https://$domain$path" || true
    sleep 2
    curl -fsS -o /dev/null --max-time 10 --connect-to "::127.0.0.1:443" "https://$domain$path" || echo "warm-up: $path did not answer" >&2
  done
}

# Which commit: the one CI checked (argument, or "deploy <sha>" from the
# restricted CI key), else the current origin/main (manual run).
want=${1:-}
if [ -n "${SSH_ORIGINAL_COMMAND:-}" ]; then want=${SSH_ORIGINAL_COMMAND#deploy }; fi
if [ -n "$want" ] && ! [[ $want =~ ^[0-9a-f]{40}$ ]]; then echo "expected a full commit hash, got: $want" >&2; exit 2; fi

prev=$(git rev-parse HEAD)
git fetch --quiet origin main
next=${want:-$(git rev-parse origin/main)}
if ! git merge-base --is-ancestor "$next" origin/main; then
  echo "$next is not on origin/main: refusing to deploy" >&2
  exit 2
fi
if [ -n "$want" ] && [ "$prev" != "$next" ] && git merge-base --is-ancestor "$next" "$prev"; then
  echo "already at ${prev:0:7}, newer than ${next:0:7}"
  exit 0
fi
if [ "$prev" = "$next" ] && [ "${FORCE:-0}" != 1 ]; then
  echo "already at $next"
  exit 0
fi
git reset --quiet --hard "$next"
echo "deploying ${next:0:7} (was ${prev:0:7})"
if compose up -d --build --wait --wait-timeout 300; then
  docker image prune -f >/dev/null
  warm_cache
  echo "deployed ${next:0:7}"
  notify "🚀 Выложена версия ${next:0:7} договор.ai"
  exit 0
fi
echo "new version did not become healthy: rolling back to ${prev:0:7}" >&2
compose logs --tail 50 api web >&2 || true
git reset --quiet --hard "$prev"
if compose up -d --build --wait --wait-timeout 300; then
  notify "🔴 Выкладка ${next:0:7} не удалась, возвращена версия ${prev:0:7}. Подробности: docker compose logs"
else
  notify "🆘 Выкладка ${next:0:7} не удалась, и прошлая версия ${prev:0:7} тоже не поднялась: сайт может быть недоступен. Нужен человек: docker compose ps / logs"
fi
exit 1
