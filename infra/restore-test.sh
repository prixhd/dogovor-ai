#!/bin/bash
# Full restore drill on the local production stack (make prod-local first):
# create data through the site → backup → decrypt with the owner's private
# key → restore into an EMPTY database → decrypt every document and card.
set -euo pipefail
cd "$(dirname "$0")/.."
compose() { ENV_FILE=prod-local.env docker compose --env-file infra/prod-local.env -f infra/docker-compose.prod.yml -p dogovor-prodlocal "$@"; }
site=https://localhost
jar=$(mktemp)
trap 'rm -f "$jar"' EXIT

echo "1. Data through the site"
email="restore-$(date +%s)@example.test"
curl -sk -c "$jar" -b "$jar" -o /dev/null -w "   register %{http_code}\n" -X POST "$site/api/auth/register" \
  -H "Content-Type: application/json" -H "Origin: $site" \
  -d "{\"email\":\"$email\",\"password\":\"restore-test-password\",\"consent\":true}"
csrf=$(awk '$6=="csrf_token" {print $7}' "$jar")
curl -sk -c "$jar" -b "$jar" -o /dev/null -w "   card %{http_code}\n" -X POST "$site/api/parties" \
  -H "Content-Type: application/json" -H "Origin: $site" -H "X-CSRF-Token: $csrf" \
  -d '{"kind":"person","title":"Проверка восстановления","data":{"name":"Иванов Иван","passport":"4510 123456"}}'

echo "2. Backup"
compose exec -T backup /ops/backup.sh
file=$(compose exec -T backup sh -c 'ls -1t /backups/dogovor-*.dump.age | head -1' | tr -d '\r')
echo "   $file"

echo "3. Restore into an empty database (private key: infra/.prod-local/age.key)"
compose exec -T postgres dropdb -U dogovor --if-exists dogovor_restore
compose run --rm -T --user "$(id -u)" -v "$PWD/infra/.prod-local/age.key:/key:ro" backup restore "$file" dogovor_restore

echo "4. Decrypt every document and card in the restored database"
# Same command as docs/runbook.md: the password never appears on a command line
# (DATABASE_URL is expanded inside the container).
# shellcheck disable=SC2016
compose exec -T api sh -c 'DATABASE_URL=$(echo "$DATABASE_URL" | sed "s#/dogovor?#/dogovor_restore?#") /app/admin -check-data'

compose exec -T postgres dropdb -U dogovor dogovor_restore
echo "Restore drill passed."
