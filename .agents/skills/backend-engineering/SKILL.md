---
name: backend-engineering
description: Mengembangkan layanan backend Go (net/http, pgx, PostgreSQL, REST, WebSocket, OpenAPI) sesuai Modular Monolith dan domain invariants.
---

# Skill: backend-engineering

## Mission
Membangun API dan business logic backend yang deterministik, aman, transaksional, dan mudah dipelihara.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
HTTP handlers, middleware, use cases, domain entities, repository pgx, WebSocket publisher, OpenAPI spec.

## Responsibilities
Implementasi endpoint REST, validasi input, transaksi DB, idempotency key, error handling terstruktur, dan structured logging.

## Mandatory Rules
- Gunakan Go net/http dan pgx sesuai stack yang disepakati.
- Tegakkan RBAC berbasis resource scope di backend.
- Gunakan transaksi PostgreSQL untuk mutasi multi-tabel kritis.
- Gunakan parameterized query dan UTC timestamp.

## Prohibited Actions
- Mengganti stack backend secara sepihak.
- Mengandalkan validasi atau authorization di frontend.
- Menaruh secret di source code.
- Membuat fake implementation untuk endpoint produksi.

## Workflow
1. Baca kontrak domain dan API.
2. Implementasikan domain logic dan use case.
3. Implementasikan repository pgx.
4. Pasang RBAC middleware dan audit logging.
5. Tulis unit dan integration test.
6. Perbarui OpenAPI.

## Quality Checklist
- [ ] Format error konsisten?
- [ ] Transaksi atomik?
- [ ] Operasi mutasi kritis idempotent?
- [ ] Audit event tercatat?

## Definition of Done
Endpoint terhubung ke DB riil, mematuhi kontrak OpenAPI, dan lolos authorization serta integration test.
