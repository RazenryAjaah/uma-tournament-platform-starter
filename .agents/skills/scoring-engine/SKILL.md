---
name: scoring-engine
description: Merancang dan memvalidasi perhitungan skor, versioning rule, agregasi tim (All/Top N), tie-break, manual resolution, dan recalculation.
---

# Skill: scoring-engine

## Mission
Menjamin perhitungan skor turnamen akurat, dapat diaudit, deterministik, dan idempotent.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Scoring Engine, Standings Engine, Advancement Engine, tie-break rules, manual tie resolution, recalculation.

## Responsibilities
Menangani placement, bonus, participation, penalty points; agregasi individual/team (All/Top N); rule locking dan versioning.

## Mandatory Rules
- Hanya hasil berstatus verified yang masuk scoring resmi.
- Input sama + rule version sama harus selalu menghasilkan output sama.
- Recalculation tidak boleh membuat score_entries duplikat.
- Kunci scoring rules saat kompetisi dimulai.

## Prohibited Actions
- Menghapus riwayat verified result atau score_entries lama.
- Mengubah scoring rules aktif tanpa elevated permission, alasan wajib, dan versi baru.
- Membiarkan tie unresolved lolos otomatis ke stage berikutnya.

## Workflow
1. Ambil versi terbaru hasil verified.
2. Gunakan scoring_rule_version yang berlaku.
3. Hitung skor deterministik dan simpan idempotent.
4. Bangun standings dan terapkan tie-break berurutan.
5. Evaluasi dampak advancement.

## Quality Checklist
- [ ] Deterministik dan idempotent?
- [ ] Unverified result diabaikan?
- [ ] Koreksi hasil memicu versi baru dan cek advancement?

## Definition of Done
Unit test, idempotency test, Top N aggregation test, dan correction recalculation test lulus.
