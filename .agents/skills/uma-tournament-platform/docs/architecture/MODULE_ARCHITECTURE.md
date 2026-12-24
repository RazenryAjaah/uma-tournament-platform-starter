# Module Architecture — Uma Tournament Management Platform

Sistem dibagi menjadi 18 modul independen. Setiap modul memiliki struktur internal: `domain/`, `usecase/`, `repository/`, `transport/`.

| # | Modul | Tanggung Jawab Utama | Data Ownership |
|---|---|---|---|
| 1 | `identity` | Autentikasi, sesi, user, role, permission | `users`, `roles`, `permissions` |
| 2 | `organization` | Isolasi organisasi & anggota | `organizations`, `organization_members` |
| 3 | `tournament` | Setup, konfigurasi, publikasi, lifecycle | `tournaments`, `tournament_settings` |
| 4 | `registration` | Pendaftaran peserta & kuota | `registrations` |
| 5 | `participant` | Entitas peserta aktif turnamen | `participants` |
| 6 | `team` | Manajemen tim & keanggotaan | `teams`, `team_members` |
| 7 | `finance` | Bukti bayar, verifikasi, refund, laporan | `payments` |
| 8 | `checkin_seeding` | Check-in & penetapan seed | `checkins`, `seeds` |
| 9 | `draft` | Sesi Organizer/Player draft & pick | `draft_sessions`, `draft_picks` |
| 10 | `competition` | Format & struktur stage | `competition_formats`, `stages` |
| 11 | `match` | Pengelolaan match & penjadwalan | `matches` |
| 12 | `race` | Race, peserta race, input & verifikasi hasil | `races`, `race_participants`, `race_results`, `race_result_entries` |
| 13 | `scoring` | Rule versioning & kalkulasi skor | `scoring_configs`, `scoring_rule_versions`, `scoring_rules`, `score_entries` |
| 14 | `standings` | Agregasi leaderboard & tie-break | `standings`, `tie_break_rules` |
| 15 | `advancement` | Evaluasi peserta lolos antar stage | `advancement_rules` |
| 16 | `announcement` | Pengumuman & notifikasi | `announcements`, `notifications` |
| 17 | `broadcast` | Konfigurasi & endpoint publik OBS overlay | `broadcast_configs` |
| 18 | `audit` | Pencatatan jejak audit append-only | `audit_logs` |

## Aturan Dependency
- Dilarang membuat *circular dependency* antar modul.
- Komunikasi antar modul dilakukan melalui Go interface atau domain event internal, bukan query langsung ke tabel milik modul lain.
- `audit` bersifat leaf dependency yang boleh dipanggil oleh semua modul.
- Alur scoring satu arah: `race` (verified result) → `scoring` → `standings` → `advancement`.
