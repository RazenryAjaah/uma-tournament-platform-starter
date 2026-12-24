# Product Vision — OWI (Uma Tournament Platform)

## Identitas Produk
- **Nama Aplikasi:** OWI — Uma Tournament Platform
- **Kategori:** Tournament Registration, Player Records & Official Announcement Platform
- **Fokus Game:** Uma Musume: Pretty Derby
- **Kepemilikan Awal:** Internal organisasi penyelenggara turnamen, dirancang dengan batas organisasi (`organization_id`) dan turnamen (`tournament_id`) yang jelas agar siap berkembang menjadi SaaS tanpa membangun ulang seluruh sistem.

## Misi Produk
Menyediakan platform pendaftaran dan pendataan peserta turnamen Uma Musume (gratis maupun berbayar) yang paling mudah digunakan oleh **Player, Admin, Panitia, dan Finance**—dilengkapi **Full CRUD data peserta**, **Import/Export CSV & JSON**, serta **distribusi informasi & pengumuman resmi otomatis ke Discord** melalui OWI Discord Bot yang ringan. Seluruh modul kompetisi lanjutan (UmaDrafter, Bracket, Verifikasi Hasil, Scoring, dan OBS Overlay) tetap dipertahankan sebagai fondasi pengembangan berkelanjutan.

## Pilar Utama OWI
1. **Pilar 1 — Frictionless Registration (Gratis & Berbayar):** Alur daftar cepat bagi peserta dengan tautan akun Discord (OAuth2), `ID Uma`, pembayaran online Midtrans Snap maupun bukti transfer manual.
2. **Pilar 2 — Neat & Complete Player Records:** Manajemen data peserta 100% CRUD oleh Admin/Panitia (tambah manual, edit biodata/seed/status/catatan, reject, withdraw, hapus aman), **Bulk Import CSV**, dan **Export CSV/JSON** siap olah.
3. **Pilar 3 — Official Announcements & Lightweight Discord Bot:** Setiap pengumuman resmi, perubahan jadwal, pembukaan registrasi, atau status check-in langsung terkirim rapi ke channel khusus Discord turnamen tanpa membebani API.
4. **Pilar 4 — Safe Staff Operations & Audit Trail:** RBAC berbasis scope, pemisahan tugas Finance vs Panitia, dialog konfirmasi anti-salah-klik, dan audit log append-only di PostgreSQL.
5. **Pilar 5 — Competition-Ready Extension:** Modul UmaDrafter, Bracket/Stage, Multi-Race Verification, Deterministic Scoring, Standings, dan OBS Overlay tetap terintegrasi dan siap dipakai kapan pun turnamen membutuhkan eksekusi penuh di dalam OWI.
