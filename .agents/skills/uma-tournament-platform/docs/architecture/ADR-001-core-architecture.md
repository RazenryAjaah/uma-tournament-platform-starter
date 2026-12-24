# ADR-001: Core Platform Architecture & Engineering Conventions

- **Status:** Accepted
- **Date:** 2026-12-22
- **Scope:** Backend, Database, Realtime, Authorization, Infrastructure

## Context

Uma Tournament Management Platform (TMP) must operate the full lifecycle of Uma Musume tournaments (discovery, registration, manual payment verification, teams, draft, stages, matches, multi-race results, verification, versioned corrections, deterministic scoring, standings, advancement, announcements, and OBS overlays) while remaining multi-game-ready and maintainable by a small team.

## Decisions

### 1. Modular Monolith in Go (`net/http` + `pgx/v5`)
- Single deployable API service (`cmd/api`) and dedicated one-off operational CLIs (e.g., `cmd/migrate`).
- Cross-cutting infrastructure lives under `backend/internal/platform/`.
- Business domains live under `backend/internal/modules/<domain>/` with explicit interfaces and no circular dependencies.
- Manual constructor dependency injection is used by default (explicit wiring in `cmd/`, zero reflection magic).

### 2. Identifier & Timestamp Strategy
- Primary identifiers use PostgreSQL `UUID` (generated via `gen_random_uuid()` / application UUID where needed; exposed as canonical lowercase hyphenated UUID strings in JSON).
- All timestamps are stored as `TIMESTAMPTZ` in UTC and serialized as RFC 3339 UTC (`2026-12-22T05:00:00Z`).

### 3. PostgreSQL Source of Truth & Immutable Migrations
- PostgreSQL 17 is the sole authoritative store. Redis is strictly optional infrastructure (cache, pub/sub fan-out, rate limiting, transient coordination) and never authoritative storage.
- Schema changes use sequential, immutable SQL migrations under `backend/migrations/` (`000001_<name>.up.sql`).
- Applied migrations are tracked in `schema_migrations` with a SHA-256 checksum; modifying an already-applied migration fails fast on startup/migrate.
- Migrations acquire a PostgreSQL session advisory lock (`pg_advisory_lock`) and execute each migration inside a database transaction.
- Avoid hidden database logic (triggers, stored procedures, RLS) for domain rules; keep invariants explicit in SQL constraints + Go transactional services.

### 4. Backend-Enforced Scoped RBAC & Audit Trail
- Roles: `platform_admin`, `org_owner`, `org_admin`, `tournament_admin`, `organizer`, `race_operator`, `result_verifier`, `finance`, `player`, `spectator`.
- Scopes: `platform`, `organization` (`organization_id`), `tournament` (`tournament_id`).
- Authorization is always resolved server-side from active `role_assignments` + `organization_memberships`; client-supplied role labels are never trusted.
- Separation of duties: Race Operators submit results; Result Verifiers verify/reject; users cannot verify their own submissions by default.
- Sensitive mutations write append-only records to `audit_logs` within the same database transaction as the state change.

### 5. REST + WebSocket Event & Resync Contract
- REST is authoritative for all commands and queries (`/api/v1/...`).
- WebSocket delivers post-commit live events only; clients always resync authoritative state via REST after reconnect or sequence gap.
- Event envelope:
  ```json
  {
    "event_id": "uuid",
    "event_type": "standings.updated",
    "scope": "tournament",
    "resource_id": "uuid",
    "version": 12,
    "occurred_at": "2026-12-22T05:00:00Z",
    "payload": {}
  }
  ```

### 6. Deployment Readiness (Docker Compose & Dokploy)
- 12-Factor configuration via environment variables with fail-fast startup validation.
- Non-root Alpine runtime containers with explicit `/health` and `/ready` probes.
- Database and Redis ports are never exposed publicly in production; migrations run as an explicit release/pre-deploy step (`migrate up`) before traffic cutover.

## Consequences

- High data integrity and low operational overhead compared to premature microservices.
- Explicit migration discipline prevents schema drift across local dev, staging, and Dokploy production.
- Every future domain slice follows one predictable pattern: SQL migration -> domain/repository/service -> HTTP handler -> unit/integration tests -> typed frontend API client & UI.
