# Product Scope — OWI (Uma Tournament Platform)

## In-Scope — Tier 1 (Fokus Operasional Utama)
- **Identitas & OAuth2:** Registrasi/Login email & password + **Discord OAuth2 (`golang.org/x/oauth2`)** untuk login/tautan `discord_id` & `discord_username`.
- **Manajemen Organisasi & RBAC:** Operasi internal (`platform_admin` provision organisasi), manajemen member, role scoped, dan audit trail.
- **Pendaftaran Turnamen Gratis & Berbayar:** Setup turnamen, jadwal resmi, batas slot, mode Individual/Team, pembayaran **Midtrans Snap** + **Bukti Transfer Manual**, verifikasi Finance, dan refund idempoten.
- **Manajemen Data Peserta Lengkap (CRUD + Import/Export):**
  - Tambah peserta manual oleh panitia/admin.
  - Edit lengkap data peserta (`display_name`, `uma_id`, `discord_id`, `team_name`, `seed_number`, `status`, `admin_notes`).
  - Konfirmasi, Reject (dengan alasan), Self-Withdraw, Disqualify, Check-in, dan Hapus aman untuk entri tanpa riwayat transaksi/hasil resmi.
  - **Bulk Import CSV** (dilengkapi template CSV & laporan validasi per baris).
  - **Export CSV & JSON** (`id_player`, `id_uma`, `discord_id`, `team_name`, status pendaftaran/pembayaran/peserta).
- **Pengumuman Resmi & OWI Discord Announcer Bot (`disgoorg/disgo`):**
  - Pengumuman resmi di halaman publik, Notification Bell, dan **auto-dispatch ke channel Discord khusus per turnamen** via antrean async non-blocking.
  - Slash commands Discord ringan (`/owi-tournaments`, `/owi-info`, `/owi-status`, `/owi-announcements`, `/owi-bind`) memakai service backend internal.

## In-Scope — Tier 2 (Modul Kompetisi Lanjutan — Tetap Tersedia)
- UmaDrafter (Pre-Ban → Snake Pick → Post-Ban) berbasis katalog `umapyoi.net` + Live Draft Room.
- Stage/Match/Multi-Race (Single Elimination, Round Robin, Points/League).
- Race Result Submission, Verification (Separation of Duties), Versioned Correction, Scoring Engine, Individual/Team Standings, Manual Tie-Break, dan OBS Overlay.

## Out-of-Scope (Saat Ini)
- Microservices terdistribusi prematur.
- Scraping otomatis hasil game Uma Musume (`STATUS: REQUIRES PRODUCT DECISION`).
- Aplikasi mobile native (`STATUS: PROPOSED` — API OWI sudah siap untuk client mobile/desktop di fase V2.0).
