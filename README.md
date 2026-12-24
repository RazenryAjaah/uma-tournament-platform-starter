# Uma Tournament Platform

Tournament Management Platform (TMP) built as a Go Modular Monolith + Next.js (TypeScript) frontend backed by PostgreSQL and optional Redis, initially focused on Uma Musume competitions.

## Stack

- **Backend**: Go (`net/http`, `pgx/v5`), thin `cmd/api` entrypoint, cohesive modules under `internal/`
- **Frontend**: Next.js 15 App Router, React 19, TypeScript strict mode
- **Data**: PostgreSQL 17 (authoritative source of truth), Redis 7 (optional cache/pub-sub/coordination)
- **Containerization**: Docker Compose with non-root runtime containers and service health checks

## Prerequisites

- Docker Desktop / Docker Engine with Docker Compose v2+
- Optional for native development/testing: Go 1.26+ and Node.js 22+

## Environment Setup

1. Copy `.env.example` to `.env` if `.env` does not exist:
   ```powershell
   Copy-Item .env.example .env
   ```
2. Replace `POSTGRES_PASSWORD` and `REDIS_PASSWORD` with strong random values.
   - Note: Use URL-safe characters (`A-Z`, `a-z`, `0-9`, `-`, `_`, `.`) for `POSTGRES_PASSWORD`, or URL-encode special characters since `compose.yaml` interpolates it into `DATABASE_URL`.
3. Never commit `.env` or any secrets.

### Environment Variables

| Variable | Scope | Default | Description |
| --- | --- | --- | --- |
| `APP_ENV` | Backend | `development` | One of `development`, `test`, `staging`, `production` |
| `LOG_LEVEL` | Backend | `info` | Structured log level (`debug`, `info`, `warn`, `error`) |
| `POSTGRES_DB` | Postgres / Backend | `uma_tournament` | PostgreSQL database name |
| `POSTGRES_USER` | Postgres / Backend | `uma_app` | PostgreSQL username |
| `POSTGRES_PASSWORD` | Postgres / Backend | *(required)* | PostgreSQL password |
| `POSTGRES_PORT` | Host loopback | `5432` | Bound to `127.0.0.1` in local Compose |
| `REDIS_PASSWORD` | Redis / Backend | *(required)* | Redis `requirepass` password |
| `REDIS_PORT` | Host loopback | `6379` | Bound to `127.0.0.1` in local Compose |
| `API_PORT` | Host / Backend | `8080` | Published HTTP port for Go API |
| `CORS_ALLOWED_ORIGINS` | Backend | `http://localhost:3000` | Comma-separated allowed browser origins (no `*`) |
| `WEB_PORT` | Host / Frontend | `3000` | Published HTTP port for Next.js web app |
| `NEXT_PUBLIC_API_BASE_URL` | Frontend (public, build-time) | `http://localhost:8080` | Browser-visible API base URL (never put secrets here) |

## Local Operations (Docker Compose)

Run commands from inside `uma-tournament-platform/`:

### Validate Compose configuration
```powershell
docker compose config
```

### Build and start the stack
```powershell
docker compose up -d --build
```

### Check service status and health
```powershell
docker compose ps
```

### Run database migrations (immutable, transactional)
```powershell
docker compose exec backend /app/migrate status
docker compose exec backend /app/migrate up
```

### View logs
```powershell
docker compose logs -f
docker compose logs -f backend frontend
```

### Stop services (preserves PostgreSQL and Redis volumes)
```powershell
docker compose down
```
> **Warning:** Never run `docker compose down -v` unless you intentionally want to destroy local database and Redis volumes.

## Health, Readiness, and Smoke Checks

Endpoints & Key Routes:
- **Backend liveness**: `GET http://localhost:8080/health` (alias `/healthz`)
- **Backend readiness (PostgreSQL + Redis)**: `GET http://localhost:8080/ready` (alias `/readyz`)
- **Public Tournament WebSocket**: `GET ws://localhost:8080/ws/v1/public/tournaments/{slug}`
- **Frontend health**: `GET http://localhost:3000/api/health`
- **Public Homepage & Discovery**: `GET http://localhost:3000/`
- **Single-page Auth (Sign In / Create Account)**: `GET http://localhost:3000/auth/login`
- **Player Portal**: `GET http://localhost:3000/app`
- **Organization & Tournament Console**: `GET http://localhost:3000/organizations`
- **Public Tournament View**: `GET http://localhost:3000/t/{slug}`
- **OBS Broadcast Overlay**: `GET http://localhost:3000/overlay/{slug}`

Run the automated smoke test script (PowerShell):
```powershell
.\scripts\smoke-check.ps1
```

## Native Verification Commands

### Backend (Go)
```powershell
cd backend
gofmt -l .
go vet ./...
go test -v ./...
```

### Frontend (Next.js / TypeScript)
```powershell
cd frontend
npm run typecheck
npm run build
```

## Production & Dokploy Deployment

For production deployment on **Dokploy** (with Traefik HTTPS + `dokploy-network` isolation) or a generic Docker Compose VPS:

- **Dokploy Compose file:** [`compose.dokploy.yml`](compose.dokploy.yml)
- **Generic Production Compose file:** [`compose.prod.yml`](compose.prod.yml)
- **Dokploy Environment template:** [`.env.dokploy.example`](.env.dokploy.example)
- **Full Step-by-Step Deployment, Backup & Rollback Guide:** [`docs/deployment/PRODUCTION_DEPLOY.md`](docs/deployment/PRODUCTION_DEPLOY.md)
- **Linux Smoke Check & Postgres Backup Scripts:** `scripts/smoke-check.sh`, `scripts/backup-postgres.sh`

## Documentation & Agent Guidelines

- [AGENTS.md](AGENTS.md) — mandatory product and engineering rules
- [.agents/skills/uma-tournament-platform/SKILL.md](.agents/skills/uma-tournament-platform/SKILL.md) — domain & implementation skill
- [docs/architecture/foundation.md](docs/architecture/foundation.md) — target folder structure and foundation notes
- [docs/architecture/ADR-001-core-architecture.md](docs/architecture/ADR-001-core-architecture.md) — core architecture decisions
- [docs/architecture/erd-core.md](docs/architecture/erd-core.md) — core IAM, organization, RBAC, and audit ERD
- [docs/api/conventions.md](docs/api/conventions.md) — REST response, pagination, and error envelope conventions
