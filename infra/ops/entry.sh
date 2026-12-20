#!/bin/bash
# Dispatches the container's role: backup-daily | backup | restore | monitor | ensure-db.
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
        if [ "$(date +%d)" = 01 ]; then
          /ops/notify.sh "Пора проверить восстановление из резервной копии на изолированном стенде по инструкции в runbook" || true
        fi
        /ops/backup.sh || true # backup.sh reports its own failures
      fi
      sleep 20
    done
    ;;
  backup) exec /ops/backup.sh ;;
  restore) shift; exec /ops/restore.sh "$@" ;;
  monitor) exec /ops/monitor.sh ;;
  ensure-db)
    # A side service (GlitchTip) gets its own role and database: it can
    # neither read nor change the site's data. The role's password comes from
    # SERVICE_DB_PASSWORD (read by psql from the environment, not argv).
    db=${2:?database name}
    [[ $db =~ ^[a-z_]+$ ]] || { echo "bad database name: $db" >&2; exit 2; }
    [ -n "${SERVICE_DB_PASSWORD:-}" ] || { echo "SERVICE_DB_PASSWORD is not set" >&2; exit 2; }
    psql -v ON_ERROR_STOP=1 -d postgres -q <<SQL
\getenv pw SERVICE_DB_PASSWORD
SELECT format('CREATE ROLE %I LOGIN', '$db') WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$db') \gexec
ALTER ROLE $db WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'pw';
SELECT format('CREATE DATABASE %I OWNER %I', '$db', '$db') WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = '$db') \gexec
ALTER DATABASE $db OWNER TO $db;
REVOKE CONNECT ON DATABASE ${PGDATABASE:-dogovor} FROM PUBLIC;
REVOKE CONNECT ON DATABASE $db FROM PUBLIC;
GRANT CONNECT ON DATABASE $db TO $db;
SQL
    echo "database $db ready (own role)"
    ;;
  *) echo "usage: backup-daily | backup | restore <file> <target-db> | monitor | ensure-db <name>" >&2; exit 2 ;;
esac
