# Testing Strategy

## Backend
- Unit testing (domain rules, state transitions, tie-break).
- Integration & API testing (REST + OpenAPI contract).
- Database testing (constraints, migrations dari kosong).
- Authorization & tenant isolation testing (lintas org & separation of duties).
- Concurrency testing (batas kuota registrasi, race condition draft picks).
- Scoring, idempotency, & result correction testing.

## Frontend
- Component testing & form validation.
- Interaction testing & permission-based UI state.
- Responsive & accessibility testing.

## Infrastructure
- Docker build verification, `/healthz` & `/readyz`, migration check, serta backup/restore check.

**Aturan Jujur:** Dilarang menyatakan test berhasil jika belum benar-benar dieksekusi.
