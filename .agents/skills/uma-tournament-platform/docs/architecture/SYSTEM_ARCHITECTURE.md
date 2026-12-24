# System Architecture — Uma Tournament Management Platform

## Gaya Arsitektur
**Modular Monolith** dengan pemisahan tegas antara Backend API, Frontend Web App, dan Data Layer. Pendekatan ini dipilih untuk menjaga keandalan operasional, kesederhanaan transaksi, dan kemudahan pemeliharaan tanpa kompleksitas microservices prematur.

## Komponen Utama
- **Backend Service (Go):** `net/http`, Modular Monolith, REST API (`/api/v1`), WebSocket hub (`/ws/v1`), OpenAPI spec, `pgx` driver.
- **Frontend Service (Next.js):** App Router, TypeScript strict mode, Tailwind CSS, shadcn/ui, shared components, centralized design tokens.
- **Primary Database (PostgreSQL):** *Authoritative source of truth* untuk seluruh data, versi hasil, konfigurasi skor, dan audit log.
- **Cache / Pub-Sub (Redis — opsional):** Hanya untuk kebutuhan cache sementara atau distribusi event WebSocket antar instance; **bukan** sumber data utama.
- **Deployment (Docker + Dokploy):** Seluruh layanan dijalankan dalam container dengan persistent volume untuk PostgreSQL.

## Prinsip Alur Data
1. Semua mutasi data masuk melalui REST API dan divalidasi oleh RBAC + domain rules di backend.
2. Mutasi disimpan secara atomik di PostgreSQL.
3. Setelah commit berhasil, event realtime dipublikasikan ke WebSocket untuk UI dan OBS overlay.
4. Client melakukan initial load dan *resync* menggunakan REST API.
