-- Migration 000002: Tournaments, Registrations, Manual Payments, Participants, and Teams
-- Enforces independent state machines per docs/domain/TOURNAMENT_LIFECYCLE.md and UTC TIMESTAMPTZ.

CREATE TABLE tournaments (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id      UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    slug                 TEXT        NOT NULL,
    title                TEXT        NOT NULL,
    description          TEXT        NOT NULL DEFAULT '',
    game_code            TEXT        NOT NULL DEFAULT 'uma_musume',
    status               TEXT        NOT NULL DEFAULT 'draft'
        CHECK (status IN (
            'draft',
            'configured',
            'published',
            'registration_open',
            'registration_closed',
            'check_in',
            'seeding',
            'draft_phase',
            'ready',
            'in_progress',
            'completed',
            'archived'
        )),
    competition_mode     TEXT        NOT NULL DEFAULT 'individual'
        CHECK (competition_mode IN ('individual', 'team')),
    draft_mode           TEXT        NOT NULL DEFAULT 'none'
        CHECK (draft_mode IN ('none', 'organizer_draft', 'player_draft')),
    format_type          TEXT        NOT NULL DEFAULT 'single_elimination'
        CHECK (format_type IN (
            'single_elimination',
            'double_elimination',
            'round_robin',
            'swiss',
            'points_league'
        )),
    registration_type    TEXT        NOT NULL DEFAULT 'free'
        CHECK (registration_type IN ('free', 'paid')),
    entry_fee_amount     BIGINT      NOT NULL DEFAULT 0 CHECK (entry_fee_amount >= 0),
    entry_fee_currency   TEXT        NOT NULL DEFAULT 'IDR',
    payment_instructions TEXT        NOT NULL DEFAULT '',
    max_participants     INT         NOT NULL DEFAULT 32 CHECK (max_participants BETWEEN 2 AND 2048),
    team_size            INT         NOT NULL DEFAULT 1 CHECK (team_size BETWEEN 1 AND 20),
    starts_at            TIMESTAMPTZ,
    created_by           UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tournaments_slug_format_chk CHECK (slug ~ '^[a-z0-9][a-z0-9-]{2,62}$'),
    CONSTRAINT tournaments_title_len_chk CHECK (LENGTH(BTRIM(title)) BETWEEN 3 AND 160),
    CONSTRAINT tournaments_team_size_mode_chk CHECK (
        (competition_mode = 'individual' AND team_size = 1) OR
        (competition_mode = 'team' AND team_size >= 2)
    ),
    CONSTRAINT tournaments_fee_type_chk CHECK (
        (registration_type = 'free' AND entry_fee_amount = 0) OR
        (registration_type = 'paid' AND entry_fee_amount > 0)
    )
);

CREATE UNIQUE INDEX tournaments_slug_uq ON tournaments (slug);
CREATE INDEX tournaments_org_status_idx ON tournaments (organization_id, status, created_at DESC);
CREATE INDEX tournaments_public_status_idx ON tournaments (status, starts_at)
    WHERE status NOT IN ('draft', 'configured', 'archived');

-- Bind tournament-scoped RBAC grants to the tournaments table now that it exists.
ALTER TABLE role_assignments
    ADD CONSTRAINT role_assignments_tournament_fk
    FOREIGN KEY (tournament_id) REFERENCES tournaments(id) ON DELETE RESTRICT;

CREATE TABLE registrations (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id      UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id    UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    user_id            UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    entry_display_name TEXT        NOT NULL,
    team_name          TEXT        NOT NULL DEFAULT '',
    status             TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN (
            'pending',
            'awaiting_payment',
            'payment_submitted',
            'confirmed',
            'rejected',
            'cancelled',
            'withdrawn'
        )),
    rejection_reason   TEXT        NOT NULL DEFAULT '',
    reviewed_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at        TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT registrations_display_name_len_chk CHECK (LENGTH(BTRIM(entry_display_name)) BETWEEN 1 AND 80)
);

CREATE UNIQUE INDEX registrations_active_user_tournament_uq
    ON registrations (tournament_id, user_id)
    WHERE status NOT IN ('rejected', 'cancelled', 'withdrawn');

CREATE INDEX registrations_tournament_status_idx ON registrations (tournament_id, status, created_at ASC);
CREATE INDEX registrations_user_created_idx ON registrations (user_id, created_at DESC);

CREATE TABLE payments (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    registration_id     UUID        NOT NULL UNIQUE REFERENCES registrations(id) ON DELETE RESTRICT,
    tournament_id       UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id     UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    user_id             UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    amount              BIGINT      NOT NULL CHECK (amount > 0),
    currency            TEXT        NOT NULL DEFAULT 'IDR',
    status              TEXT        NOT NULL DEFAULT 'unpaid'
        CHECK (status IN (
            'unpaid',
            'proof_submitted',
            'under_review',
            'approved',
            'rejected',
            'refunded'
        )),
    proof_reference     TEXT        NOT NULL DEFAULT '',
    proof_note          TEXT        NOT NULL DEFAULT '',
    idempotency_key     TEXT,
    submitted_at        TIMESTAMPTZ,
    verified_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    verification_reason TEXT        NOT NULL DEFAULT '',
    verified_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX payments_registration_idempotency_uq
    ON payments (registration_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX payments_tournament_status_idx ON payments (tournament_id, status, created_at DESC);
CREATE INDEX payments_org_status_idx ON payments (organization_id, status, created_at DESC);

CREATE TABLE teams (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id   UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    name            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'forming'
        CHECK (status IN ('forming', 'complete', 'locked', 'disqualified', 'disbanded')),
    captain_user_id UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT teams_name_len_chk CHECK (LENGTH(BTRIM(name)) BETWEEN 2 AND 80)
);

CREATE UNIQUE INDEX teams_tournament_name_lower_uq ON teams (tournament_id, LOWER(name));

CREATE TABLE team_members (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id     UUID        NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    member_role TEXT        NOT NULL DEFAULT 'member' CHECK (member_role IN ('captain', 'member')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT team_members_team_user_uq UNIQUE (team_id, user_id)
);

CREATE TABLE participants (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tournament_id   UUID        NOT NULL REFERENCES tournaments(id) ON DELETE RESTRICT,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    registration_id UUID        NOT NULL UNIQUE REFERENCES registrations(id) ON DELETE RESTRICT,
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    team_id         UUID        REFERENCES teams(id) ON DELETE SET NULL,
    display_name    TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'confirmed'
        CHECK (status IN (
            'registered',
            'confirmed',
            'checked_in',
            'active',
            'eliminated',
            'disqualified',
            'withdrawn'
        )),
    seed_number     INT         CHECK (seed_number IS NULL OR seed_number >= 1),
    checked_in_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX participants_tournament_user_uq ON participants (tournament_id, user_id);
CREATE INDEX participants_tournament_status_idx ON participants (tournament_id, status, seed_number);
