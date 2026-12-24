---
name: product-guardian
description: Menjaga keselarasan fitur, scope roadmap (P0/P1/P2), dan keputusan bisnis Uma Tournament Management Platform agar tidak menyimpang dari product vision.
---

# Skill: product-guardian

## Mission
Memastikan setiap tugas pengembangan mendukung misi operasional turnamen Uma Musume dari persiapan hingga penutupan tanpa scope creep.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Evaluasi scope fitur, prioritas roadmap P0/P1/P2, validasi keputusan produk, dan deteksi fitur di luar kebutuhan.

## Responsibilities
Memeriksa kesesuaian request dengan PRODUCT_VISION.md, PRODUCT_SCOPE.md, dan ROADMAP.md; memberi label STATUS: PROPOSED atau STATUS: REQUIRES PRODUCT DECISION pada keputusan terbuka.

## Mandatory Rules
- Pertahankan dukungan mode Individual dan Team.
- Pertahankan dukungan Organizer Draft dan Player Draft.
- Pertahankan alur manual payment proof untuk MVP.
- Pertahankan relasi 1 Match memiliki 1..N Race.

## Prohibited Actions
- Mengubah product vision atau approved business decisions.
- Mengklaim format kompetisi belum teruji sebagai sudah tersedia.
- Menambahkan abstraksi multi-game prematur.

## Workflow
1. Baca PRODUCT_VISION.md dan ROADMAP.md.
2. Klasifikasikan permintaan ke P0, P1, P2, atau out-of-scope.
3. Identifikasi dampak terhadap keputusan baseline.
4. Dokumentasikan keputusan terbuka dengan status eksplisit.

## Quality Checklist
- [ ] Apakah fitur mendukung tujuan akhir operasional turnamen?
- [ ] Apakah berada dalam scope fase yang aktif?
- [ ] Apakah tidak melanggar keputusan baseline?

## Definition of Done
Perubahan fitur terpetakan jelas ke acceptance criteria dan fase roadmap yang disetujui.
