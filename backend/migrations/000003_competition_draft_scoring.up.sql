-- Migration 000003: Draft Sessions, Stages, Matches, Multi-Race, Versioned Race Results,
-- Deterministic Scoring Engine, Individual/Team Standings.

CREATE TABLE draft_sessions (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id   UUID        NOT NULL UNIQUE REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    draft_mode      TEXT        NOT NULL CHECK (draft_mode IN ('organizer_draft', 'player_draft')),
    status          TEXT        NOT NULL DEFAULT 'scheduled'
        CHECK (status IN ('scheduled', 'open', 'in_progress', 'paused', 'completed', 'cancelled')),
    current_round   INT         NOT NULL DEFAULT 1 CHECK (current_round >= 1),
    current_pick_no INT         NOT NULL DEFAULT 1 CHECK (current_pick_no >= 1),
    created_by      UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE draft_picks (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    draft_session_id UUID        NOT NULL REFERENCES draft_sessions(id) ON DELETE CASCADE,
    tournament_id    UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    pick_number      INT         NOT NULL CHECK (pick_number >= 1),
    round_number     INT         NOT NULL DEFAULT 1 CHECK (round_number >= 1),
    participant_id   UUID        NOT NULL REFERENCES participants(id) ON DELETE RESTRICT,
    picked_item      TEXT        NOT NULL,
    picked_by        UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    notes            TEXT        NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT draft_picks_session_pick_uq UNIQUE (draft_session_id, pick_number),
    CONSTRAINT draft_picks_item_nonempty_chk CHECK (LENGTH(BTRIM(picked_item)) BETWEEN 1 AND 120)
);

CREATE INDEX draft_picks_tournament_idx ON draft_picks (tournament_id, pick_number ASC);

CREATE TABLE stages (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id   UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    name            TEXT        NOT NULL,
    format_type     TEXT        NOT NULL DEFAULT 'single_elimination'
        CHECK (format_type IN ('single_elimination', 'double_elimination', 'round_robin', 'swiss', 'points_league')),
    order_index     INT         NOT NULL DEFAULT 1 CHECK (order_index >= 1),
    status          TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'ready', 'in_progress', 'completed')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT stages_tournament_order_uq UNIQUE (tournament_id, order_index)
);

CREATE TABLE matches (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    stage_id              UUID        NOT NULL REFERENCES stages(id) ON DELETE RESTRICT,
    tournament_id         UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id       UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    round_number          INT         NOT NULL CHECK (round_number >= 1),
    match_number          INT         NOT NULL CHECK (match_number >= 1),
    title                 TEXT        NOT NULL,
    status                TEXT        NOT NULL DEFAULT 'scheduled'
        CHECK (status IN ('scheduled', 'ready', 'in_progress', 'awaiting_verification', 'completed', 'cancelled')),
    required_races        INT         NOT NULL DEFAULT 1 CHECK (required_races BETWEEN 1 AND 12),
    winner_participant_id UUID        REFERENCES participants(id) ON DELETE SET NULL,
    next_match_id         UUID        REFERENCES matches(id) ON DELETE SET NULL,
    scheduled_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT matches_stage_round_num_uq UNIQUE (stage_id, round_number, match_number)
);

CREATE INDEX matches_tournament_round_idx ON matches (tournament_id, round_number ASC, match_number ASC);

CREATE TABLE match_participants (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id       UUID        NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    participant_id UUID        NOT NULL REFERENCES participants(id) ON DELETE RESTRICT,
    slot_number    INT         NOT NULL CHECK (slot_number >= 1),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT match_participants_match_part_uq UNIQUE (match_id, participant_id),
    CONSTRAINT match_participants_match_slot_uq UNIQUE (match_id, slot_number)
);

