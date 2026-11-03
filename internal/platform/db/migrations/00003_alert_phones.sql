-- +goose Up
-- Numbers that get a WhatsApp alert for a new registration or a student
-- asking for a person. Empty means the owner's number from signup.
ALTER TABLE tenant_settings ADD COLUMN alert_phones text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE tenant_settings DROP COLUMN alert_phones;
