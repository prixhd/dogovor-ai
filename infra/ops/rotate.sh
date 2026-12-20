#!/bin/bash
# Sourced by backup.sh, after creating the new encrypted files.
days=${BACKUP_KEEP_DAYS:-14}
patterns=(--include 'dogovor-*.dump.age' --include 'uploads-*.tar.age')
if [ -n "${BACKUP_S3_REMOTE:-}" ]; then
  for f in "$name" ${up:+"$up"}; do
    rclone copy "$dir/$f" "$BACKUP_S3_REMOTE" || fail "копия в хранилище S3 не отправлена (локальная копия есть)"
  done
  rclone delete --min-age "${days}d" "$BACKUP_S3_REMOTE" "${patterns[@]}" || fail "ошибка очистки S3"
  stale=$(rclone lsf -R --files-only --min-age "${days}d" "$BACKUP_S3_REMOTE" "${patterns[@]}") || fail "ошибка проверки очистки S3"
  [ -z "$stale" ] || fail "в S3 остались просроченные копии"
fi
find "$dir" -type f \( -name 'dogovor-*.dump.age' -o -name 'uploads-*.tar.age' \) -mtime "+$((days-1))" -delete || fail "ошибка локальной очистки"
