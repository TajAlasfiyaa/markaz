-- +goose Up

-- Plans hold platform prices. Prices change often, so they live here and are
-- edited from the admin panel instead of being hardcoded.
CREATE TABLE plans (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    module      text NOT NULL CHECK (module IN ('auto_reply', 'group_schedule', 'bulk_broadcast')),
    name        text NOT NULL,
    price_sdg   numeric(14, 2) NOT NULL CHECK (price_sdg >= 0),
    period_days integer NOT NULL DEFAULT 30 CHECK (period_days > 0),
    limits      jsonb NOT NULL DEFAULT '{}',
    active      boolean NOT NULL DEFAULT true,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tenants (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name             text NOT NULL,
    owner_phone      text NOT NULL,
    status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'suspended')),
    timezone         text NOT NULL DEFAULT 'Africa/Khartoum',
    registration_seq integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id     bigint REFERENCES tenants (id) ON DELETE CASCADE,
    email         text NOT NULL,
    password_hash text NOT NULL,
    role          text NOT NULL CHECK (role IN ('owner', 'staff', 'superadmin')),
    last_login_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- Only platform admins live outside a tenant.
    CHECK ((role = 'superadmin') = (tenant_id IS NULL))
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));
CREATE INDEX users_tenant_idx ON users (tenant_id);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

CREATE TABLE tenant_settings (
    tenant_id                bigint PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    welcome_text             text NOT NULL DEFAULT '',
    faq                      jsonb NOT NULL DEFAULT '[]',
    usd_rate                 numeric(14, 4) CHECK (usd_rate > 0),
    usd_rate_updated_at      timestamptz,
    human_pause_hours        integer NOT NULL DEFAULT 12 CHECK (human_pause_hours > 0),
    conversation_ttl_minutes integer NOT NULL DEFAULT 120 CHECK (conversation_ttl_minutes > 0),
    id_retention_days        integer NOT NULL DEFAULT 60 CHECK (id_retention_days > 0),
    accept_text              text NOT NULL DEFAULT '',
    reject_text              text NOT NULL DEFAULT ''
);

CREATE TABLE files (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id       bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    registration_id bigint,
    kind            text NOT NULL CHECK (kind IN ('id_document', 'receipt', 'media', 'subscription_receipt')),
    storage_key     text NOT NULL,
    content_type    text NOT NULL,
    size_bytes      bigint NOT NULL CHECK (size_bytes >= 0),
    sha256          bytea NOT NULL,
    bank_trx_id     text,
    delete_after    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
-- Duplicate receipts are flagged, not rejected, so these are plain indexes.
CREATE INDEX files_sha_idx ON files (tenant_id, sha256);
CREATE INDEX files_trx_idx ON files (tenant_id, bank_trx_id) WHERE bank_trx_id IS NOT NULL;
CREATE INDEX files_delete_after_idx ON files (delete_after) WHERE delete_after IS NOT NULL;

CREATE TABLE entitlements (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    module     text NOT NULL CHECK (module IN ('auto_reply', 'group_schedule', 'bulk_broadcast')),
    starts_at  timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    limits     jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (expires_at > starts_at)
);
CREATE INDEX entitlements_tenant_idx ON entitlements (tenant_id, module, expires_at);

CREATE TABLE subscription_payments (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id       bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    plan_id         bigint NOT NULL REFERENCES plans (id),
    months          integer NOT NULL CHECK (months > 0),
    amount_sdg      numeric(14, 2) NOT NULL CHECK (amount_sdg >= 0),
    receipt_file_id bigint REFERENCES files (id),
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_by     bigint REFERENCES users (id),
    reviewed_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscription_payments_status_idx ON subscription_payments (status, created_at);

-- A tenant links one or more WhatsApp numbers. The whatsmeow keys for each
-- number live in the separate "whatsmeow" schema, joined by jid.
CREATE TABLE devices (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id        bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    role             text NOT NULL CHECK (role IN ('registration', 'marketing')),
    jid              text UNIQUE,
    status           text NOT NULL DEFAULT 'new'
                     CHECK (status IN ('new', 'connected', 'disconnected', 'logged_out')),
    paired_at        timestamptz,
    cooldown_until   timestamptz,
    last_seen_at     timestamptz,
    -- The lease makes sure only one process holds a number's connection.
    lease_owner      text,
    lease_expires_at timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX devices_tenant_idx ON devices (tenant_id);

CREATE TABLE device_groups (
    device_id   bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    group_jid   text NOT NULL,
    tenant_id   bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        text NOT NULL DEFAULT '',
    is_admin    boolean NOT NULL DEFAULT false,
    is_announce boolean NOT NULL DEFAULT false,
    checked_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, group_jid)
);

CREATE TABLE contacts (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id     bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    jid           text NOT NULL,
    phone         text NOT NULL DEFAULT '',
    display_name  text NOT NULL DEFAULT '',
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, jid)
);

CREATE TABLE courses (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id           bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    title               text NOT NULL,
    description         text NOT NULL DEFAULT '',
    price               numeric(14, 2) NOT NULL CHECK (price >= 0),
    currency            text NOT NULL DEFAULT 'SDG' CHECK (currency IN ('SDG', 'USD')),
    starts_at           timestamptz,
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'open', 'closed')),
    students_group_link text NOT NULL DEFAULT '',
    intro_device_id     bigint REFERENCES devices (id) ON DELETE SET NULL,
    intro_group_jid     text,
    created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX courses_tenant_idx ON courses (tenant_id, status);

