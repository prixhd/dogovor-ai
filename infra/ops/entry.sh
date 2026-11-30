#!/bin/bash
# Dispatches the container's role: backup-cron | backup | restore | monitor.
set -euo pipefail
case "${1:-}" in
  backup-cron)
    # Daily at 03:00 Moscow time unless BACKUP_CRON says otherwise.
    echo "${BACKUP_CRON:-0 3 * * *} /ops/backup.sh >> /proc/1/fd/1 2>&1" > /etc/crontabs/root
    exec crond -f -l 8
    ;;
  backup) exec /ops/backup.sh ;;
  restore) shift; exec /ops/restore.sh "$@" ;;
  monitor) exec /ops/monitor.sh ;;
  *) echo "usage: backup-cron | backup | restore <file> <target-db> | monitor" >&2; exit 2 ;;
esac
