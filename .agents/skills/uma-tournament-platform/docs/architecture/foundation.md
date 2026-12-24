# Foundation Architecture & Local Workflow

## Target Folder Structure

```text
uma-tournament-platform/
├── .agents/skills/uma-tournament-platform/   # Domain & engineering agent skill
├── AGENTS.md                                 # Mandatory repo instructions
├── PROMPT_MASTER.md                          # Master build prompt
├── compose.yaml                              # Local Docker Compose stack
├── .env.example                              # Environment contract template
├── .dockerignore                             # Root build-context exclusions
├── backend/
│   ├── .dockerignore                         # Backend build-context exclusions
│   ├── Dockerfile                            # Multi-stage Go build (non-root Alpine)
│   ├── go.mod / go.sum                       # Go module manifest
│   ├── cmd/
│   │   └── api/main.go                       # Thin API server entrypoint
│   ├── internal/
│   │   ├── platform/                         # Cross-cutting infrastructure packages
│   │   │   ├── config/                       # Env loading & strict validation
│   │   │   ├── logger/                       # Structured slog JSON logger
│   │   │   ├── postgres/                     # pgxpool lifecycle
│   │   │   ├── redis/                        # Zero-dependency RESP readiness probe
│   │   │   └── httpserver/                   # HTTP server, middleware, health/ready
│   │   └── modules/                          # Cohesive domain modules (Phase 3+)
│   │       ├── identity/                     # Users, sessions, RBAC, scopes
│   │       ├── organization/                 # Organizations & memberships
│   │       ├── tournament/                   # Tournament config & lifecycle
│   │       ├── registration/                 # Registration, teams, rosters, check-in
│   │       ├── finance/                      # Manual payment evidence & verification
│   │       ├── draft/                        # Organizer Draft & Player Draft
│   │       ├── competition/                  # Stages, formats, matches, advancement
│   │       ├── race/                         # Races, result entry, verification, versions
│   │       ├── scoring/                      # Scoring rules, calculations, standings
│   │       ├── broadcast/                    # WebSocket delivery & OBS overlays
│   │       └── audit/                        # Append-only audit log
│   ├── migrations/                           # Immutable versioned SQL migrations
│   └── tests/                                # Integration & contract test suites
├── frontend/
│   ├── .dockerignore                         # Frontend build-context exclusions
│   ├── Dockerfile                            # Multi-stage Next.js build (non-root)
│   ├── app/                                  # Next.js App Router pages & route handlers
│   │   └── api/health/route.ts               # Lightweight health endpoint
│   ├── components/                           # Reusable UI components (Phase 3+)
│   ├── lib/api/                              # Typed REST/WS API client layer (Phase 3+)
│   └── public/                               # Static assets
├── docs/
│   ├── api/                                  # API conventions, error envelopes, schemas
│   ├── architecture/                         # ADRs, ERD, foundation docs
│   └── product/                              # Product workflows & rules
├── infrastructure/
│   └── postgres/init/                        # Optional container init scripts
└── scripts/
    └── smoke-check.ps1                       # Local stack smoke verification
```

## Database & Migration Strategy

- **PostgreSQL 17** is the authoritative persistent data store.
- Schema changes will live in `backend/migrations/` as sequential, versioned SQL files (e.g., `000001_initial_schema.up.sql` / `.down.sql` or forward-only immutable SQL files).
- **Applied migrations are immutable**: never edit an already-applied migration; create a new migration for subsequent schema changes.
- Migration runner tooling (`golang-migrate` CLI or a dedicated `cmd/migrate` Go entrypoint) will be added in Phase 2/3 together with the initial ERD and schema.

## Redis Usage Boundary

- Redis is included in local Docker Compose as optional infrastructure for future caching, pub/sub fan-out, rate limiting, and coordination.
- PostgreSQL remains the single source of truth; Redis must never be authoritative persistent storage.
- The backend currently validates `REDIS_ADDR` / `REDIS_PASSWORD` and runs a lightweight stdlib RESP2 `AUTH` + `PING` readiness check without adding a third-party client dependency prematurely.

## Environment Contract

- **Server-only variables** (`DATABASE_URL`, `POSTGRES_PASSWORD`, `REDIS_PASSWORD`, `API_INTERNAL_BASE_URL`, `CORS_ALLOWED_ORIGINS`, `LOG_LEVEL`, `APP_ENV`) must never be prefixed with `NEXT_PUBLIC_`.
- **Browser-visible variables** (`NEXT_PUBLIC_API_BASE_URL`) are inlined at Next.js build time (`docker compose` passes them as `build.args`) and must never contain secrets.
- Server-to-server communication inside Docker Compose uses service hostnames (`postgres:5432`, `redis:6379`, `http://backend:8080`), never `localhost`.