CREATE TABLE payment_accounts (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id      bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    label          text NOT NULL,
    account_name   text NOT NULL,
    account_number text NOT NULL,
    sort_order     integer NOT NULL DEFAULT 0
);
CREATE INDEX payment_accounts_tenant_idx ON payment_accounts (tenant_id, sort_order);

CREATE TABLE registration_fields (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    key        text NOT NULL,
    label      text NOT NULL,
    type       text NOT NULL CHECK (type IN ('text', 'image', 'file')),
    required   boolean NOT NULL DEFAULT true,
    sort_order integer NOT NULL DEFAULT 0,
    UNIQUE (tenant_id, key)
);

CREATE TABLE registrations (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id     bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    number        integer NOT NULL,
    course_id     bigint NOT NULL REFERENCES courses (id),
    contact_id    bigint NOT NULL REFERENCES contacts (id),
    data          jsonb NOT NULL DEFAULT '{}',
    -- What the student saw, e.g. "50 USD", and the SDG amount fixed when the
    -- registration started, so a later exchange-rate change does not move it.
    price_shown   text NOT NULL DEFAULT '',
    amount_sdg    numeric(14, 2),
    status        text NOT NULL DEFAULT 'collecting'
                  CHECK (status IN ('collecting', 'pending_review', 'approved', 'rejected', 'abandoned')),
    reject_reason text NOT NULL DEFAULT '',
    reviewed_by   bigint REFERENCES users (id),
    reviewed_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, number)
);
CREATE INDEX registrations_review_idx ON registrations (tenant_id, status, created_at);

ALTER TABLE files
    ADD CONSTRAINT files_registration_fk FOREIGN KEY (registration_id) REFERENCES registrations (id) ON DELETE CASCADE;

CREATE TABLE conversations (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id       bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id       bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    contact_id      bigint NOT NULL REFERENCES contacts (id) ON DELETE CASCADE,
    state           text NOT NULL DEFAULT 'idle'
                    CHECK (state IN ('idle', 'browsing', 'collecting', 'awaiting_receipt', 'done')),
    step            text NOT NULL DEFAULT '',
    registration_id bigint REFERENCES registrations (id) ON DELETE SET NULL,
    expires_at      timestamptz,
    paused_until    timestamptz,
    pause_reason    text CHECK (pause_reason IN ('asked_human', 'staff_replied')),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (device_id, contact_id)
);
CREATE INDEX conversations_paused_idx ON conversations (tenant_id, paused_until) WHERE paused_until IS NOT NULL;

