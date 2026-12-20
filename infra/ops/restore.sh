#!/bin/bash
# Restores a backup into a NEW database (never over the working one).
# Usage (the owner's private key is mounted at /key):
#   restore.sh /backups/dogovor-YYYYmmdd-HHMMSS.dump.age dogovor_restore
set -euo pipefail
file=${1:?backup file}
target=${2:?target database, e.g. dogovor_restore}
[[ $target =~ ^[a-z_][a-z0-9_]{0,62}$ && $target != "${PGDATABASE:-dogovor}" ]] || { echo "refusing to restore over the working database" >&2; exit 2; }
key=${AGE_IDENTITY:-/key}
[ -r "$key" ] || { echo "no private age key at $key" >&2; exit 2; }
createdb "$target"
age -d -i "$key" "$file" | pg_restore --no-owner --exit-on-error -d "$target"
bash /ops/replay.sh "$target"
psql -d "$target" -tAc "SELECT 'users: ' || count(*) FROM users UNION ALL SELECT 'documents: ' || count(*) FROM documents UNION ALL SELECT 'parties: ' || count(*) FROM parties"
echo "restored into $target"
