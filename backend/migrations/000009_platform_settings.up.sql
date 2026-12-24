-- 000009_platform_settings.up.sql
-- Stores dynamic platform-wide public settings such as the Top Bar Discord community server invite URL.
-- Additive and immutable migration preserving all existing tables.

CREATE TABLE IF NOT EXISTS platform_settings (
    key        TEXT        PRIMARY KEY,
    value      TEXT        NOT NULL DEFAULT '',
    updated_by UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
