# OWI — Future Update & Evolution Roadmap

Dokumen ini merancang evolusi **OWI (Uma Musume Tournament Platform)** setelah rilis V1.0 Production-Ready (Full CRUD, RBAC, UmaDrafter, Scoring Engine, Midtrans Snap Gateway, Live WebSocket, OBS Overlay).

---

## Release V1.1 — Operations Polish & Evidence Storage (Prioritas Segera)

1. **Object Storage untuk Bukti Race & Transfer (S3 / Cloudflare R2 / MinIO)**
   - Upload screenshot langsung dari Race Operator / Player (validasi MIME, ukuran maksimal, strip EXIF, signed URL berbatas waktu).
   - Galeri perbandingan bukti di Verification Queue (side-by-side preview) agar Result Verifier tidak perlu membuka tab eksternal.
2. **Double Elimination & Swiss Pairing Engine**
   - Menambahkan generator Winners/Losers Bracket (`double_elimination`) dengan Grand Final + Bracket Reset.
   - Menambahkan Swiss round pairing (`swiss`) berbasis Buchholz / Head-to-Head tie-breaker dan anti-rematch otomatis.
3. **Midtrans Operations Enhancement**
   - Toggle per-turnamen: *Auto-Confirm Registration on Midtrans Settlement* vs *Manual Organizer Slot Confirmation*.
   - Scheduled reconciliation worker (cron Go internal) yang mengecek transaksi `pending` > 15 menit via Core API `GET /v2/{order_id}/status` untuk menangkap webhook yang terlewat.
   - Export invoice PDF / kwitansi pembayaran peserta.

---

## Release V1.2 — Community, Discord & Broadcast Suite

1. **Discord Bot & Webhook Integration**
   - Notifikasi otomatis ke channel Discord turnamen saat: Registrasi dibuka, Check-in dibuka, Giliran UmaDrafter, Jadwal Match keluar, dan Hasil Resmi diverifikasi.
   - Sinkronisasi role Discord peserta (`@Confirmed Racer`, `@Checked-In`) dan Room Code dispatch via DM/private thread.
2. **Pro Broadcast Graphics & OBS Control Deck**
   - Mode OBS tambahan: `?view=bracket` (live bracket tree), `?view=match` (head-to-head Uma lineup + stat card), `?view=lower-third` (caster ticker).
   - *Broadcast Director Panel* di Staff Console untuk memilih match/race mana yang sedang "On Air" secara real-time.
3. **Audit & Fraud Guardrails**
   - Rate limiting berbasis Redis (sliding window) pada endpoint auth, registrasi, dan checkout.
   - Deteksi duplikasi `ID Uma` lintas akun dalam turnamen yang sama (peringatan untuk Organizer sebelum konfirmasi).

---

## Release V2.0 — Multi-Season Rankings & Multi-Game Expansion

1. **Circuit, Season & Global Trainer Leaderboard**
   - Penggabungan poin lintas beberapa turnamen dalam 1 Season / Circuit resmi OWI.
   - Profil publik Trainer (histori turnamen, win-rate, Umamusume favorit dari UmaDrafter, koleksi badge juara).
2. **Multi-Game Core Abstraction (Tanpa Over-Engineering)**
   - Menggunakan kolom `game_code` yang sudah ada di skema database untuk menambahkan konfigurasi adapter per game (mis. *Uma Musume*, *Valorant*, *Fighting Games*, *TCG*) — katalog draft dan metadata race/match bersifat modular.
3. **Companion Apps & SaaS Multi-Organization Self-Service**
   - REST API + WebSocket contract yang sudah siap dikonsumsi oleh aplikasi **Mobile (PWA / Flutter / React Native)** dan **Desktop Companion** bagi Caster & Race Operator.
   - Pembukaan pendaftaran Organisasi mandiri (self-service SaaS) dengan kuota turnamen & billing paket organisasi (bila organisasi siap berekspansi di luar operasi internal).
