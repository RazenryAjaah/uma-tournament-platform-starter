# Match & Race System Domain

- Relasi struktural: **1 Match memiliki `1..N` Race**. Dilarang mengasumsikan satu match hanya terdiri dari satu race.
- Peserta race dicatat di `race_participants`.
- Match baru dapat ditandai `completed` apabila seluruh race wajib di dalamnya telah memiliki hasil `verified`.
- Penundaan atau pembatalan race wajib mencatat alasan pada `audit_logs`.
