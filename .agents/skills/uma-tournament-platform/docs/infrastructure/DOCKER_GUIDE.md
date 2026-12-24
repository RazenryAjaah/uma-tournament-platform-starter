# Docker Guide

Arsitektur `docker-compose.yml` terdiri dari:
- `backend` (Go API & WebSocket server)
- `frontend` (Next.js production build)
- `postgres` (PostgreSQL dengan **persistent volume** wajib)
- `redis` (opsional, untuk cache/pub-sub non-authoritative)

Aturan operasional: **Dilarang** menjalankan `docker compose down -v` atau menghapus volume PostgreSQL saat troubleshooting tanpa persetujuan eksplisit.
