# Data Dictionary (Kandidat Desain Awal)

| Tabel | Modul Pemilik | Deskripsi | Catatan Penting |
|---|---|---|---|
| `users` | `identity` | Akun pengguna platform | Email unik, password hash |
| `roles` / `permissions` | `identity` | Definisi RBAC & scope | Scope: platform/org/tournament |
| `organizations` | `organization` | Tenant penyelenggara | Slug unik |
| `organization_members` | `organization` | Relasi user ↔ org + role | Unique `(org_id, user_id)` |
| `tournaments` | `tournament` | Master data turnamen | Status lifecycle utama |
| `tournament_settings` | `tournament` | Mode, draft mode, kuota | 1:1 dengan `tournaments` |
| `registrations` | `registration` | Pendaftaran peserta/tim | State machine terpisah |
| `payments` | `finance` | Bukti bayar & verifikasi | State machine terpisah |
| `participants` | `participant` | Peserta terkonfirmasi | Terhubung ke `registrations` |
| `teams` / `team_members` | `team` | Tim & anggota roster | Lock saat kompetisi mulai |
| `checkins` / `seeds` | `checkin_seeding` | Kehadiran & urutan seed | Index `(tournament_id, participant_id)` |
| `draft_sessions` / `draft_picks` | `draft` | Sesi & riwayat pick draft | Append-only picks |
| `competition_formats` | `competition` | Master format kompetisi | Single Elim, RR, DE, Swiss, League |
| `stages` | `competition` | Tahap dalam turnamen | Urutan `order_index` |
| `matches` | `match` | Pertandingan dalam stage | Dapat memiliki `1..N` race |
| `races` / `race_participants` | `race` | Race & daftar peserta | State machine terpisah |
| `race_results` / `race_result_entries` | `race` | Versi hasil & detail placement | Immutable/versioned |
| `scoring_configs` | `scoring` | Header konfigurasi scoring | Relasi ke turnamen |
| `scoring_rule_versions` / `scoring_rules` | `scoring` | Versi & aturan poin | Locked saat `in_progress` |
| `score_entries` | `scoring` | Hasil kalkulasi skor atomik | Unique constraint idempotency |
| `standings` | `standings` | Peringkat terhitung | Flag `is_unresolved_tie` |
| `tie_break_rules` | `standings` | Aturan pemecah seri berurut | `priority_order` unik |
| `advancement_rules` | `advancement` | Aturan lolos antar stage | `from_stage_id → to_stage_id` |
| `announcements` / `notifications` | `announcement` | Pengumuman & notifikasi | Publik vs terarah |
| `broadcast_configs` | `broadcast` | Pengaturan OBS overlay | Hanya field publik |
| `audit_logs` | `audit` | Jejak audit append-only | Menyimpan before/after & reason |
