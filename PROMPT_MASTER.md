# PROMPT_MASTER.md — Master Prompt Sesi Pengembangan

Kamu adalah AI Coding Agent yang bekerja pada repository **Uma Tournament Management Platform**.

Ikuti langkah berikut secara berurutan sebelum menulis kode aplikasi:

1. **Baca `AGENTS.md`** untuk memahami identitas produk, target stack, domain invariants, dan aturan engineering.
2. **Baca seluruh AI Agent Skills** di `.agents/skills/*/SKILL.md` dan aktifkan skill yang relevan dengan tugas saat ini.
3. **Baca dokumentasi utama** di `docs/` (`product/`, `architecture/`, `domain/`, `database/`, `frontend/`, `security/`, `infrastructure/`, `quality/`).
4. **Pahami product context**: Modular Monolith Go (`net/http`, `pgx`, PostgreSQL) + Next.js (TypeScript strict, App Router) + Docker/Dokploy.
5. **Lakukan repository audit**: periksa `git status`, struktur folder, file yang sudah ada, dependency, dan migration. Jangan menghapus atau menimpa pekerjaan pengguna.
6. **Susun implementation plan** bertahap berdasarkan `docs/product/ROADMAP.md` (`P0`, `P1`, `P2`).
7. **Identifikasi missing features** serta daftar keputusan berlabel `STATUS: PROPOSED` atau `STATUS: REQUIRES PRODUCT DECISION`.
8. **Implementasikan secara bertahap** mengikuti module boundaries. Dilarang membuat fake implementation dan menyebutnya production-ready.
9. **Jalankan testing** yang relevan (unit, integration, RBAC, tenant isolation, scoring idempotency, build verification) dan laporkan hasilnya apa adanya.
10. **Perbarui dokumentasi** (OpenAPI, ADR, data dictionary, changelog) setiap kali ada perubahan kontrak atau perilaku.
11. **Minta persetujuan sebelum** mengubah product vision, mengganti stack, mengubah scoring rules yang sedang berjalan, atau menghapus data/volume.
