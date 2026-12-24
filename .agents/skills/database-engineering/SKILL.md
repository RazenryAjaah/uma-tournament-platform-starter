---
name: database-engineering
description: Mengelola desain schema PostgreSQL, ERD, data dictionary, indexing, constraints, transaksi, dan kebijakan versioned SQL migrations.
---

# Skill: database-engineering

## Mission
Menjaga integritas, keandalan, dan konsistensi data jangka panjang di PostgreSQL sebagai authoritative source of truth.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Schema desain, SQL migrations, ERD, data dictionary, indexes, constraints, versioning data.

## Responsibilities
Merancang tabel berdasarkan analisis domain, menambahkan FK/unique/check constraints, index isolasi tenant, dan menulis migrasi forward-safe.

## Mandatory Rules
- Gunakan PostgreSQL sebagai authoritative database.
- Gunakan timestamp UTC (TIMESTAMPTZ).
- Pertahankan migrasi yang sudah diterapkan secara immutable.
- Pastikan operasi kritis bersifat transaksional dan idempotent.

## Prohibited Actions
- Menggunakan Redis sebagai authoritative store.
- Menghapus atau mengedit file migrasi yang sudah diterapkan.
- Menghapus Docker volume atau data pengguna.

## Workflow
1. Analisis entitas dan module ownership.
2. Buat file SQL migration baru berurutan.
3. Tambahkan FK, unique, check constraints, dan index.
4. Uji migrasi dari DB kosong dan DB eksisting.
5. Perbarui DATA_DICTIONARY.md.

## Quality Checklist
- [ ] Constraint integritas lengkap?
- [ ] Index mendukung filter organization_id/tournament_id?
- [ ] Aman untuk rollback aplikasi?

## Definition of Done
Migrasi berjalan bersih, schema sesuai ERD, dan DATA_DICTIONARY.md terbarui.
