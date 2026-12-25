-- Migration 000010: Individual Race Conditions, Captain Team Invite Flow,
-- Track-to-Uma Team Draft (Global & Per-Match), and Extended Race Metadata.
-- Strictly additive & backward-compatible with existing data.

-- 1. Tournaments: preset race conditions (for Individual mode), draft_scope (global vs per_match), max_teams.
ALTER TABLE tournaments
    ADD COLUMN IF NOT EXISTS draft_scope TEXT NOT NULL DEFAULT 'per_match',
    ADD COLUMN IF NOT EXISTS max_teams INT NOT NULL DEFAULT 6,
    ADD COLUMN IF NOT EXISTS race_conditions JSONB NOT NULL DEFAULT '{}'::jsonb;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tournaments_draft_scope_chk') THEN
        ALTER TABLE tournaments
            ADD CONSTRAINT tournaments_draft_scope_chk
            CHECK (draft_scope IN ('global', 'per_match'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tournaments_max_teams_chk') THEN
        ALTER TABLE tournaments
            ADD CONSTRAINT tournaments_max_teams_chk
            CHECK (max_teams BETWEEN 2 AND 64);
    END IF;
END $$;

-- 2. Teams & Team Invitations: Captain-led registration with shareable invite codes & direct user invites.
ALTER TABLE teams
    ADD COLUMN IF NOT EXISTS tag TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS invite_code TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS teams_invite_code_uq
    ON teams (invite_code)
    WHERE invite_code <> '';

ALTER TABLE registrations
    ADD COLUMN IF NOT EXISTS team_id UUID REFERENCES teams(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS registrations_team_idx
    ON registrations (team_id)
    WHERE team_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS team_invitations (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id            UUID        NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    tournament_id      UUID        NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    organization_id    UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    invited_by_user_id UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invited_user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status             TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'accepted', 'declined', 'revoked')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at       TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS team_invitations_pending_uq
    ON team_invitations (team_id, invited_user_id)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS team_invitations_user_idx
    ON team_invitations (invited_user_id, status, created_at DESC);

-- 3. Races: direction (right/left/straight) and ground_condition (firm/good/soft/heavy).
ALTER TABLE races
    ADD COLUMN IF NOT EXISTS direction TEXT NOT NULL DEFAULT 'right',
    ADD COLUMN IF NOT EXISTS ground_condition TEXT NOT NULL DEFAULT 'firm';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'races_direction_chk') THEN
        ALTER TABLE races
            ADD CONSTRAINT races_direction_chk
            CHECK (direction IN ('right', 'left', 'straight'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'races_ground_condition_chk') THEN
        ALTER TABLE races
            ADD CONSTRAINT races_ground_condition_chk
            CHECK (ground_condition IN ('firm', 'good', 'soft', 'heavy'));
    END IF;
END $$;

-- 4. Draft Sessions & Draft Picks: support Per-Match & Global Team Drafts from Track/Condition -> Uma Musume.
ALTER TABLE draft_sessions
    DROP CONSTRAINT IF EXISTS draft_sessions_tournament_id_key;

ALTER TABLE draft_sessions
    ADD COLUMN IF NOT EXISTS match_id UUID REFERENCES matches(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS draft_scope TEXT NOT NULL DEFAULT 'global',
    ADD COLUMN IF NOT EXISTS include_track_draft BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS track_bans_per_team INT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS track_pool JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS selected_track JSONB;

-- Replace old phase/action check constraints with expanded Track -> Condition -> Uma values.
DO $$
DECLARE
    r RECORD;
BEGIN
    FOR r IN
        SELECT conname
          FROM pg_constraint
         WHERE conrelid = 'draft_sessions'::regclass
           AND contype = 'c'
           AND pg_get_constraintdef(oid) LIKE '%current_phase%'
    LOOP
        EXECUTE format('ALTER TABLE draft_sessions DROP CONSTRAINT IF EXISTS %I', r.conname);
    END LOOP;

    ALTER TABLE draft_sessions
        ADD CONSTRAINT draft_sessions_current_phase_chk
        CHECK (current_phase IN (
            'track_ban', 'track_pick', 'condition_pick',
            'pre_ban', 'snake_pick', 'post_ban', 'completed'
        ));

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'draft_sessions_scope_chk') THEN
        ALTER TABLE draft_sessions
            ADD CONSTRAINT draft_sessions_scope_chk
            CHECK (draft_scope IN ('global', 'per_match'));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'draft_sessions_track_bans_chk') THEN
        ALTER TABLE draft_sessions
            ADD CONSTRAINT draft_sessions_track_bans_chk
            CHECK (track_bans_per_team BETWEEN 0 AND 5);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS draft_sessions_global_uq
    ON draft_sessions (tournament_id)
    WHERE match_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS draft_sessions_match_uq
    ON draft_sessions (tournament_id, match_id)
    WHERE match_id IS NOT NULL;

ALTER TABLE draft_picks
    ADD COLUMN IF NOT EXISTS team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS item_category TEXT NOT NULL DEFAULT 'uma',
    ADD COLUMN IF NOT EXISTS metadata JSONB NOT NULL DEFAULT '{}'::jsonb;

DO $$
DECLARE
    r RECORD;
BEGIN
    FOR r IN
        SELECT conname
          FROM pg_constraint
         WHERE conrelid = 'draft_picks'::regclass
           AND contype = 'c'
           AND pg_get_constraintdef(oid) LIKE '%action_type%'
    LOOP
        EXECUTE format('ALTER TABLE draft_picks DROP CONSTRAINT IF EXISTS %I', r.conname);
    END LOOP;

    ALTER TABLE draft_picks
        ADD CONSTRAINT draft_picks_action_type_chk
        CHECK (action_type IN (
            'track_ban', 'track_pick', 'condition_pick',
            'pre_ban', 'pick', 'post_ban'
        ));

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'draft_picks_item_category_chk') THEN
        ALTER TABLE draft_picks
            ADD CONSTRAINT draft_picks_item_category_chk
            CHECK (item_category IN ('track', 'condition', 'uma'));
    END IF;
END $$;
