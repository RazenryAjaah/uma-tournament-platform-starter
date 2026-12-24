# User Roles — Uma Tournament Management Platform

Otorisasi menggunakan RBAC dengan resource scope: **Platform**, **Organization**, dan **Tournament**.

| Role | Scope Utama | Tanggung Jawab Inti |
|---|---|---|
| Platform Administrator | Platform | Mengelola platform, organisasi, akun, konfigurasi global, dan platform settings. |
| Organization Owner | Organization | Memiliki organisasi, mengelola anggota, role organisasi, dan turnamen organisasi. |
| Organization Administrator | Organization | Mengelola operasional organisasi, anggota sesuai permission, dan turnamen. |
| Tournament Administrator | Tournament | Mengelola konfigurasi dan operasional turnamen, participant, stage, match, dan race. |
| Organizer | Tournament | Mengelola registrasi, peserta, tim, check-in, draft, dan pertandingan. |
| Finance | Organization / Tournament | Memeriksa pembayaran, verifikasi bukti transaksi, status pembayaran, refund (bila ada), laporan keuangan. |
| Race Operator | Tournament | Mengelola race yang ditugaskan, input hasil race, submit untuk verifikasi, update status operasional race. |
| Result Verifier | Tournament | Memeriksa hasil dan bukti race, approve/reject dengan alasan, mengelola koreksi hasil sesuai permission. |
| Player | Tournament / Self | Registrasi, pembayaran, check-in, ikut draft, melihat jadwal, hasil, dan standings. |
| Spectator | Public | Melihat informasi publik, bracket, pertandingan, leaderboard, dan pengumuman. |

Catatan keamanan: `Race Operator` dan `Result Verifier` wajib memiliki pemisahan tanggung jawab. Secara default, pengguna tidak boleh memverifikasi hasil yang ia submit sendiri.
