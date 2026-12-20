SHELL := /bin/bash
-include .env
export

COMPOSE := docker compose -f infra/docker-compose.yml
# Integration tests use their own database (never the app's): see testutil.
TEST_DATABASE_URL ?= postgres://dogovor:dogovor@localhost:5432/dogovor_test?sslmode=disable
# Development-only key for staff 2FA secrets. Servers set their own MFA_KEY in .env.
ifeq ($(strip $(MFA_KEY)),)
MFA_KEY := ZGV2LW9ubHkta2V5LW5ldmVyLXVzZS1pbi1wcm9kISE=
endif
# Local mail goes to Mailpit (http://localhost:8025). Servers set their own SMTP_*.
ifeq ($(strip $(SMTP_HOST)),)
SMTP_HOST := localhost
SMTP_PORT := 1025
SMTP_TLS := none
SMTP_FROM := договор.ai <no-reply@dogovor.local>
endif
# Development-only key for documents and cards at rest. Servers set their own DATA_KEY.
ifeq ($(strip $(DATA_KEY)),)
DATA_KEY := ZGV2LW9ubHktZGF0YS1rZXktbmV2ZXItaW4tcHJvZCE=
endif

.PHONY: admin admin-mfa-reset ai-eval prod-local prod-local-down prod-local-reset restore-test load-test dev db up down stop clean ports-free test test-api test-web test-infra coverage lint lint-api lint-web e2e e2e-smoke e2e-build e2e-prod build

# Is our own container stack (api/web) running?
STACK_UP = [ -n "$$($(COMPOSE) --profile full ps --status running -q api web 2>/dev/null)" ]

## ports-free: fail early with a clear message if 3000/8080 are taken.
## With ALLOW_STACK=1 (used by `up`), ports held by our own containers are fine.
ports-free:
	@if [ "$(ALLOW_STACK)" = "1" ] && $(STACK_UP); then exit 0; fi; \
	for p in 3000 8080; do \
	  if lsof -nP -iTCP:$$p -sTCP:LISTEN >/dev/null 2>&1; then \
	    echo "Порт $$p занят:"; lsof -nP -iTCP:$$p -sTCP:LISTEN | tail -n +2; \
	    if $(STACK_UP); then echo "Это запущенные контейнеры договор.ai: сайт уже работает на http://localhost:3000. Остановить: make down"; \
	    else echo "Остановите процесс: make stop (локальный dev) или make down (контейнеры)."; fi; \
	    exit 1; \
	  fi; \
	done

## stop: kill locally running dev servers on 3000/8080 (never Docker itself)
stop:
	@for p in 3000 8080; do \
	  for pid in $$(lsof -ti tcp:$$p -sTCP:LISTEN 2>/dev/null); do \
	    case "$$(ps -p $$pid -o comm= 2>/dev/null)" in *[Dd]ocker*|*vpnkit*) ;; *) kill $$pid 2>/dev/null ;; esac; \
	  done; \
	done; \
	echo "Локальные dev-серверы остановлены"; \
	if $(STACK_UP); then echo "Контейнеры договор.ai ещё работают (остановить: make down)"; fi

## clean: remove Next.js build caches (fixes ENOENT .next/... errors)
clean:
	rm -rf apps/web/.next apps/web/.next-dev

## dev: start postgres in Docker, api and web locally with hot reload
dev: ports-free db
	@trap 'kill 0' EXIT; \
	(cd apps/api && go run ./cmd/api) & \
	(cd apps/web && npm run dev) & \
	wait

db:
	$(COMPOSE) up -d --wait postgres mailpit

## up: run the whole stack in containers
up:
	@grep -Eq '^MFA_KEY=[^[:space:]#]+' .env 2>/dev/null || { echo "Задайте MFA_KEY в .env (ключ для 2FA): openssl rand -base64 32"; exit 1; }
	@grep -Eq '^DATA_KEY=[^[:space:]#]+' .env 2>/dev/null || { echo "Задайте DATA_KEY в .env (ключ шифрования документов): openssl rand -base64 32"; exit 1; }
	@$(MAKE) --no-print-directory ports-free ALLOW_STACK=1
	$(COMPOSE) --profile full up -d --build --wait
	@echo "Готово: сайт http://localhost:3000, API http://localhost:8080/healthz"

down:
	$(COMPOSE) --profile full down

## admin: grant a role to a registered user (make admin EMAIL=you@example.ru [ROLE=admin])
admin:
	@if [ -z "$(EMAIL)" ]; then echo "Укажите почту: make admin EMAIL=you@example.ru [ROLE=admin|lawyer|editor|user]"; exit 1; fi
	@if $(STACK_UP); then \
	  $(COMPOSE) --profile full exec -T api /app/admin -email "$(EMAIL)" -role "$(or $(ROLE),admin)"; \
	else \
	  cd apps/api && go run ./cmd/admin -email "$(EMAIL)" -role "$(or $(ROLE),admin)"; \
	fi