CREATE TABLE races (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id        UUID        NOT NULL REFERENCES matches(id) ON DELETE RESTRICT,
    tournament_id   UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    race_number     INT         NOT NULL CHECK (race_number >= 1),
    title           TEXT        NOT NULL,
    track_name      TEXT        NOT NULL DEFAULT 'Tokyo',
    distance_meters INT         NOT NULL DEFAULT 2400 CHECK (distance_meters BETWEEN 1000 AND 4000),
    surface         TEXT        NOT NULL DEFAULT 'turf' CHECK (surface IN ('turf', 'dirt')),
    weather         TEXT        NOT NULL DEFAULT 'sunny' CHECK (weather IN ('sunny', 'cloudy', 'rainy', 'snowy')),
    season          TEXT        NOT NULL DEFAULT 'spring' CHECK (season IN ('spring', 'summer', 'autumn', 'winter')),
    status          TEXT        NOT NULL DEFAULT 'scheduled'
        CHECK (status IN ('scheduled', 'ready', 'in_progress', 'result_submitted', 'verified', 'disputed', 'cancelled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT races_match_num_uq UNIQUE (match_id, race_number)
);

CREATE INDEX races_tournament_status_idx ON races (tournament_id, status, race_number ASC);

CREATE TABLE race_results (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    race_id             UUID        NOT NULL REFERENCES races(id) ON DELETE RESTRICT,
    tournament_id       UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id     UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    version             INT         NOT NULL CHECK (version >= 1),
    result_status       TEXT        NOT NULL DEFAULT 'submitted'
        CHECK (result_status IN ('draft', 'submitted', 'superseded')),
    verification_status TEXT        NOT NULL DEFAULT 'pending'
        CHECK (verification_status IN ('pending', 'approved', 'rejected', 'correction_requested')),
    evidence_url        TEXT        NOT NULL DEFAULT '',
    notes               TEXT        NOT NULL DEFAULT '',
    submitted_by        UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    submitted_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    verified_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    verification_reason TEXT        NOT NULL DEFAULT '',
    verified_at         TIMESTAMPTZ,
    correction_reason   TEXT        NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT race_results_race_version_uq UNIQUE (race_id, version)
);

CREATE INDEX race_results_tournament_ver_idx ON race_results (tournament_id, verification_status, created_at DESC);

CREATE TABLE race_result_entries (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    race_result_id       UUID        NOT NULL REFERENCES race_results(id) ON DELETE CASCADE,
    participant_id       UUID        NOT NULL REFERENCES participants(id) ON DELETE RESTRICT,
    placement            INT         NOT NULL CHECK (placement >= 1),
    finish_time          TEXT        NOT NULL DEFAULT '',
    bonus_points         NUMERIC(10,2) NOT NULL DEFAULT 0,
    penalty_points       NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (penalty_points >= 0),
    participation_points NUMERIC(10,2) NOT NULL DEFAULT 0,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT race_result_entries_res_part_uq UNIQUE (race_result_id, participant_id),
    CONSTRAINT race_result_entries_res_place_uq UNIQUE (race_result_id, placement)
);

CREATE TABLE scoring_configs (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id      UUID        NOT NULL UNIQUE REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id    UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    team_aggregation   TEXT        NOT NULL DEFAULT 'all_members'
        CHECK (team_aggregation IN ('all_members', 'top_n')),
    team_top_n         INT         CHECK (team_top_n IS NULL OR team_top_n >= 1),
    is_locked          BOOLEAN     NOT NULL DEFAULT FALSE,
    active_version     INT         NOT NULL DEFAULT 1 CHECK (active_version >= 1),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE scoring_rule_versions (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    scoring_config_id   UUID        NOT NULL REFERENCES scoring_configs(id) ON DELETE RESTRICT,
    tournament_id       UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    version             INT         NOT NULL CHECK (version >= 1),
    placement_points    JSONB       NOT NULL DEFAULT '{"1": 10, "2": 6, "3": 4, "4": 2, "5": 1}'::jsonb,
    participation_point NUMERIC(10,2) NOT NULL DEFAULT 0,
    reason              TEXT        NOT NULL DEFAULT 'initial configuration',
    created_by          UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT scoring_rule_versions_cfg_ver_uq UNIQUE (scoring_config_id, version)
);

CREATE TABLE score_entries (
    id                      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id           UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    race_id                 UUID        NOT NULL REFERENCES races(id) ON DELETE RESTRICT,
    race_result_id          UUID        NOT NULL REFERENCES race_results(id) ON DELETE RESTRICT,
    scoring_rule_version_id UUID        NOT NULL REFERENCES scoring_rule_versions(id) ON DELETE RESTRICT,
    participant_id          UUID        NOT NULL REFERENCES participants(id) ON DELETE RESTRICT,
    placement               INT         NOT NULL,
    placement_points        NUMERIC(10,2) NOT NULL DEFAULT 0,
    bonus_points            NUMERIC(10,2) NOT NULL DEFAULT 0,
    participation_points    NUMERIC(10,2) NOT NULL DEFAULT 0,
    penalty_points          NUMERIC(10,2) NOT NULL DEFAULT 0,
    total_points            NUMERIC(10,2) NOT NULL DEFAULT 0,
    is_active               BOOLEAN     NOT NULL DEFAULT TRUE,
    calculated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT score_entries_idempotency_uq UNIQUE (race_result_id, participant_id, scoring_rule_version_id)
);

CREATE INDEX score_entries_tournament_active_idx ON score_entries (tournament_id, is_active, participant_id);

CREATE TABLE standings (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id     UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    standing_type     TEXT        NOT NULL CHECK (standing_type IN ('individual', 'team')),
    participant_id    UUID        REFERENCES participants(id) ON DELETE CASCADE,
    team_id           UUID        REFERENCES teams(id) ON DELETE CASCADE,
    display_name      TEXT        NOT NULL,
    rank              INT         NOT NULL CHECK (rank >= 1),
    total_points      NUMERIC(10,2) NOT NULL DEFAULT 0,
    races_counted     INT         NOT NULL DEFAULT 0,
    first_places      INT         NOT NULL DEFAULT 0,
    is_unresolved_tie BOOLEAN     NOT NULL DEFAULT FALSE,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX standings_tournament_type_rank_idx ON standings (tournament_id, standing_type, rank ASC);
