#!/bin/bash
# Deploys main on the server (run as deploy in /opt/dogovor; CI calls it over
# SSH). Builds the new version and waits for every health check; if it does
# not come up, goes back to the previous commit and reports to Telegram.
set -euo pipefail
cd "$(dirname "$0")/.."
compose() {
  local files=(-f infra/docker-compose.prod.yml)
  case "$(envval LEDGER_MODE)" in
    independent) files+=(-f infra/docker-compose.ledger.yml) ;;
    local|"") ;;
    *) echo "invalid LEDGER_MODE" >&2; return 2 ;;
  esac
  docker compose --env-file .env "${files[@]}" "$@"
}
# Read selected settings only (never source .env as a script:
# values like "договор.ai <no-reply@…>" are not shell syntax).
# envval NAME: a value from .env as compose reads it (cwd is the repo root).
# shellcheck source=lib/envval.sh
. infra/lib/envval.sh
notify() {
  TELEGRAM_BOT_TOKEN=$(envval TELEGRAM_BOT_TOKEN) TELEGRAM_CHAT_ID=$(envval TELEGRAM_CHAT_ID) infra/ops/notify.sh "$1" || true
}

# Keep the new checker available after resetting to a release that lacks it.
post_deploy_checks() {
  if [[ "$(envval LEDGER_MODE)" == independent ]]; then
    compose exec -T backup psql -X -v ON_ERROR_STOP=1 -f /ops/ledger/check.sql || return 1
  fi
  CONTACT_EMAIL=$(envval CONTACT_EMAIL) CONTACT_PHONE=$(envval CONTACT_PHONE) \
    CONTACT_TELEGRAM=$(envval CONTACT_TELEGRAM) \
    DEPLOY_CHECK_EMAIL=$(envval DEPLOY_CHECK_EMAIL) DEPLOY_CHECK_PASSWORD=$(envval DEPLOY_CHECK_PASSWORD) \
    python3 - "$(envval DOMAIN)" "$1" <<< "$post_deploy_source"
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
command -v python3 >/dev/null || { echo "python3 is required for post-deploy checks" >&2; exit 2; }
post_deploy_source=$(git show "$next:infra/ops/post-deploy.py")
git reset --quiet --hard "$next"
echo "deploying ${next:0:7} (was ${prev:0:7})"
if compose up -d --build --wait --wait-timeout 300 && post_deploy_checks full; then
  docker image prune -f >/dev/null || true
  echo "deployed ${next:0:7}"
  notify "🚀 Выложена версия ${next:0:7} договор.ai"
  exit 0
fi
compose logs --tail 50 api web >&2 || true
if [ "$prev" = "$next" ]; then
  echo "checks failed for ${next:0:7}; no different revision to restore" >&2
  notify "🔴 Проверки после выкладки ${next:0:7} не прошли. Другой версии для отката нет. Подробности в журнале выкладки"
  exit 1
fi
echo "new version failed container or post-deploy checks: rolling back to ${prev:0:7}" >&2
git reset --quiet --hard "$prev"
if compose up -d --build --wait --wait-timeout 300 && post_deploy_checks public; then
  notify "🔴 Выкладка ${next:0:7} не удалась, возвращена версия ${prev:0:7}. Подробности: docker compose logs"
else
  notify "🆘 Выкладка ${next:0:7} не удалась, и прошлая версия ${prev:0:7} не прошла проверку: сайт может быть недоступен. Нужен человек: docker compose ps / logs"
fi
exit 1
