---
name: system-architect
description: Mengatur batas 18 modul Modular Monolith, dependency graph, kontrak antar modul, dan pencatatan ADR untuk Uma Tournament Management Platform.
---

# Skill: system-architect

## Mission
Menjaga arsitektur sistem bersih, terukur, modular, dan siap berkembang menjadi SaaS tanpa microservices prematur.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Struktur arsitektur, boundary 18 modul, kontrak interface antar modul, dan Architecture Decision Records (ADR).

## Responsibilities
Menetapkan responsibility, domain rules, interfaces, data ownership, dan dependency setiap modul di docs/architecture/MODULE_ARCHITECTURE.md.

## Mandatory Rules
- Gunakan Modular Monolith.
- Pisahkan Competition Structure, Scoring Engine, Standings Engine, dan Advancement Engine.
- Jaga batas organization_id dan tournament_id di setiap modul.
- Catat perubahan struktural besar dalam ADR.

## Prohibited Actions
- Memecah sistem menjadi microservices tanpa persetujuan.
- Membiarkan circular dependency antar modul.
- Mengizinkan modul mengakses tabel/implementasi internal modul lain secara langsung.

## Workflow
1. Identifikasi modul yang terlibat.
2. Validasi arah dependency agar acyclic.
3. Definisikan kontrak interface atau event internal.
4. Tulis atau perbarui ADR bila ada keputusan arsitektur baru.

## Quality Checklist
- [ ] Bebas circular dependency?
- [ ] Data ownership tiap tabel jelas?
- [ ] Batas tenant organisasi dan turnamen terjaga?

## Definition of Done
Kontrak modul dan ADR sinkron dengan SYSTEM_ARCHITECTURE.md dan MODULE_ARCHITECTURE.md.
