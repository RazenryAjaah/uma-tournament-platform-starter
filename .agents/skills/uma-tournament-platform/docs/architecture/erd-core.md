# Core Database ERD (Identity, Organization, Scoped RBAC & Audit)

This ERD covers Migration `000001_init_core_schema.up.sql`, establishing the identity, multi-organization, scoped RBAC, and append-only audit foundation required by all subsequent tournament modules.

## Entity Relationship Diagram

```mermaid
erDiagram
    users ||--o{ user_sessions : "has active/revoked"
    users ||--o{ organization_memberships : "belongs to"
    organizations ||--o{ organization_memberships : "has members"
    users ||--o{ role_assignments : "granted roles"
    organizations ||--o{ role_assignments : "org-scoped grants"
    users ||--o{ audit_logs : "acts as actor"

    users {
        uuid id PK
        text email UK
        text username UK
        text display_name
        text password_hash
        text status
        timestamptz email_verified_at
        timestamptz last_login_at
        timestamptz created_at
        timestamptz updated_at
    }

    user_sessions {
        uuid id PK
        uuid user_id FK
        text token_hash UK
        text user_agent
        inet ip_address
        timestamptz expires_at
        timestamptz revoked_at
        timestamptz created_at
    }

    organizations {
        uuid id PK
        text slug UK
        text name
        text description
        text status
        uuid created_by FK
        timestamptz created_at
        timestamptz updated_at
    }

    organization_memberships {
        uuid id PK
        uuid organization_id FK
        uuid user_id FK
        text status
        uuid invited_by FK
        timestamptz joined_at
        timestamptz created_at
        timestamptz updated_at
    }

    role_assignments {
        uuid id PK
        uuid user_id FK
        text role_code
        text scope_type
        uuid organization_id FK
        uuid tournament_id
        uuid granted_by FK
        text reason
        timestamptz revoked_at
        timestamptz created_at
    }

    audit_logs {
        uuid id PK
        uuid actor_user_id FK
        text scope_type
        uuid organization_id
        uuid tournament_id
        text action
        text resource_type
        text resource_id
        text reason
        jsonb before_state
        jsonb after_state
        text request_id
        inet ip_address
        timestamptz created_at
    }
```

## Key Integrity Constraints

1. **Email & Username Uniqueness**: `users.email` uses case-insensitive uniqueness (`LOWER(email)` unique index) and `users.username` enforces lowercase alphanumeric/underscore/hyphen handles.
2. **Session Security**: `user_sessions` stores only SHA-256 hashes of opaque session tokens (`token_hash`), never plaintext tokens.
3. **Scoped Role Integrity**: `CHECK` constraint enforces scope invariants:
   - `scope_type = 'platform'` requires `organization_id IS NULL AND tournament_id IS NULL`.
   - `scope_type = 'organization'` requires `organization_id IS NOT NULL AND tournament_id IS NULL`.
   - `scope_type = 'tournament'` requires `organization_id IS NOT NULL AND tournament_id IS NOT NULL`.
   - Partial unique index prevents duplicate active (non-revoked) role grants for the same `(user_id, role_code, scope_type, COALESCE(organization_id, ...), COALESCE(tournament_id, ...))`.
   - `tournament_id` foreign key constraint will be added in the Tournament module migration (`000002_*`) once the `tournaments` table is created.
4. **Append-Only Audit Trail**: `audit_logs` records actor, scope, action, resource, reason, safe before/after JSON snapshots (never secrets/passwords/tokens), request ID, and UTC timestamp. Application code only inserts into `audit_logs`.
