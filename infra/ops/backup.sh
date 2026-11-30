#!/bin/bash
# Daily backup: pg_dump (custom format), encrypted to the owner's public age
# key — the server alone cannot read its backups. Keeps BACKUP_KEEP_DAYS
# days locally, optionally copies to S3 (rclone remote BACKUP_S3_REMOTE).
set -euo pipefail
fail() { echo "backup failed: $1" >&2; /ops/notify.sh "🔴 Бэкап базы договор.ai не сделан: $1"; exit 1; }
[ -n "${BACKUP_AGE_RECIPIENT:-}" ] || fail "не задан BACKUP_AGE_RECIPIENT (публичный ключ age)"
dir=/backups
name="dogovor-$(date +%Y%m%d-%H%M%S).dump.age"
tmp="$dir/.partial-$name"
pg_dump --format=custom --no-owner | age -r "$BACKUP_AGE_RECIPIENT" -o "$tmp" || { rm -f "$tmp"; fail "pg_dump или шифрование"; }
size=$(stat -c %s "$tmp")
[ "$size" -gt 1024 ] || { rm -f "$tmp"; fail "подозрительно маленький файл ($size байт)"; }
mv "$tmp" "$dir/$name"
# Article images (the uploads volume), same key; small, so a full copy each time.
up=""
if [ -d /uploads ]; then
  up="uploads-$(date +%Y%m%d-%H%M%S).tar.age"
  tar -C /uploads -cf - . | age -r "$BACKUP_AGE_RECIPIENT" -o "$dir/.partial-$up" || { rm -f "$dir/.partial-$up"; fail "архив картинок статей"; }
  mv "$dir/.partial-$up" "$dir/$up"
fi
date +%s > "$dir/.last-ok"
find "$dir" \( -name 'dogovor-*.dump.age' -o -name 'uploads-*.tar.age' \) -mtime +"${BACKUP_KEEP_DAYS:-14}" -delete
if [ -n "${BACKUP_S3_REMOTE:-}" ]; then
  for f in "$name" ${up:+"$up"}; do rclone copy "$dir/$f" "$BACKUP_S3_REMOTE" || fail "копия в хранилище S3 не отправлена (локальная копия есть)"; done
  rclone delete --min-age "${BACKUP_KEEP_DAYS:-14}d" "$BACKUP_S3_REMOTE" --include 'dogovor-*.dump.age' --include 'uploads-*.tar.age' || true
fi
echo "backup ok: $name ($size bytes)"
