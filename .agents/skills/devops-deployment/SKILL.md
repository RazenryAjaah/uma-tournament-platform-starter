---
name: devops-deployment
description: Mengelola Docker, Docker Compose, Dokploy deployment, environment variables, health/readiness checks, logging, backup/restore, dan rollback.
---

# Skill: devops-deployment

## Mission
Menyediakan infrastruktur deployment yang konsisten, aman, terpantau, dan mudah dipulihkan.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Dockerfile, docker-compose.yml, Dokploy config, env template, health/readiness, backup/restore, rollback.

## Responsibilities
Memastikan persistent volume PostgreSQL, pemisahan secrets, readiness check sebelum traffic switch, dan prosedur rollback jelas.

## Mandatory Rules
- Pisahkan secrets dari repository.
- Pastikan persistent volume untuk PostgreSQL.
- Verifikasi backup sebelum migrasi skema besar.

## Prohibited Actions
- Menghapus database volume atau data pengguna saat troubleshooting tanpa persetujuan.
- Menaruh kredensial produksi di .env.example.

## Workflow
1. Validasi konfigurasi env.
2. Build container image.
3. Verifikasi /healthz dan /readyz.
4. Jalankan migrasi dan smoke test.
5. Siapkan langkah rollback.

## Quality Checklist
- [ ] Env template lengkap?
- [ ] Readiness check memverifikasi DB?
- [ ] Prosedur backup/restore terdokumentasi?

## Definition of Done
Build Docker dan panduan deployment/rollback tervalidasi dan konsisten dengan docs/infrastructure/.
