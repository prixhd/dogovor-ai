#!/bin/bash
# Posts a message to the alert group in Telegram; does nothing without a bot.
# Usage: notify.sh "text"
set -uo pipefail
if [ -z "${TELEGRAM_BOT_TOKEN:-}" ] || [ -z "${TELEGRAM_CHAT_ID:-}" ]; then
  echo "notify (no Telegram configured): $1"
  exit 0
fi
# The token goes through a config on stdin, never on the command line.
printf 'url = "https://api.telegram.org/bot%s/sendMessage"\nsilent\nmax-time = 20\n' "$TELEGRAM_BOT_TOKEN" |
  curl -K - --data-urlencode "chat_id=${TELEGRAM_CHAT_ID}" --data-urlencode "text=$1" -o /dev/null -w "telegram %{http_code}\n" || true
