CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS catalog_skus (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    description TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 19900),
    currency TEXT NOT NULL DEFAULT 'thb' CHECK (currency = 'thb'),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_catalog_skus_active_category
    ON catalog_skus (is_active, category, amount_minor);

CREATE TABLE IF NOT EXISTS orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_session_hash TEXT NOT NULL,
    sku_id TEXT NOT NULL REFERENCES catalog_skus(id),
    item_name TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 99999900),
    currency TEXT NOT NULL DEFAULT 'thb' CHECK (currency = 'thb'),
    status TEXT NOT NULL DEFAULT 'unpaid' CHECK (status IN ('unpaid', 'paid')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_orders_owner_status
    ON orders (owner_session_hash, status, updated_at DESC);

CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id),
    owner_session_hash TEXT NOT NULL,
    stripe_payment_intent_id TEXT NULL UNIQUE,
    cardholder_name TEXT NOT NULL,
    email TEXT NOT NULL,
    card_brand TEXT NULL,
    card_last4 CHAR(4) NULL,
    exp_month SMALLINT NULL CHECK (exp_month IS NULL OR (exp_month >= 1 AND exp_month <= 12)),
    exp_year SMALLINT NULL CHECK (exp_year IS NULL OR exp_year >= 2024),
    amount_minor BIGINT NOT NULL CHECK (amount_minor >= 1000 AND amount_minor <= 99999900),
    currency TEXT NOT NULL DEFAULT 'thb' CHECK (currency = 'thb'),
    status TEXT NOT NULL CHECK (status IN (
        'creating',
        'requires_payment_method',
        'requires_action',
        'processing',
        'succeeded',
        'canceled',
        'failed'
    )),
    failure_code TEXT NULL,
    last_stripe_event_created_at BIGINT NOT NULL DEFAULT 0,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_one_active_or_paid_per_order
    ON payments (order_id)
    WHERE status NOT IN ('canceled', 'failed');

CREATE INDEX IF NOT EXISTS idx_payments_owner_created
    ON payments (owner_session_hash, created_at DESC);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    owner_session_hash TEXT NOT NULL,
    idempotency_key TEXT NOT NULL CHECK (char_length(idempotency_key) BETWEEN 8 AND 128),
    request_hash CHAR(64) NOT NULL,
    payment_id UUID NULL REFERENCES payments(id),
    status TEXT NOT NULL CHECK (status IN ('in_progress', 'completed', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_session_hash, idempotency_key)
);

CREATE TABLE IF NOT EXISTS stripe_webhook_events (
    event_id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    payment_id UUID NULL REFERENCES payments(id),
    stripe_created_at BIGINT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
