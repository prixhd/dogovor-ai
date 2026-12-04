# Правки Алика, этап 4: мелочи — план

**Goal:** закрыть 8 мелочей этапов 1–3. **Spec:** `docs/superpowers/specs/2026-12-05-ali-edits-5-minors-design.md`.

## Review Focus
1. Карточка в истории только у ответа на вопрос о пошлине, у остальных — нет.
2. Цена из предыдущего сообщения не превращает старые суммы в карточку на постороннем вопросе.
3. Tab внутри «Ещё» не закрывает меню; Tab наружу — закрывает.
4. Telegram-ссылка с лишним путём (`t.me/name/123`) не становится ссылкой.

### Task 1 (Go): `tagRe` + `<duty>`; правило НК; разбор цены; карточка в `getConversation`. Тесты: `guard_test`, `ai_duty_test`, `duty_test`, `ai_history_test`.
### Task 2 (web): история с `duty`; «Ещё»; `/check`; `telegramName`. Тесты: Vitest `siteInfo`, e2e `ai-section`, `header`, `demo`/конструктор.
### Task 3: полный прогон, e2e ×2, ревью, документы.
