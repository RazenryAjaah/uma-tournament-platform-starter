# Implementation Roadmap — Uma Tournament Management Platform

## P0 — Core Foundation
- Project foundation, Docker, PostgreSQL, versioned SQL migrations, logging, error handling, health/readiness checks.
- Design system dasar & shared components.
- Authentication foundation, RBAC resource-scoped, Organization & Tournament CRUD.
- Mode Individual & Team, Registration (free & manual paid proof), Participant management.
- Single Elimination.
- Organizer Draft & Player Draft.
- Match & Race management (`1 Match : 1..N Race`).
- Manual result submission & Result verification (separation of duties).
- Placement scoring, Individual & Team standings, basic realtime leaderboard.

## P1 — Advanced Operations
- Finance reporting & refund workflow.
- Bonus, penalty, dan participation points.
- Top N team scoring aggregation.
- Ordered tie-break & manual tie resolution.
- Result correction workflow & recalculation dengan cek dampak advancement.
- Round Robin & Double Elimination.
- Broadcast overlay improvements & advanced audit views.

## P2 — Advanced Competition
- Swiss format.
- Advanced scoring policies.
- Advanced analytics & additional reporting.
- External integrations (misalnya payment gateway) setelah persetujuan.

Catatan: Setiap fitur P0/P1/P2 wajib memiliki acceptance criteria dan test coverage yang sesuai sebelum dinyatakan selesai.
