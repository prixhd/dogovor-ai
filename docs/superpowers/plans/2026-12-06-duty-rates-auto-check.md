# Ставки госпошлины из базы со сверкой — план

**Spec:** `docs/superpowers/specs/2026-12-06-duty-rates-auto-check-design.md`

## Общие правила
- Ставки в JSON (общий для Go и TS): `{"general": Scale, "arbitration": Scale, "fixed": {"appeal"|"cassation"|"supreme"|"nonproperty": {"person": n, "org": n}}}`, где `Scale = {"bands": [{"upTo": n|null, "base", "over", "rate"}], "cap", "orderFloor", "orderShare", "writShare"}`; `upTo: null` — без верхней границы.
- Тексты формул при нынешних ставках не меняются: `testdata/duty-cases.json` проходит без правок.

## Задача 1. Расчёт по переданным ставкам (Go)
- `calc.DutyRates`, `calc.DutyScale`, `calc.DutyBand` (JSON как выше), `calc.DefaultDutyRates()` читает `testdata`-совместимый набор (встроен через `embed` из `calc/rates_default.json`, тот же файл, что использует TS-тест).
- `StateDuty(rates DutyRates, court, kind, amount, party)`; `DutyQuery.Results(rates)`.
- `(DutyScale) Validate() error`, `(DutyRates) Validate() error`: ступени подряд, непрерывны (±1 ₽), растут, последняя без границы, проценты в (0;1), доли в (0;1], фиксированные суммы > 0.
- Тесты: общие случаи с `DefaultDutyRates()`; изменённые ставки дают другую сумму; `Validate` ловит разрыв, убывание, отсутствие фиксированной суммы.

## Задача 2. Разбор скрипта суда
- `calc.CourtScriptURL(page []byte) (string, error)` — `/js/app.js?v=…` со страницы калькулятора.
- `calc.ParseCourtCalc(js []byte) (CourtRates, error)`, `CourtRates{Arbitration DutyScale; Fixed map[string]map[string]float64}`; итог проходит `Validate`.
- Тесты: фрагмент нынешнего скрипта (сохранён в `testdata/court-calc.js`) даёт ровно нынешние ставки; другие имена переменных читаются; изменённая ставка читается; сломанная/непоследовательная шкала — ошибка.

## Задача 3. Хранение и сверка
- Миграция `00022_duty_rates.sql`: таблица `duty_rates` (id = 'current'), начальные `ours` = `rates_default.json`.
- `store.GetDutyRates`, `SaveDutyRatesCheck` (отбрасывает итог, если подтвердили во время проверки), `ConfirmDutyRates(actor, checkedAt)` (`ErrNothingSeen`, `ErrRequisitesStale`-аналог `ErrRatesStale`).
- `server.nextRatesState` (как `nextState`), `checkDutyRatesOnce`, запуск в `RunRequisitesCheck`-цикле.
- Тесты: начальные ставки в базе = `rates_default.json`; переходы состояния (совпало / изменилось — одно сообщение / та же разница — без сообщения / 3 неудачи); подтверждение устаревшей проверки — 409; httptest-сервер вместо суда.

## Задача 4. API и чат
- `GET /duty/rates` (публично): `{rates, changed, checkedAt, courtCalcUrl}`; `/calc/duty` и ИИ-чат считают по ставкам из базы; при `changed` ИИ получает строку-предупреждение.
- `GET /admin/duty-rates`, `POST /admin/duty-rates/confirm` (раздел реквизитов, только администратор, журнал).
- Тесты: публичный ответ; подтверждение меняет расчёт; не-администратор — 403.

## Задача 5. Сайт
- `lib/duty.ts`: `stateDuty(rates, …)`, тип `DutyRates`, без зашитых ставок; vitest на общих случаях с `rates_default.json`.
- Страница калькулятора загружает ставки на сервере; если не загрузились — «Калькулятор пошлины временно недоступен»; при `changed` — предупреждение со ссылкой на калькулятор суда.
- Админка «Реквизиты пошлины»: блок «Ставки арбитражного суда» с таблицей «у нас / у суда» и «Применить ставки суда».
- e2e: калькулятор считает; админ видит блок.

## Задача 6. Проверки и документы
- `make lint`, vitest, tsc, go test, e2e ×2; ревью; `decisions.md`, `STATUS.md`, `runbook.md`, `admin-guide.md`, `02-product-spec.md` (открытый вопрос про ст. 333.19); коммит.
