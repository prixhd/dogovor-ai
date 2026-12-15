#!/bin/bash
# Checks every minute: API readiness, the site through Caddy, free disk and
# backup freshness and the mail queue. Posts only state changes (after 2 failed checks in a row)
# to Telegram, so a short blip does not wake anybody.
set -uo pipefail
state=/state
mkdir -p "$state"
# First start of this server's monitor, kept in the state volume: restarts
# and reboots do not extend the grace period for the first backup.
[ -s "$state/first-start" ] || date +%s > "$state/first-start"
started=$(cat "$state/first-start")

check() { # name, command...
  local name=$1; shift
  local fails prev
  fails=$(cat "$state/$name.fails" 2>/dev/null || echo 0)
  prev=$(cat "$state/$name.state" 2>/dev/null || echo ok)
  if "$@" >/dev/null 2>&1; then
    echo 0 > "$state/$name.fails"
    if [ "$prev" = fail ] && /ops/notify.sh "🟢 Снова в порядке: $(label "$name")"; then
      echo ok > "$state/$name.state"
    fi
  else
    fails=$((fails + 1)); echo "$fails" > "$state/$name.fails"
    if [ "$fails" -ge 2 ] && [ "$prev" = ok ] && /ops/notify.sh "🔴 Проблема: $(label "$name")"; then
      echo fail > "$state/$name.state"
    fi
  fi
}

label() {
  case $1 in
    api) echo "API договор.ai не отвечает (readyz)";;
    site) echo "сайт договор.ai недоступен через HTTPS";;
    mail) echo "очередь писем договор.ai: есть просроченные или окончательно неотправленные письма";;
    disk) echo "на диске сервера занято больше ${DISK_LIMIT_PCT:-85}%";;
    backup) echo "последний бэкап базы старше 26 часов";;
  esac
}

site_ok() {
  local ip
  ip=$(getent hosts caddy | cut -d' ' -f1)
  curl -skf --max-time 10 --resolve "${CHECK_SITE_HOST}:443:${ip}" "https://${CHECK_SITE_HOST}/" -o /dev/null
}
disk_ok() { [ "$(df -P / | awk 'NR==2 {gsub("%",""); print $5}')" -lt "${DISK_LIMIT_PCT:-85}" ]; }
backup_ok() {
  # A fresh server has no backup yet: allow the first 26 hours.
  [ $(( $(date +%s) - started )) -lt 93600 ] && return 0
  local last
  last=$(cat /backups/.last-ok 2>/dev/null || echo 0)
  [ $(( $(date +%s) - last )) -lt 93600 ]
}

/ops/notify.sh "ℹ️ Монитор договор.ai запущен"
while true; do
  check api curl -sf --max-time 10 "$CHECK_API"
  if [ -n "${CHECK_MAIL:-}" ]; then check mail curl -sf --max-time 10 "$CHECK_MAIL"; fi
  check site site_ok
  check disk disk_ok
  check backup backup_ok
  sleep "${CHECK_EVERY:-60}"
done
