# Acceptance Criteria (Ringkasan Baseline)

- **Auth & RBAC:** Endpoint terproteksi menolak akses tanpa izin dan akses lintas organisasi; `Race Operator` tidak dapat memverifikasi hasil miliknya sendiri.
- **Registration & Payment:** Registrasi berbayar tidak berubah menjadi `confirmed` sebelum Finance menyetujui bukti bayar.
- **Match & Race:** Satu match dapat menyimpan lebih dari satu race; match baru selesai setelah semua race wajib terverifikasi.
- **Scoring & Verification:** Hasil unverified tidak masuk ke official standings; recalculation berulang tidak membuat duplikat `score_entries`.
- **Correction:** Koreksi hasil verified wajib memiliki alasan, menyimpan riwayat lama, memicu recalculation, dan mengecek dampak advancement.
- **Realtime & Overlay:** OBS overlay hanya menampilkan data publik dan melakukan REST resync saat reconnect.
