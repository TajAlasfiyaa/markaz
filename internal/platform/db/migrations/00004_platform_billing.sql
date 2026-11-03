-- +goose Up
-- Where centers send their subscription payments: the platform's own
-- accounts, not any center's.
CREATE TABLE platform_payment_accounts (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    label          text NOT NULL,
    account_name   text NOT NULL,
    account_number text NOT NULL,
    sort_order     integer NOT NULL DEFAULT 0
);

ALTER TABLE subscription_payments ADD COLUMN reject_reason text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE subscription_payments DROP COLUMN reject_reason;
DROP TABLE platform_payment_accounts;
