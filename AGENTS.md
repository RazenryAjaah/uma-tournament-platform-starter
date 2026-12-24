# AGENTS.md — OWI (Uma Tournament Registration & Operations Platform)

## 1. Identitas & Tujuan Produk
- **Nama Aplikasi:** OWI — Uma Tournament Platform
- **Kategori:** Tournament Registration, Player Records & Official Announcement Platform (dengan modul kompetisi lanjutan)
- **Fokus Game:** Uma Musume: Pretty Derby
- **Fokus Utama (Tier 1 — Prioritas Operasional):**
  1. **Pendaftaran Turnamen Mudah & Rapi** untuk peserta, admin, dan panitia — mendukung turnamen **Gratis** maupun **Berbayar** (Midtrans Snap + Bukti Transfer Manual + Verifikasi Finance).
  2. **Pendataan & Manajemen Player Lengkap (Full CRUD + Import/Export):** pencatatan `ID Player`, `ID Uma`, `Discord ID`, `Team`, `Seed`, `Status`, catatan panitia, Bulk Import CSV, dan Export CSV/JSON siap pakai.
  3. **Informasi & Pengumuman Resmi Terintegrasi Discord:** pengumuman dan update turnamen disinkronkan secara otomatis dan ringan ke channel khusus Discord oleh **OWI Discord Announcer Bot** (`disgoorg/disgo`) + autentikasi/tautan akun via **Discord OAuth2** (`golang.org/x/oauth2`).
- **Modul Lanjutan (Tier 2 — Dipertahankan untuk Pengembangan):** UmaDrafter (Umapyoi), Bracket/Stage (Single Elimination, Round Robin, Points/League), Multi-Race Result Verification/Correction, Scoring & Standings Engine, serta OBS Broadcast Overlay tetap tersedia dan dipelihara tanpa mengganggu kesederhanaan alur pendaftaran.
- **Kepemilikan:** Operasi internal organisasi penyelenggara turnamen terlebih dahulu (`platform_admin` membuat organisasi), dengan batas `organization_id` dan `tournament_id` agar siap berkembang ke SaaS di masa depan.

## 2. Target Technical Stack (Baseline Dikunci)
- **Backend:** Go, `net/http`, Modular Monolith, REST API, WebSocket, PostgreSQL, `pgx`, versioned SQL migrations, `golang.org/x/oauth2` (Discord OAuth2), `disgoorg/disgo` (Lightweight Discord Announcer Bot), Midtrans Snap/Core API.
- **Frontend:** Next.js, TypeScript strict mode, App Router, Tailwind CSS, shadcn/ui, shared component architecture, centralized design tokens, anti-misclick confirmation dialogs.
- **Infrastructure:** Docker, Docker Compose, PostgreSQL (*authoritative source of truth*), Redis (opsional, non-authoritative), Dokploy untuk deployment.

Dilarang mengganti teknologi yang sudah disepakati tanpa alasan teknis kuat dan persetujuan eksplisit.

## 3. Arsitektur & Batas Modul (Modular Monolith)
Sistem dibagi menjadi modul dengan batas tanggung jawab tegas dan bebas *circular dependency*:
- **Tier 1 (Fokus Utama — Pendaftaran, Pendataan & Informasi Resmi):**
  1. Identity & Access (+ Discord OAuth2)
  2. Organization & Staff Governance
  3. Tournament & Official Schedule
  4. Registration & Full Player Record CRUD (Manual Create, Edit, Delete, Bulk CSV Import, CSV/JSON Export)
  5. Participant, Check-in, Seeding & Team Roster
  6. Finance & Payment Gateway (Midtrans Snap + Manual Proof + Refund)
  7. Official Announcements, In-App Notifications & **Lightweight Discord Announcer Bot** (`disgoorg/disgo`)
  8. Audit & Activity Log
- **Tier 2 (Modul Kompetisi Lanjutan — Tetap Tersedia):**
  9. Draft (UmaDrafter + Umapyoi)
  10. Competition, Stages, Matches & Multi-Race
  11. Result Verification, Versioned Correction, Scoring & Standings Engine
  12. Realtime WebSocket & OBS Broadcast Overlay

