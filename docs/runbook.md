# Runbook: сервер договор.ai

Как развернуть, обновить, откатить и восстановить сайт на одном VPS (Ubuntu 24.04). Всё ниже проверено локально (`make prod-local`, `make restore-test`); на настоящем сервере остаётся подставить адрес, домен и ключи.

## Что работает на сервере

| Сервис | Что делает | Наружу |
|---|---|---|
| `caddy` | HTTPS (сертификат Let's Encrypt выпускается и продлевается сам), HSTS, сжатие, `www` → основной домен | 80, 443 |
| `web` | сайт Next.js | нет |
| `api` | API на Go (миграции базы применяются при старте) | нет |
| `postgres` | база | нет |
| `backup` | ежедневно в 03:00 (МСК): зашифрованные копии базы и картинок статей | нет |
| `monitor` | раз в минуту: API, сайт через Caddy, место на диске, свежесть бэкапа; сообщения в Telegram | нет |

Команды ниже выполняются на сервере под `deploy` из `/opt/dogovor` с сокращением:

```bash
cd /opt/dogovor && C="docker compose --env-file .env -f infra/docker-compose.prod.yml"
```

Файлы: `infra/docker-compose.prod.yml`, `infra/Caddyfile`, `infra/ops/` (бэкап, восстановление, монитор), `infra/server-setup.sh`, `infra/deploy.sh`.

## Ключи: где лежат

| Ключ | На сервере (`/opt/dogovor/.env`, права 600) | У владельца, вне сервера |
|---|---|---|
| `DATA_KEY` (шифрование документов и карточек) | да | **обязательно копия** — без неё бэкап бесполезен |
| `MFA_KEY` (2FA сотрудников) | да | копия (без неё сотрудники подключат 2FA заново) |
| Закрытый ключ `age` (расшифровка бэкапов) | **нет** | **только здесь** (менеджер паролей, флешка в сейфе) |
| Публичный ключ `age` (`BACKUP_AGE_RECIPIENT`) | да | — |
| `POSTGRES_PASSWORD`, ключи ИИ, SMTP, Яндекс ID, Telegram | да | по желанию |

Ключи генерируются так:

```bash
openssl rand -base64 32
```

Пара ключей `age` (один раз, на своём компьютере; `brew install age` или `apt install age`):

```bash
age-keygen -o dogovor-backup.key
```

Строка `public key: age1…` — это `BACKUP_AGE_RECIPIENT`. Файл `dogovor-backup.key` на сервер не копировать.

## Первое развёртывание

1. **Сервер:** VPS в России, Ubuntu 24.04, от 2 ГБ памяти, 30 ГБ диска. DNS: запись `A` домена (и `www`) на адрес сервера.
2. **Настройка сервера** (под root, один раз; повторный запуск безопасен). Скопировать скрипт и запустить с вашим публичным SSH-ключом:

   ```bash
   scp infra/server-setup.sh root@АДРЕС:/root/
   ```

   ```bash
   ssh root@АДРЕС 'SSH_PUBKEY="ssh-ed25519 AAAA… вы@ноутбук" bash /root/server-setup.sh'
   ```

   После этого вход под root и по паролю выключен. Пользователи: `deploy` — запускает сайт (без sudo), `ops` — обслуживание сервера (`sudo`). **Не закрывайте сессию root, пока не проверите** `ssh deploy@АДРЕС` и `ssh ops@АДРЕС` + `sudo -v`. Обновления безопасности ставятся сами; если им нужна перезагрузка, сервер перезагружается в 04:30 (после бэкапа в 03:00), контейнеры поднимаются сами.
3. **Ключ для чтения репозитория** (под `deploy`):

   ```bash
   ssh-keygen -t ed25519 -N "" -f ~/.ssh/id_ed25519 && cat ~/.ssh/id_ed25519.pub
   ```

   Добавить строку в GitHub → репозиторий → Settings → Deploy keys (без права записи). Затем:

   ```bash
   git clone git@github.com:ВЛАДЕЛЕЦ/РЕПОЗИТОРИЙ.git /opt/dogovor
   ```
4. **Настройки:** `cp .env.example .env && chmod 600 .env`, заполнить раздел «Сервер» и ключи (см. таблицу выше): `DOMAIN`, `POSTGRES_PASSWORD`, `DATA_KEY`, `MFA_KEY`, `COOKIE_SECURE=true`, SMTP, ИИ, `BACKUP_AGE_RECIPIENT`, Telegram. Положить сертификат Минцифры для GigaChat в `certs/russian_trusted_root_ca_pem.crt`.
5. **Запуск:**

   ```bash
   cd /opt/dogovor && FORCE=1 infra/deploy.sh
   ```

   Первый запуск собирает образы (5–10 минут). Проверка: `https://ДОМЕН` открывается, в группу Telegram пришло «🚀 Выложена версия» и «ℹ️ Монитор запущен».
6. **Первый администратор:** зарегистрироваться на сайте, затем

   ```bash
   $C exec api /app/admin -email you@example.ru -role admin
   ```

   и сразу подключить 2FA в админке.
7. **Проверить бэкап в первый же день:**

   ```bash
   $C exec backup /ops/backup.sh
   ```

   Затем пройти «Восстановление» ниже на копии (в новую базу) — так проверяется, что ваш закрытый ключ `age` подходит.

## Обновление

**Автоматически:** после зелёного CI на `main` workflow `deploy` заходит на сервер и запускает `infra/deploy.sh`. Нужны секреты репозитория (Settings → Secrets → Actions):

| Секрет | Значение |
|---|---|
| `DEPLOY_HOST` | адрес сервера |
| `DEPLOY_USER` | `deploy` |
| `DEPLOY_SSH_KEY` | закрытый ключ, созданный только для GitHub (`ssh-keygen -t ed25519 -N "" -f ci-deploy`) |
| `DEPLOY_KNOWN_HOSTS` | вывод `ssh-keyscan -t ed25519 АДРЕС` (проверка, что подключаемся к своему серверу) |

Публичную часть ключа CI добавить на сервере в `~deploy/.ssh/authorized_keys` **с ограничением** — этот ключ может только запустить выкладку, а не открыть оболочку (пользователь `deploy` в группе docker, а это почти root):

```text
restrict,command="/opt/dogovor/infra/deploy.sh" ssh-ed25519 AAAA… ci-deploy
```

Workflow передаёт хеш коммита, который проверил CI; `deploy.sh` выкладывает именно его и только если он есть в `main`. Повторный запуск `server-setup.sh` эту строку не удаляет. Без `DEPLOY_HOST` workflow просто пропускается.

**Вручную:**

```bash
ssh deploy@АДРЕС 'cd /opt/dogovor && infra/deploy.sh'
```

Вручную `deploy.sh` берёт свежий `origin/main` (можно передать хеш коммита аргументом), пересобирает и ждёт, пока все сервисы станут здоровыми (до 5 минут). Если новая версия не поднялась, он **сам возвращает предыдущую** и пишет в Telegram «🔴 Выкладка … не удалась».

## Откат вручную

Если версия поднялась, но работает неправильно:

```bash
cd /opt/dogovor && git log --oneline -5
```

```bash
git reset --hard ХЕШ_ХОРОШЕЙ_ВЕРСИИ && $C up -d --build --wait
```

Следующий автодеплой снова возьмёт `main`, поэтому плохой коммит нужно отменить в репозитории (`git revert`). Миграции базы назад не откатываются: если новая версия изменила схему, сначала проверьте, что старая с ней работает (миграции у нас только добавляют), иначе — восстановление из бэкапа.

## Восстановление из бэкапа

Копии лежат в томе `backups` (14 дней) и, если настроено, в S3: `dogovor-ДАТА.dump.age` (база) и `uploads-ДАТА.tar.age` (картинки статей).

1. Положить закрытый ключ `age` на сервер **временно**:

   ```bash
   scp dogovor-backup.key deploy@АДРЕС:/tmp/age.key
   ```
2. Выбрать копию и восстановить её в **новую** базу (рабочую скрипт не трогает):

   ```bash
   $C exec backup ls -lt /backups
   ```

   ```bash
   $C run --rm -v /tmp/age.key:/key:ro backup restore /backups/dogovor-ДАТА.dump.age dogovor_restore
   ```
3. Проверить, что всё расшифровывается ключом `DATA_KEY` из `.env`:

   ```bash
   $C exec api sh -c 'DATABASE_URL=$(echo "$DATABASE_URL" | sed "s#/dogovor?#/dogovor_restore?#") /app/admin -check-data'
   ```

   Ожидается «не расшифровано: 0».
4. Переключить сайт на восстановленную базу:

   ```bash
   $C stop web api
   ```

   ```bash
   $C exec postgres psql -U dogovor -d postgres -c "ALTER DATABASE dogovor RENAME TO dogovor_old" -c "ALTER DATABASE dogovor_restore RENAME TO dogovor"
   ```

   ```bash
   $C up -d --wait
   ```

   `dogovor_old` удалить после проверки (`dropdb -U dogovor dogovor_old`).
5. Картинки статей, если пропали:

   ```bash
   $C run --rm -v /tmp/age.key:/key:ro -v dogovor-prod_uploads:/restore --entrypoint sh backup -c 'age -d -i /key /backups/uploads-ДАТА.tar.age | tar -C /restore -xf -'
   ```
6. Удалить ключ с сервера: `rm /tmp/age.key`.

Локальная репетиция всего круга: `make prod-local && make restore-test`.

**Сервер потерян целиком:** новый сервер по «Первому развёртыванию» с **тем же** `DATA_KEY` (и `MFA_KEY`), затем копию из S3 (`rclone copy` или скачать из консоли хранилища) положить в том `backups` и пройти шаги 1–6. Без S3 копии живут только на самом сервере — поэтому копию в другое хранилище стоит настроить сразу.

## Что делать при аварии

| Сообщение в Telegram | Что проверить |
|---|---|
| 🔴 API не отвечает | `$C ps`, `$C logs --tail 100 api`. Частые причины: база не поднялась, неверный `DATA_KEY` (API не стартует с другим ключом — так и задумано). |
| 🔴 Сайт не отвечает | `$C logs --tail 100 caddy web`. Сертификат: DNS указывает на сервер, порты 80/443 открыты. |
| 🔴 Мало места на диске | `df -h`, `docker system df`; `docker image prune -f`; старые бэкапы удаляются сами через 14 дней. |
| 🔴 Бэкап не сделан / устарел | `$C logs --tail 50 backup`; запустить вручную `$C exec backup /ops/backup.sh`. |
| 🔴 Выкладка не удалась | Сайт уже на прошлой версии. Причина — в журнале GitHub Actions и `$C logs api`. |

Контейнеры перезапускаются сами при падении (`restart: unless-stopped`) и после перезагрузки сервера.

**Монитор работает на том же сервере:** если сервер выключится целиком, сообщения не будет. Добавьте внешнюю проверку: бесплатный сервис проверки доступности (раз в 1–5 минут открывает `https://ДОМЕН`) с уведомлением на почту или в Telegram.

**Журналы:** `$C logs`. Docker хранит до 50 МБ на сервис. Содержимого документов в журналах нет; Caddy пишет путь запроса (токены из ссылок в письмах заменяются на `REDACTED`) и адрес клиента, сокращённый до сети (`docs/data-privacy.md`).

## Регулярно

- **Раз в месяц:** восстановить свежую копию в `dogovor_restore` (шаги 1–3) и удалить её — так проверяется, что бэкап и ключи рабочие.
- **Раз в квартал:** под `ops` — `sudo apt update && sudo apt upgrade` (несрочные обновления, не только безопасности) и `df -h`.
