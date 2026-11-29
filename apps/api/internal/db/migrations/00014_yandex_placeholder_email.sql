-- +goose Up
-- Yandex accounts without an address got a made-up one on a real-looking
-- domain; move them to the reserved .invalid zone, where no mail is sent.
UPDATE users SET email = replace(email, '@users.dogovor.ai', '@users.invalid')
WHERE email LIKE 'yandex-%@users.dogovor.ai';

-- +goose Down
UPDATE users SET email = replace(email, '@users.invalid', '@users.dogovor.ai')
WHERE email LIKE 'yandex-%@users.invalid';
