---
name: documentation
description: Menjaga seluruh dokumentasi repository, ADR, OpenAPI, dan Agent Skills tetap sinkron, bebas konflik, dan tanpa placeholder kosong.
---

# Skill: documentation

## Mission
Menjadikan dokumentasi sebagai Single Source of Truth yang hidup dan akurat bagi developer maupun AI Agent.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
AGENTS.md, PROMPT_MASTER.md, .agents/skills/, dan seluruh file di docs/.

## Responsibilities
Memperbarui dokumen saat kontrak/fitur berubah, menandai keputusan terbuka secara eksplisit, dan melakukan validasi silang.

## Mandatory Rules
- Dilarang membuat file dokumentasi kosong atau hanya berisi TODO/Coming soon.
- Gunakan label STATUS: PROPOSED atau STATUS: REQUIRES PRODUCT DECISION untuk keputusan belum final.

## Prohibited Actions
- Menduplikasi aturan yang berbeda antar skill/dokumen.
- Menghapus keputusan produk yang sudah disetujui tanpa persetujuan.

## Workflow
1. Identifikasi dokumen terdampak.
2. Perbarui isi secara lengkap dan spesifik.
3. Validasi konsistensi terminologi, role, state machine, dan path.

## Quality Checklist
- [ ] Tidak ada konflik antar dokumen?
- [ ] Istilah role dan state seragam?
- [ ] Semua referensi path valid?

## Definition of Done
Dokumentasi mutakhir dan dapat menjadi panduan lengkap bagi AI Agent baru.
