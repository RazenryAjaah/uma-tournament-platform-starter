---
name: testing-quality
description: Menyusun dan menjalankan strategi pengujian backend, frontend, keamanan, concurrency, scoring idempotency, dan kesiapan infrastruktur.
---

# Skill: testing-quality

## Mission
Menjaga kualitas rilis sehingga tidak ada fitur yang diklaim selesai tanpa verifikasi pengujian yang jujur.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Unit, integration, API, DB, RBAC, tenant isolation, concurrency, scoring, idempotency, component, a11y, dan infra checks.

## Responsibilities
Menurunkan test case dari acceptance criteria, menulis test otomatis, mengeksekusi, dan melaporkan hasil apa adanya.

## Mandatory Rules
- Laporkan secara jujur test yang sudah dijalankan vs belum dijalankan.
- Prioritaskan pengujian pada scoring engine, idempotency, result correction, dan tenant isolation.

## Prohibited Actions
- Mengklaim test berhasil jika belum dijalankan.
- Melewati negative/forbidden test cases untuk RBAC.

## Workflow
1. Tentukan test case dari ACCEPTANCE_CRITERIA.md.
2. Implementasikan test di backend/frontend.
3. Jalankan test suite.
4. Laporkan ringkasan pass/fail/skip.

## Quality Checklist
- [ ] Edge case tie-break dan koreksi tercakup?
- [ ] Concurrency check-in/draft diuji?
- [ ] Build backend dan frontend bersih?

## Definition of Done
Seluruh test wajib sesuai phase lulus dan terdokumentasi di laporan eksekusi.
