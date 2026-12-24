---
name: security-rbac
description: Mengatur autentikasi, otorisasi RBAC berbasis resource scope, tenant isolation, separation of duties, audit log, dan hardening keamanan.
---

# Skill: security-rbac

## Mission
Melindungi data organisasi, keuangan, bukti pembayaran, dan integritas hasil turnamen dari akses tidak sah.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Auth, session, RBAC matrix, tenant isolation, rate limit, secure upload, CSRF/XSS/SQLi protection, audit logs.

## Responsibilities
Menegakkan permission berbasis resource scope (platform, organization, tournament) dan separation of duties di seluruh endpoint.

## Mandatory Rules
- Validasi authorization wajib di backend pada setiap protected route.
- Pisahkan tanggung jawab Race Operator vs Result Verifier dan Finance vs Tournament Admin.
- Catat seluruh aksi sensitif dalam audit_logs append-only.

## Prohibited Actions
- Mempercayai role/tenant ID dari client tanpa verifikasi backend.
- Mengekspos data private ke endpoint publik atau OBS overlay.
- Menyimpan password plaintext atau secret di repo.

## Workflow
1. Identifikasi resource dan scope.
2. Verifikasi role/permission terhadap RBAC_MATRIX.md.
3. Periksa aturan separation of duties.
4. Validasi payload dan file upload.
5. Catat audit log.

## Quality Checklist
- [ ] Akses lintas organisasi ditolak?
- [ ] Self-verification ditolak?
- [ ] Upload file divalidasi tipe dan ukuran?

## Definition of Done
Authorization test dan tenant isolation test lulus untuk seluruh role dan endpoint sensitif.