-- Message ids already handled, so a reconnect never answers the same message twice.
CREATE TABLE processed_messages (
    device_id   bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    message_id  text NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, message_id)
);
CREATE INDEX processed_messages_age_idx ON processed_messages (received_at);

-- Ids of messages the bot sent, so a staff reply from the phone can be told apart.
CREATE TABLE bot_messages (
    device_id  bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    message_id text NOT NULL,
    sent_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, message_id)
);
CREATE INDEX bot_messages_age_idx ON bot_messages (sent_at);

CREATE TABLE schedule_templates (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name      text NOT NULL
);

CREATE TABLE schedule_template_items (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    template_id   bigint NOT NULL REFERENCES schedule_templates (id) ON DELETE CASCADE,
    offset_days   integer NOT NULL,
    time_of_day   time NOT NULL,
    body          text NOT NULL,
    media_file_id bigint REFERENCES files (id) ON DELETE SET NULL,
    group_action  text NOT NULL DEFAULT 'none' CHECK (group_action IN ('none', 'open', 'close')),
    sort_order    integer NOT NULL DEFAULT 0
);

-- Each message keeps its offset from the course start, so send_at can be
-- recomputed when the start date moves.
CREATE TABLE scheduled_messages (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id     bigint NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    course_id     bigint NOT NULL REFERENCES courses (id) ON DELETE CASCADE,
    device_id     bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    group_jid     text NOT NULL,
    offset_days   integer NOT NULL,
    time_of_day   time NOT NULL,
    send_at       timestamptz NOT NULL,
    body          text NOT NULL,
    media_file_id bigint REFERENCES files (id) ON DELETE SET NULL,
    group_action  text NOT NULL DEFAULT 'none' CHECK (group_action IN ('none', 'open', 'close')),
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'missed')),
    grace_until   timestamptz NOT NULL,
    sent_at       timestamptz,
    error         text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX scheduled_messages_due_idx ON scheduled_messages (status, send_at);
CREATE INDEX scheduled_messages_course_idx ON scheduled_messages (course_id);

CREATE TABLE notifications (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id bigint REFERENCES tenants (id) ON DELETE CASCADE,
    channel   text NOT NULL CHECK (channel IN ('whatsapp', 'email')),
    kind      text NOT NULL,
    target    text NOT NULL,
    sent_at   timestamptz,
    error     text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id   bigint REFERENCES tenants (id) ON DELETE CASCADE,
    user_id     bigint REFERENCES users (id) ON DELETE SET NULL,
    action      text NOT NULL,
    target_type text NOT NULL DEFAULT '',
    target_id   bigint,
    details     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_tenant_idx ON audit_log (tenant_id, created_at);

-- whatsmeow keeps its own tables (keys, sessions, contacts) in this schema.
CREATE SCHEMA IF NOT EXISTS whatsmeow;

-- +goose Down
DROP SCHEMA IF EXISTS whatsmeow CASCADE;
DROP TABLE audit_log;
DROP TABLE notifications;
DROP TABLE scheduled_messages;
DROP TABLE schedule_template_items;
DROP TABLE schedule_templates;
DROP TABLE bot_messages;
DROP TABLE processed_messages;
DROP TABLE conversations;
ALTER TABLE files DROP CONSTRAINT files_registration_fk;
DROP TABLE registrations;
DROP TABLE registration_fields;
DROP TABLE payment_accounts;
DROP TABLE courses;
DROP TABLE contacts;
DROP TABLE device_groups;
DROP TABLE devices;
DROP TABLE subscription_payments;
DROP TABLE entitlements;
DROP TABLE files;
DROP TABLE tenant_settings;
DROP TABLE sessions;
DROP TABLE users;
DROP TABLE tenants;
DROP TABLE plans;
