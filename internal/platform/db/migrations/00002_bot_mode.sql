-- +goose Up
-- A center tries the bot from its own phones before every student sees it:
-- off answers nobody, test answers only test_phones, on answers everyone.
ALTER TABLE tenant_settings
    ADD COLUMN bot_mode    text NOT NULL DEFAULT 'off' CHECK (bot_mode IN ('off', 'test', 'on')),
    ADD COLUMN test_phones text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE tenant_settings DROP COLUMN test_phones, DROP COLUMN bot_mode;
