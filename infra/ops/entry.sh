#!/bin/bash
# Dispatches the container's role: backup-daily | backup | restore | monitor.
set -euo pipefail
case "${1:-}" in
  backup-daily)
    # Once a day at BACKUP_TIME (HH:MM, Moscow time; 03:00 by default). A plain
    # loop instead of cron: busybox crond needs root, this container has none.
    at=${BACKUP_TIME:-03:00}
    [[ $at =~ ^([01][0-9]|2[0-3]):[0-5][0-9]$ ]] || { echo "BACKUP_TIME must be HH:MM, got: $at" >&2; exit 2; }
    echo "daily backup at $at"
    last=""
    while true; do
      if [ "$(date +%H:%M)" = "$at" ] && [ "$last" != "$(date +%F)" ]; then
        last=$(date +%F)
        /ops/backup.sh || true # backup.sh reports its own failures
      fi
      sleep 20
    done
    ;;
  backup) exec /ops/backup.sh ;;
  restore) shift; exec /ops/restore.sh "$@" ;;
  monitor) exec /ops/monitor.sh ;;
  *) echo "usage: backup-daily | backup | restore <file> <target-db> | monitor" >&2; exit 2 ;;
esac
