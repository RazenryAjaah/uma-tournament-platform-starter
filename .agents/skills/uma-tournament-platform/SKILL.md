---
name: uma-tournament-platform
description: Build and maintain the Uma Tournament Platform monorepo, including Go backend, Next.js frontend, Docker, tournament lifecycle, permissions, race management, scoring, standings, database, tests, and deployment.
---

# OWI (Uma Tournament Platform) — Agent Skill

Read repository-root `AGENTS.md` first. It contains mandatory product and engineering rules. This skill supplies domain-specific implementation guidance.

## Primary Product Focus (Registration-First OWI)
1. **Frictionless Registration & Player Record Management (Free & Paid):** easy sign-up, Discord OAuth2 linking, complete Admin/Organizer Player CRUD (create, edit, reject, withdraw, delete safe records, seed, DQ, admin notes), Bulk CSV Import with validation + template download, and UTF-8 CSV/JSON Export (`id_player`, `id_uma`, `discord_id`, `discord_username`, `team_name`, statuses, notes).
2. **Official Information & Discord Announcer Bot (`disgoorg/disgo`):** official announcements, schedule changes, and lifecycle milestones automatically dispatched to each tournament's dedicated Discord channel via a non-blocking async worker that reuses backend services without ever blocking the REST API.
3. **Preserved Competition Modules:** UmaDrafter (Umapyoi), Stages/Brackets, Multi-Race Verification, Scoring, Standings, and OBS Overlay remain intact for tournaments that run full competition inside OWI.

## When to use
Use for repository setup, Go backend, Next.js frontend, Docker, database/ERD/migrations, identity, organization, tournament, registration, team, draft, check-in, match, race, result verification/correction, scoring, standings, advancement, finance, WebSocket, OBS overlay, testing, or deployment.

## First-run inspection
Before editing:
1. Run `git status --short --branch` and preserve all user changes.
2. Inspect root files, Compose, `.env.example`, Dockerfiles, Go module, frontend manifest, and docs.
3. Read relevant PRD, ADR, ERD, and API docs if present.
4. Verify dependency/tool compatibility using installed toolchains or official documentation when version-sensitive.
5. Verify the scaffold builds; do not assume it is valid.

Useful PowerShell commands:
```powershell
git status --short --branch
Get-ChildItem -Force
docker compose config
docker compose ps
go version
node --version
npm --version
```

## Domain map
```text
Organization
  └── Tournament
       ├── Registration
       ├── Participant / Team
       ├── Draft Session
       └── Stage
            └── Match
                 └── Race
                      └── Versioned Race Result
                           └── Scoring Calculation
                                ├── Score Entries
                                └── Standings
                                     └── Advancement
```
This is conceptual, not a mandate for one table per noun. Normalize according to invariants and query needs; document important schema decisions.

## Domain boundaries
- Identity & Access: users (including `uma_id`, `discord_id`, `discord_username`, `discord_avatar`), email/password + Discord OAuth2 (`golang.org/x/oauth2`), sessions, role assignments, permissions, scopes.
- Organization: internal organization operations first — ONLY `platform_admin` may create organizations (`POST /api/v1/organizations` rejects regular users with `403 Forbidden`); Platform Admin provisions organizations and delegates Org Owner/Admin/Staff roles.
- Tournament: configuration, publication, lifecycle, official schedule/prize/rules, and dedicated Discord announcement channel binding (`discord_guild_id`, `discord_channel_id`, `discord_role_id`, `discord_announce_enabled`).
- Registration & Player Records: applications capturing `uma_id` (ID Uma / Trainer ID) and `discord_id`/`discord_username`, full Admin/Panitia CRUD (manual add, edit, reject, withdraw, safe delete), Bulk CSV Import (with template & per-row error report), and UTF-8 CSV/JSON player export.
- Team & Participant: tournament participants (with `uma_id`, `seed_number`, `status`), teams, roster membership (teammates join existing forming team up to `team_size`).
- Finance: Midtrans Snap online payment gateway + manual transfer evidence, Finance verification, idempotent refunds, CSV reports.
- Check-in & Seeding: attendance and allocation.
- Announcement, Notification & Discord Bot: public/internal announcements, in-app Notification Bell, and lightweight async Discord Announcer Bot (`disgoorg/disgo`) dispatching embeds to tournament channels + read-only/admin Slash Commands (`/owi-tournaments`, `/owi-info`, `/owi-status`, `/owi-announcements`, `/owi-bind`).
- Draft (UmaDrafter-style + Umapyoi): sessions supporting Pre-Ban → Snake Pick → Post-Ban phases (or standard picks), powered by cached Umapyoi (`umapyoi.net/api/v1/character/list`, Umamusume category) character portraits/metadata, supporting both Organizer Draft and Player Draft with turn enforcement and live WebSocket updates.
- Competition: stages, formats, brackets, pairings, advancement.
- Match: schedule, participants, match state/outcome.
- Race: race config, participants, submitted result, evidence, verification.
- Scoring: rules/versions, deterministic calculation, provenance.
- Standings: rankings, tie-break outcomes, projections/snapshots.
- Announcement & Notification: public/internal communication.
- Broadcast: OBS/browser overlay endpoints and subscriptions.
- Audit: append-only sensitive-action history.

