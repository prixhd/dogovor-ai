-- +goose Up
-- Payment requisites of the state duty for the two courts the payment slip
-- covers. ours: what the slip prints; seen: what the daily check last read
-- on the court's own slip (compared in the admin). Seeded from the courts'
-- slips of 05.12.2026.
CREATE TABLE duty_requisites (
    court        text PRIMARY KEY CHECK (court IN ('msk', 'mo')),
    ours         jsonb NOT NULL,
    seen         jsonb,
    status       text NOT NULL DEFAULT 'ok' CHECK (status IN ('ok', 'mismatch', 'check_failed')),
    fail_count   int NOT NULL DEFAULT 0,
    checked_at   timestamptz,
    confirmed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    confirmed_at timestamptz
);

INSERT INTO duty_requisites (court, ours) VALUES
('msk', '{"payee": "Казначейство России (ФНС России)", "inn": "7727406020", "kpp": "770701001", "account": "03100643000000018500", "bank": "ОКЦ № 7 ГУ Банка России по ЦФО//УФК по Тульской области, г. Тула", "bik": "017003983", "corrAccount": "40102810445370000059", "oktmo": "45914000", "kbk": "18210801000011050110", "purpose": "Государственная пошлина за рассмотрение иска в Арбитражном суде города Москвы"}'),
('mo', '{"payee": "Казначейство России (ФНС России)", "inn": "7727406020", "kpp": "770701001", "account": "03100643000000018500", "bank": "ОКЦ № 7 ГУ Банка России по ЦФО//УФК по Тульской области, г. Тула", "bik": "017003983", "corrAccount": "40102810445370000059", "oktmo": "45378000", "kbk": "18210801000011050110", "purpose": "Государственная пошлина за рассмотрение иска в Арбитражном суде Московской области/заявления в Арбитражном суде Московской области к (наименование ответчика/заинтересованного лица) о (предмет спора) по делу (№ дела указывается если осуществляется доплата государственной пошлины)"}');

-- +goose Down
DROP TABLE duty_requisites;
