-- Migration 000001: Core Identity, Sessions, Organizations, Scoped RBAC, and Append-Only Audit Logs
-- All timestamps are stored in UTC (TIMESTAMPTZ).

CREATE TABLE users (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    email             TEXT        NOT NULL,
    username          TEXT        NOT NULL,
    display_name      TEXT        NOT NULL,
    password_hash     TEXT        NOT NULL,
    status            TEXT        NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'deactivated')),
    email_verified_at TIMESTAMPTZ,
    last_login_at     TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT users_email_nonempty_chk CHECK (LENGTH(BTRIM(email)) > 3),
    CONSTRAINT users_username_format_chk CHECK (username ~ '^[a-z0-9][a-z0-9_-]{2,31}$'),
    CONSTRAINT users_display_name_nonempty_chk CHECK (LENGTH(BTRIM(display_name)) BETWEEN 1 AND 80)
);

CREATE UNIQUE INDEX users_email_lower_uq ON users (LOWER(email));
CREATE UNIQUE INDEX users_username_uq ON users (username);

CREATE TABLE user_sessions (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT        NOT NULL,
    user_agent TEXT        NOT NULL DEFAULT '',
    ip_address INET,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT user_sessions_expiry_chk CHECK (expires_at > created_at)
);

CREATE UNIQUE INDEX user_sessions_token_hash_uq ON user_sessions (token_hash);
CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);
CREATE INDEX user_sessions_expires_at_idx ON user_sessions (expires_at) WHERE revoked_at IS NULL;

CREATE TABLE organizations (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        TEXT        NOT NULL,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_by  UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT organizations_slug_format_chk CHECK (slug ~ '^[a-z0-9][a-z0-9-]{2,62}$'),
    CONSTRAINT organizations_name_nonempty_chk CHECK (LENGTH(BTRIM(name)) BETWEEN 2 AND 120)
);

CREATE UNIQUE INDEX organizations_slug_uq ON organizations (slug);

CREATE TABLE organization_memberships (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status          TEXT        NOT NULL DEFAULT 'active'
        CHECK (status IN ('invited', 'active', 'suspended', 'removed')),
    invited_by      UUID        REFERENCES users(id) ON DELETE SET NULL,
    joined_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT organization_memberships_org_user_uq UNIQUE (organization_id, user_id)
);

CREATE INDEX organization_memberships_user_idx ON organization_memberships (user_id, status);
CREATE INDEX organization_memberships_org_idx ON organization_memberships (organization_id, status);

CREATE TABLE role_assignments (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    role_code       TEXT        NOT NULL
        CHECK (role_code IN (
            'platform_admin',
            'org_owner',
            'org_admin',
            'tournament_admin',
            'organizer',
            'race_operator',
            'result_verifier',
            'finance',
            'player',
            'spectator'
        )),
    scope_type      TEXT        NOT NULL
        CHECK (scope_type IN ('platform', 'organization', 'tournament')),
    organization_id UUID        REFERENCES organizations(id) ON DELETE RESTRICT,
    tournament_id   UUID,
    granted_by      UUID        REFERENCES users(id) ON DELETE SET NULL,
    reason          TEXT        NOT NULL DEFAULT '',
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT role_assignments_scope_consistency_chk CHECK (
        (scope_type = 'platform' AND organization_id IS NULL AND tournament_id IS NULL) OR
        (scope_type = 'organization' AND organization_id IS NOT NULL AND tournament_id IS NULL) OR
        (scope_type = 'tournament' AND organization_id IS NOT NULL AND tournament_id IS NOT NULL)
    ),
    CONSTRAINT role_assignments_platform_role_scope_chk CHECK (
        (role_code = 'platform_admin' AND scope_type = 'platform') OR
        (role_code <> 'platform_admin' AND scope_type <> 'platform')
    )
);

CREATE UNIQUE INDEX role_assignments_active_grant_uq
    ON role_assignments (
        user_id,
        role_code,
        scope_type,
        COALESCE(organization_id, '00000000-0000-0000-0000-000000000000'::uuid),
        COALESCE(tournament_id, '00000000-0000-0000-0000-000000000000'::uuid)
    )
    WHERE revoked_at IS NULL;

CREATE INDEX role_assignments_user_active_idx
    ON role_assignments (user_id, scope_type)
    WHERE revoked_at IS NULL;

CREATE INDEX role_assignments_org_active_idx
    ON role_assignments (organization_id, role_code)
    WHERE revoked_at IS NULL AND organization_id IS NOT NULL;

CREATE INDEX role_assignments_tournament_active_idx
    ON role_assignments (tournament_id, role_code)
    WHERE revoked_at IS NULL AND tournament_id IS NOT NULL;

CREATE TABLE audit_logs (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_user_id   UUID        REFERENCES users(id) ON DELETE SET NULL,
    scope_type      TEXT        NOT NULL
        CHECK (scope_type IN ('platform', 'organization', 'tournament', 'public')),
    organization_id UUID        REFERENCES organizations(id) ON DELETE RESTRICT,
    tournament_id   UUID,
    action          TEXT        NOT NULL,
    resource_type   TEXT        NOT NULL,
    resource_id     TEXT        NOT NULL DEFAULT '',
    reason          TEXT        NOT NULL DEFAULT '',
    before_state    JSONB,
    after_state     JSONB,
    request_id      TEXT        NOT NULL DEFAULT '',
    ip_address      INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT audit_logs_action_nonempty_chk CHECK (LENGTH(BTRIM(action)) > 0),
    CONSTRAINT audit_logs_resource_type_nonempty_chk CHECK (LENGTH(BTRIM(resource_type)) > 0)
);

CREATE INDEX audit_logs_created_at_idx ON audit_logs (created_at DESC);
CREATE INDEX audit_logs_org_created_idx ON audit_logs (organization_id, created_at DESC) WHERE organization_id IS NOT NULL;
CREATE INDEX audit_logs_tournament_created_idx ON audit_logs (tournament_id, created_at DESC) WHERE tournament_id IS NOT NULL;
CREATE INDEX audit_logs_actor_created_idx ON audit_logs (actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
