# Data Access Policy

- **Publik & OBS Overlay:** Hanya judul turnamen, stage, match, race, nama peserta/tim publik, standings resmi (verified), dan pengumuman publik.
- **Internal Terbatas:** Bukti pembayaran, data kontak pribadi, catatan internal Finance, dan `audit_logs` hanya dapat diakses oleh role berizin dalam scope organisasi/turnamen terkait.
- **Isolasi Lintas Organisasi:** Permintaan terhadap resource milik organisasi lain wajib ditolak (`403`/`404`).