Avoid circular module dependencies. Use application-level orchestration for cross-module use cases.

## Scoring invariants
- Only verified race results contribute to official scoring.
- Every score calculation references exact result and scoring-rule versions.
- Re-running calculations cannot duplicate score entries.
- Corrected results supersede but do not erase previous versions.
- Recalculate affected scores and check advancement impacts after corrections.
- Team aggregation is configurable: all members by default, Top N as an option.
- Tie-break rules are ordered and deterministic; unresolved ties require manual resolution.
- Do not assume a match has exactly one race or automated gameplay telemetry exists.

## Lifecycle invariants
Maintain separate state machines for tournament, registration, payment, participant, team, draft, stage, match, race, result verification, and scoring. Every transition is validated server-side. A match cannot complete while required races lack verified final results or an approved exception. A tournament cannot finalize while required competition work or disputes remain open.

## Authorization and audit
Use RBAC with organization/tournament resource scope. Resolve active grants on the server. Do not trust frontend role labels. Default separation of duties: Operator submits; Verifier verifies; users cannot verify their own submissions unless a separately approved emergency override exists. Finance is scoped. Players cannot edit official results or scoring rules.

Audit sensitive mutations with actor, scope, action, resource, reason, timestamp, and safe before/after data. Do not log secrets or sensitive payment details.

## API and realtime
- REST is authoritative for commands and queries.
- Use consistent error envelopes, validation errors, pagination, and filtering.
- Use idempotency for retryable operations such as payment submission, result submission, and scoring jobs.
- WebSocket events should include event ID/type, resource scope, resource ID, version/sequence where useful, and timestamp.
- Publish events only after the database transaction commits.
- Clients resync from REST after reconnect; never trust client-calculated totals or winners.

## Database
- PostgreSQL is source of truth; use foreign keys, unique/check constraints, and transactions.
- Store timestamps in UTC.
- Choose one identifier strategy consistently and document it.
- Version race results and scoring rules.
- Do not store derived totals as the only truth.
- Document whether standings are recomputed, projected, or snapshotted, including rebuild strategy.
- Applied migrations are immutable.
- Never run `docker compose down -v`, drop/truncate data, or reset migrations without explicit user approval.

## UI workflows
- Public: discovery, details, schedule, bracket, live standings, announcements.
- Player: registration, payment, team/roster, check-in, draft, schedule, results.
- Organizer: setup, participants, draft, stage/match/race operations, scoring config.
- Operator: assigned races and result entry.
- Verifier: queue, evidence review, approve/reject/correction.
- Finance: payment verification, refunds, reports.
- Organization admin: member/role and tournament oversight.

All screens need loading, empty, error, permission-denied, and success states. Do not expose private information in public responses.

## Infrastructure audit checklist
When touching Compose, verify:
- `docker compose config` succeeds with `.env` populated.
- Secrets are not committed and no weak production defaults exist.
- Service-to-service URLs use Compose service names, not `localhost`.
- Redis health check receives its password inside the container environment.
- PostgreSQL health check uses configured user/database.
- Volumes are intentional and persistent.
- Database/cache ports are not publicly exposed in production.
- Backend readiness checks required dependencies.
- `.dockerignore` excludes `.env`, `.git`, `node_modules`, and `.next` from relevant build contexts.
- Containers run non-root where practical.
- No destructive volume reset without approval.

## Task recipe
1. Define user story and acceptance criteria.
2. Identify domain owner, states, permission, and audit needs.
3. Define data/API changes before UI work.
4. Implement a thin vertical slice: migration → domain/application → API → tests → UI.
5. Add concurrency/idempotency protections.
6. Update docs and examples.
7. Run format, lint/build, unit/integration tests, and Docker validation where possible.
8. Report exact commands, actual outcomes, limitations, and next focused step.

## Completion report
Include: implemented work; key files; exact validation commands/results; security/data notes; known limitations; one recommended next step.
