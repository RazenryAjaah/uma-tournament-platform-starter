# Deployment Guide (Dokploy)

1. Pastikan seluruh environment variables dan secrets terpasang di Dokploy.
2. Build container image `backend` dan `frontend`.
3. Lakukan backup PostgreSQL sebelum menjalankan migrasi skema besar.
4. Jalankan versioned SQL migrations.
5. Deploy container dan tunggu endpoint `/readyz` mengembalikan status sehat (`200 OK`).
6. Lakukan smoke test (auth, read turnamen, WebSocket connect, OBS overlay).
7. **Rollback:** Redeploy image tag versi sebelumnya melalui Dokploy; jangan menghapus volume database.
