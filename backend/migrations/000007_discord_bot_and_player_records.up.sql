-- 000007_discord_bot_and_player_records.up.sql
-- Adds Discord OAuth2 identity fields on users, Discord metadata & admin notes on registrations/participants,
-- per-tournament Discord Announcer Bot channel binding, and non-blocking discord_dispatch_logs audit table.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS discord_id       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_username TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_avatar   TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS users_discord_id_uq
    ON users (discord_id)
    WHERE discord_id <> '';

ALTER TABLE registrations
    ADD COLUMN IF NOT EXISTS discord_id       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_username TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS admin_notes      TEXT NOT NULL DEFAULT '';

ALTER TABLE participants
    ADD COLUMN IF NOT EXISTS discord_id       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_username TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS admin_notes      TEXT NOT NULL DEFAULT '';

ALTER TABLE tournaments
    ADD COLUMN IF NOT EXISTS discord_guild_id         TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_channel_id       TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_role_id          TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS discord_announce_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS discord_dispatch_logs (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id UUID        REFERENCES tournaments(id) ON DELETE CASCADE,
    event_type    TEXT        NOT NULL,
    channel_id    TEXT        NOT NULL,
    message_id    TEXT        NOT NULL DEFAULT '',
    title         TEXT        NOT NULL DEFAULT '',
    status        TEXT        NOT NULL CHECK (status IN ('sent', 'failed', 'skipped')),
    error_message TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS discord_dispatch_logs_tournament_created_idx
    ON discord_dispatch_logs (tournament_id, created_at DESC);