## admin-mfa-reset: reset a staff member's 2FA and end their sessions (make admin-mfa-reset EMAIL=…)
admin-mfa-reset:
	@if [ -z "$(EMAIL)" ]; then echo "Укажите почту: make admin-mfa-reset EMAIL=you@example.ru"; exit 1; fi
	@if $(STACK_UP); then \
	  $(COMPOSE) --profile full exec -T api /app/admin -email "$(EMAIL)" -reset-mfa; \
	else \
	  cd apps/api && go run ./cmd/admin -email "$(EMAIL)" -reset-mfa; \
	fi

## ai-eval: typical questions against the real AI model from .env (spends tokens; not in CI)
ai-eval: test-db
	set -o pipefail; cd apps/api && AI_EVAL=1 TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test ./internal/server -run "$(or $(EVAL_RUN),TestAIEvalReal(Docs)?$$)" -count=1 -v -timeout 15m | grep -E "eval_(docs_)?test|--- |^(ok|FAIL)"

PROD_LOCAL = ENV_FILE=prod-local.env docker compose --env-file infra/prod-local.env -f infra/docker-compose.prod.yml -p dogovor-prodlocal

## prod-local: the production stack on this machine at https://localhost (Caddy's local certificate)
prod-local: db
	@infra/prod-local.sh
	$(PROD_LOCAL) up -d --build --wait
	@echo "Готово: https://localhost (сертификат локальный, браузер предупредит). Остановить: make prod-local-down"

prod-local-down:
	$(PROD_LOCAL) down

## prod-local-reset: stop and delete the local production data and keys
prod-local-reset:
	$(PROD_LOCAL) down -v
	rm -rf infra/.prod-local infra/prod-local.env

## restore-test: backup → decrypt → restore into an empty database → verify exports and deletions (isolated Docker)
restore-test:
	@infra/restore-test.sh

## load-test: 200 users on the local production stack with VPS limits (VUS=, HOLD=, PDF_VUS=)
load-test:
	VUS=$(or $(VUS),200) HOLD=$(or $(HOLD),3m) USERS=$(USERS) PDF_VUS=$(if $(filter undefined,$(origin PDF_VUS)),5,$(PDF_VUS)) infra/load/run.sh

test: test-api test-web test-infra

## test-infra: shell helpers of the deploy scripts
test-infra:
	infra/tests/envval_test.sh
	bash infra/tests/post_deploy_test.sh
	bash infra/ops/tests/rotation.sh
	bash infra/ops/tests/replay.sh
	bash infra/ops/tests/independent.sh

## test-db: create the separate test database (idempotent)
test-db: db
	@$(COMPOSE) exec -T postgres psql -U dogovor -d postgres -tc "SELECT 1 FROM pg_database WHERE datname = 'dogovor_test'" | grep -q 1 || \
	  $(COMPOSE) exec -T postgres psql -U dogovor -d postgres -c "CREATE DATABASE dogovor_test"

test-api: test-db
	cd apps/api && TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test ./... -count=1

test-web:
	cd apps/web && npm test --silent

## coverage: test coverage reports, no threshold (Go: total; web: apps/web/coverage/index.html)
coverage: test-db
	cd apps/api && TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test ./... -count=1 -coverprofile=/tmp/dogovor-cover.out >/dev/null && go tool cover -func=/tmp/dogovor-cover.out | tail -1
	cd apps/web && npx vitest run --coverage --silent

lint: lint-api lint-web

lint-api:
	cd apps/api && gofmt -l . | (! grep .) && go vet ./... && golangci-lint run ./...

lint-web:
	cd apps/web && npm run lint && npx tsc --noEmit

e2e:
	cd apps/web && npx playwright test

## e2e-smoke: the 7 main scenarios tagged @smoke (about a minute; needs make dev)
e2e-smoke:
	cd apps/web && npx playwright test --grep @smoke

## e2e-build: the full e2e on a production build, as CI runs it (steadier than next dev).
## Next to `make dev`: make e2e-build WEB_PORT=3001 API_PORT=8081 [E2E_ARGS="e2e/home.spec.ts"]
e2e-build: db
	infra/ops/e2e-build.sh $(E2E_ARGS)

## e2e-prod: CSP checks on a production build (static and cached pages only behave
## as in production there). Needs the API from `make dev` on :8080. Port 3100
## differs from APP_URL, so only the tests that make no state changes run.
e2e-prod:
	cd apps/web && npx next build && npm run check:render
	@cd apps/web && { ./node_modules/.bin/next start -p 3100 >/dev/null 2>&1 & pid=$$!; trap 'kill $$pid' EXIT; \
	for i in $$(seq 60); do curl -sf -o /dev/null http://localhost:3100/ && break; sleep 1; done; \
	E2E_BASE_URL=http://localhost:3100 npx playwright test e2e/csp.spec.ts -g "CSP:" --workers=1; }

build:
	cd apps/api && go build -o bin/api ./cmd/api
	cd apps/web && npm run build
