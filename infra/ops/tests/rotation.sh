#!/bin/bash
# Isolated fixture. Never point at a real bucket.
set -euo pipefail
cd "$(dirname "$0")/.."
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
failed() { exit 1; }
rclone() {
  case "$1" in
    copy) return 0 ;;
    delete) return "${delete_status:-0}" ;;
    lsf) echo "${left:-}" ;;
    *) exit 2 ;;
  esac
}
BACKUP_S3_REMOTE=test:
name=dogovor-new.dump.age
up=
fail() { failed; }
touch "$dir/$name" "$dir/other"
touch -t 202001010000 "$dir/dogovor-old.dump.age" "$dir/uploads-old.tar.age" "$dir/other"
source ./rotate.sh
[[ ! -e $dir/dogovor-old.dump.age && ! -e $dir/uploads-old.tar.age && -e $dir/other && -e $dir/$name ]]
if (delete_status=1; source ./rotate.sh); then exit 1; fi
if (left=stale; source ./rotate.sh); then exit 1; fi
echo 'rotation tests passed'
