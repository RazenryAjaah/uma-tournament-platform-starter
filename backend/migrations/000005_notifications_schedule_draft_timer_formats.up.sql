-- Migration 000005: Official Tournament Schedules, Announcements, Persistent Notifications,
-- and UmaDrafter Turn Timers (Pause/Resume/Deadline).
-- Additive and immutable migration preserving all existing data.

ALTER TABLE tournaments
    ADD COLUMN IF NOT EXISTS registration_closes_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS check_in_starts_at     TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS check_in_ends_at       TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS draft_starts_at        TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS prize_pool             TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rules_summary          TEXT NOT NULL DEFAULT '';

ALTER TABLE draft_sessions
    ADD COLUMN IF NOT EXISTS turn_seconds     INT         NOT NULL DEFAULT 60 CHECK (turn_seconds BETWEEN 10 AND 600),
    ADD COLUMN IF NOT EXISTS turn_started_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS turn_deadline_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS paused_remaining_seconds INT;

CREATE TABLE IF NOT EXISTS tournament_announcements (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id   UUID        NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    title           TEXT        NOT NULL,
    body            TEXT        NOT NULL,
    severity        TEXT        NOT NULL DEFAULT 'info'
        CHECK (severity IN ('info', 'schedule', 'urgent', 'result')),
    is_pinned       BOOLEAN     NOT NULL DEFAULT FALSE,
    created_by      UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT announcements_title_len_chk CHECK (LENGTH(BTRIM(title)) BETWEEN 2 AND 160),
    CONSTRAINT announcements_body_len_chk  CHECK (LENGTH(BTRIM(body)) BETWEEN 2 AND 2000)
);

CREATE INDEX IF NOT EXISTS tournament_announcements_tourn_idx
    ON tournament_announcements (tournament_id, is_pinned DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS notifications (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tournament_id   UUID        REFERENCES tournaments(id) ON DELETE CASCADE,
    category        TEXT        NOT NULL DEFAULT 'system'
        CHECK (category IN (
            'system',
            'registration',
            'payment',
            'check_in',
            'draft',
            'match',
            'result',
            'announcement'
        )),
    title           TEXT        NOT NULL,
    message         TEXT        NOT NULL,
    action_url      TEXT        NOT NULL DEFAULT '',
    read_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS notifications_user_unread_idx
    ON notifications (user_id, read_at NULLS FIRST, created_at DESC);