**Aturan Khusus Discord Bot:**
- Bot wajib berjalan ringan (async non-blocking buffered queue setelah DB commit), menggunakan service/data internal tanpa membebani HTTP API.
- Kegagalan koneksi/rate-limit Discord **tidak boleh** menggagalkan request REST API utama.
- Setiap pengiriman pengumuman bot dicatat pada `discord_dispatch_logs`.

## 4. Domain Invariants (Wajib Dipatuhi)
1. **Unverified ≠ Official:** Hanya hasil berstatus `verified` yang boleh memengaruhi `score_entries`, `standings`, dan `advancement`.
2. **Separation of Duties:** `Race Operator` tidak boleh memverifikasi hasil yang disubmit sendiri secara default; `Finance` terpisah dari approval operasional kompetisi.
3. **Immutable History:** Riwayat `race_results`, `scoring_rule_versions`, `score_entries`, dan `audit_logs` tidak boleh dihapus. Koreksi selalu membuat versi baru dengan *mandatory reason*.
4. **Match ↔ Race:** Satu Match dapat memiliki `1..N` Race.
5. **Scoring Engine:** Harus *configurable*, *versioned*, *deterministic*, dan *idempotent*. Dikunci saat kompetisi dimulai.
6. **Multi-State Machine:** Dilarang menyatukan seluruh lifecycle ke satu kolom `tournaments.status`.
7. **Authoritative Source:** PostgreSQL dan REST API adalah sumber data utama; Redis dan WebSocket bukan *source of truth*.

## 5. Aturan Backend & Database
- Semua protected API wajib menegakkan RBAC berbasis resource scope (`platform`, `organization`, `tournament`) di backend.
- Gunakan parameterized query (`pgx`) untuk mencegah SQL injection.
- Gunakan transaksi PostgreSQL untuk perubahan state kritis, verifikasi pembayaran, submit/verifikasi hasil, dan recalculation skor.
- Simpan seluruh timestamp dalam UTC (`TIMESTAMPTZ`).
- Dilarang menghapus atau mengedit SQL migration yang sudah diterapkan.

## 6. Aturan Frontend
- Gunakan TypeScript strict mode, shared components, dan centralized design tokens.
- Dilarang menaruh business logic scoring atau otorisasi hanya di frontend.
- Setiap halaman wajib menangani state: loading, empty, error, success, validation, forbidden, responsive, dan accessibility.
- Hindari dekorasi UI yang menghambat operasional turnamen.

## 7. Security, Testing & Git Hygiene
- Cegah XSS, CSRF (bila relevan), SQL injection, dan brute-force via rate limiting.
- Validasi tipe/ukuran file upload bukti bayar dan bukti hasil.
- Dilarang mengklaim test berhasil jika belum benar-benar dijalankan.
- Dilarang menghapus database, Docker volume, secrets, atau konfigurasi pengguna saat troubleshooting.
- Commit kecil, fokus, dan deskriptif per modul atau perbaikan.

## 8. Documentation & Conflict Resolution
Jika terjadi konflik antar dokumen atau permintaan:
1. Non-negotiable rules di `AGENTS.md` dan `docs/product/PRODUCT_REQUIREMENTS.md` menjadi acuan tertinggi.
2. Kontrak domain dan database mengalahkan asumsi implementasi UI.
3. Perubahan arsitektur besar wajib melalui ADR (`docs/architecture/ADR/`) dan persetujuan manusia.
4. Keputusan yang belum disetujui wajib diberi label eksplisit `STATUS: PROPOSED` atau `STATUS: REQUIRES PRODUCT DECISION`.

## 9. Definition of Done
Sebuah pekerjaan dianggap selesai apabila:
- Sesuai scope roadmap (`P0`, `P1`, `P2`) dan acceptance criteria.
- Tidak melanggar batas modul atau domain invariant.
- Authorization backend dan audit logging terpasang untuk aksi penting.
- Test yang relevan telah ditulis dan dijalankan (atau dilaporkan belum dijalankan secara jujur).
- Dokumentasi dan spesifikasi OpenAPI diperbarui.
