-- Migration 000006: Midtrans Snap Payment Gateway, Attempts, Refunds, and Idempotent Webhook Ledger
-- Additive and immutable migration preserving all existing manual payment records.

ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS provider                TEXT NOT NULL DEFAULT 'manual'
        CHECK (provider IN ('manual', 'midtrans_snap')),
    ADD COLUMN IF NOT EXISTS provider_order_id       TEXT,
    ADD COLUMN IF NOT EXISTS provider_transaction_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_payment_type   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS provider_status         TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS fraud_status            TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS snap_token              TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS snap_redirect_url       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS expires_at              TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS refunded_amount         BIGINT NOT NULL DEFAULT 0 CHECK (refunded_amount >= 0);

CREATE UNIQUE INDEX IF NOT EXISTS payments_provider_order_id_uq
    ON payments (provider_order_id)
    WHERE provider_order_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS payment_attempts (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id        UUID        NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    provider          TEXT        NOT NULL DEFAULT 'midtrans_snap',
    provider_order_id TEXT        NOT NULL UNIQUE,
    amount            BIGINT      NOT NULL CHECK (amount > 0),
    currency          TEXT        NOT NULL DEFAULT 'IDR',
    status            TEXT        NOT NULL DEFAULT 'creating_payment'
        CHECK (status IN ('creating_payment', 'awaiting_payment', 'paid', 'failed', 'cancelled', 'expired', 'refunded')),
    snap_token        TEXT        NOT NULL DEFAULT '',
    snap_redirect_url TEXT        NOT NULL DEFAULT '',
    expires_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS payment_attempts_payment_idx
    ON payment_attempts (payment_id, created_at DESC);

CREATE TABLE IF NOT EXISTS payment_refunds (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id         UUID        NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    refund_key         TEXT        NOT NULL UNIQUE,
    amount             BIGINT      NOT NULL CHECK (amount > 0),
    reason             TEXT        NOT NULL DEFAULT '',
    status             TEXT        NOT NULL DEFAULT 'requested'
        CHECK (status IN ('requested', 'confirmed', 'failed')),
    provider_reference TEXT        NOT NULL DEFAULT '',
    bank_confirmed_at  TIMESTAMPTZ,
    initiated_by       UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS payment_refunds_payment_idx
    ON payment_refunds (payment_id, created_at DESC);

CREATE TABLE IF NOT EXISTS payment_webhook_events (
    id                      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    provider                TEXT        NOT NULL DEFAULT 'midtrans_snap',
    provider_order_id       TEXT        NOT NULL,
    provider_transaction_id TEXT        NOT NULL DEFAULT '',
    transaction_status      TEXT        NOT NULL,
    fraud_status            TEXT        NOT NULL DEFAULT '',
    payment_type            TEXT        NOT NULL DEFAULT '',
    status_code             TEXT        NOT NULL DEFAULT '',
    gross_amount            TEXT        NOT NULL DEFAULT '',
    signature_hash          TEXT        NOT NULL,
    processed_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payment_webhook_events_dedup_uq
        UNIQUE (provider, provider_order_id, transaction_status, signature_hash)
);
