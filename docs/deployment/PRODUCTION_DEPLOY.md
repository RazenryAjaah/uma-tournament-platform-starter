# OWI — Panduan Deployment Produksi (Dokploy & Docker Compose)

Panduan resmi untuk men-deploy **OWI — Portal Pendaftaran Turnamen Uma Musume** ke VPS produksi menggunakan **Dokploy** (`compose.dokploy.yml`) atau **Docker Compose** generik (`compose.prod.yml`) di balik TLS Reverse Proxy (Traefik / Caddy / Nginx).

---

## 1. Pilihan File Compose

| File | Target Deployment | Catatan Jaringan |
| --- | --- | --- |
| `compose.dokploy.yml` | **Dokploy (Direkomendasikan)** | Menghubungkan **hanya** `frontend` & `backend` ke `dokploy-network` (`external: true`) dengan label `traefik.docker.network=dokploy-network`. PostgreSQL & Redis terisolasi penuh di jaringan `internal`. |
| `compose.prod.yml` | VPS Docker Compose umum (Caddy/Nginx/Traefik manual) | Seluruh service berada di jaringan `internal` tanpa ketergantungan pada `dokploy-network`. |

### Arsitektur Container
- **`postgres`** (`postgres:17-alpine`): Sumber data otoritatif dengan persistent volume `postgres_data`; **tidak membuka port publik**.
- **`redis`** (`redis:7-alpine`): Cache/koordinasi dengan autentikasi wajib (`REDIS_PASSWORD`) dan persistent volume `redis_data`; **tidak membuka port publik**.
- **`migrate`** (one-shot): Menjalankan `/app/migrate up` otomatis sebelum container `backend` berjalan (`service_completed_successfully`).
- **`backend`** (Go API + Lightweight Disgo Bot): Port internal `8080`, health check di `/health` (`/healthz`) & `/ready` (`/readyz`), berjalan non-root (`appuser`).
- **`frontend`** (Next.js 15 App Router `standalone`): Port internal `3000`, health check di `/api/health`, berjalan non-root (`appuser`).

---

## 2. Langkah Deploy di Dokploy (Step-by-Step)

### Langkah 1 — Buat Compose Service di Dokploy
1. Buka dashboard Dokploy → pilih **Project** → klik **Create Service** → pilih **Compose**.
2. Di tab **General / Provider**:
   - Hubungkan repository Git (`GitHub` / `GitLab` / `Custom Git`).
   - Pilih branch target (misal `main`).
   - Isi **Compose Path**: `compose.dokploy.yml`
   - Klik **Save**.

### Langkah 2 — Isi Environment Variables
1. Buka tab **Environment** di Dokploy.
2. Salin seluruh isi dari file [`.env.dokploy.example`](../../.env.dokploy.example) lalu ganti placeholder dengan nilai produksi Anda:
   - `POSTGRES_PASSWORD`: minimal 32 karakter acak **URL-safe alfanumerik** (`A-Z`, `a-z`, `0-9`, `-`, `_`, `.`) — hindari simbol seperti `@`, `/`, `:`, `?`, `#`, `%` karena diinterpolasi ke `DATABASE_URL`.
   - `REDIS_PASSWORD`: minimal 32 karakter acak yang berbeda dari password Postgres.
   - `CORS_ALLOWED_ORIGINS`: URL frontend persis tanpa `/` di akhir, misal `https://owi.domainanda.com`.
   - `NEXT_PUBLIC_API_BASE_URL`: disarankan **`same-origin`** (default di `compose.dokploy.yml`). Dengan `same-origin`, seluruh request browser `/api/v1/*` diteruskan langsung oleh Next.js ke `http://backend:8080` lewat jaringan internal Docker — bebas masalah CORS, bebas masalah cross-site cookie (`*.sslip.io` / `*.traefik.me`), dan cukup pakai **1 domain frontend**!
   - `NEXT_PUBLIC_WS_BASE_URL` *(opsional)*: isi `https://api.owi.domainanda.com` jika Anda juga membuka domain `backend:8080` untuk live WebSocket.
   - `DISCORD_PUBLIC_BASE_URL`: sama dengan URL frontend, misal `https://owi.domainanda.com`.
   - `TRUST_PROXY_HEADERS=true`: aktifkan agar audit log & session mencatat IP asli pengunjung dari header Traefik.
   - `COOKIE_SECURE`: biarkan kosong (otomatis `true` di production untuk HTTPS). **Hanya** set `COOKIE_SECURE=false` sementara jika masih testing lewat `http://*.sslip.io` tanpa SSL.
   - `COOKIE_SAMESITE`: gunakan **`lax`** saat memakai `NEXT_PUBLIC_API_BASE_URL=same-origin` atau dua subdomain di root domain yang sama; gunakan **`none`** hanya jika frontend memanggil domain API terpisah yang cross-site melalui HTTPS.
3. Klik **Save**.

> **Penting tentang `NEXT_PUBLIC_API_BASE_URL`:** Variabel `NEXT_PUBLIC_*` di-bundle ke JavaScript Next.js pada saat **build Docker**. Jika Anda mengubah `NEXT_PUBLIC_API_BASE_URL` di tab Environment, jalankan **Deploy / Rebuild** agar image `frontend` terbangun ulang dengan URL baru.

### Langkah 3 — Atur Domain & TLS (Tab Domains di Dokploy)
Tambahkan dua domain HTTPS (Let's Encrypt aktif otomatis di Dokploy):

| Service Name | Container Port | HTTPS | Contoh Domain |
| --- | --- | --- | --- |
| `frontend` | `3000` | On (`letsencrypt`) | `owi.domainanda.com` |
| `backend` | `8080` | On (`letsencrypt`) | `api.owi.domainanda.com` |

> **WebSocket & Proxy:** Traefik bawaan Dokploy otomatis meneruskan header WebSocket (`Upgrade` & `Connection`) ke `backend` untuk endpoint live `/ws/v1/public/tournaments/{slug}` serta header `X-Forwarded-Proto: https` dan `X-Forwarded-For`.

### Langkah 4 — Klik Deploy
Klik **Deploy** di Dokploy dan pantau tab **Deployments / Logs**:
1. Image `backend` dan `frontend` akan dibangun.
2. `postgres` dan `redis` menyala hingga status `healthy`.
3. Service `migrate` menjalankan seluruh SQL migration (`000001`..`000009`) dan berhenti dengan exit code `0`.
4. `backend` menyala hingga `/ready` mengembalikan HTTP `200`.
5. `frontend` menyala hingga `/api/health` mengembalikan HTTP `200`.

---

## 3. Konfigurasi Integrasi Eksternal Sebelum Go-Live

1. **Discord Developer Portal → OAuth2 → Redirects** (jika `DISCORD_OAUTH_ENABLED=true`):
   - Tambahkan exact URL produksi:
     `https://api.owi.domainanda.com/api/v1/auth/discord/callback`
   - Klik **Save Changes**.
2. **Discord Developer Portal → Bot** (jika `DISCORD_BOT_ENABLED=true`):
   - Pastikan token bot dimasukkan di `DISCORD_BOT_TOKEN` dan bot sudah di-invite ke server dengan izin `Send Messages`, `Embed Links`, dan `applications.commands`.
3. **Midtrans Dashboard → Settings → Payment Notification URL** (jika `MIDTRANS_ENABLED=true`):
   - Atur Payment Notification URL ke:
     `https://api.owi.domainanda.com/api/v1/webhooks/midtrans`
   - Pastikan `MIDTRANS_SERVER_KEY`, `MIDTRANS_CLIENT_KEY`, dan `MIDTRANS_SIGNATURE_SECRET_KEY` menggunakan kredensial environment yang sesuai (`production` vs `sandbox`) dan **tidak pernah** dimasukkan ke variabel `NEXT_PUBLIC_*`.

---

## 4. Bootstrap Platform Admin Pertama

1. Buka `https://owi.domainanda.com/auth/login` dan daftarkan akun pemilik platform pertama (atau login lewat Discord OAuth2).
2. Di Dokploy, buka **Terminal** container `backend` (atau via SSH ke VPS) lalu jalankan **sekali saja**:
   ```bash
   /app/admin promote --email admin@domainanda.com --reason "Initial production owner"
   ```
   *(Perintah alias `/app/admin grant-platform-admin --email ... --reason "..."` juga didukung.)*

---

## 5. Verifikasi Pasca-Deploy (Smoke Test)

Dari mesin lokal atau VPS Linux:
```bash
chmod +x scripts/smoke-check.sh
./scripts/smoke-check.sh https://api.owi.domainanda.com https://owi.domainanda.com
```

Atau cek manual:
```bash
curl -fsS https://api.owi.domainanda.com/ready
curl -fsS https://api.owi.domainanda.com/api/v1/public/discord/status
curl -fsS https://owi.domainanda.com/api/health
```

---

## 6. Backup & Restore PostgreSQL

### Backup Manual / Terjadwal (Disarankan via Dokploy Schedules atau Cron)
> **Aturan Wajib:** Selalu buat dan verifikasi backup sebelum menerapkan migrasi skema besar.

```bash
# Menggunakan skrip helper (atau jalankan pg_dump langsung ke container postgres)
chmod +x scripts/backup-postgres.sh
./scripts/backup-postgres.sh compose.dokploy.yml ./backups
```

Atau dari dalam terminal Dokploy / SSH VPS:
```bash
docker exec -i <POSTGRES_CONTAINER_NAME> \
  pg_dump -U "${POSTGRES_USER:-uma_app}" -d "${POSTGRES_DB:-uma_tournament}" --format=custom --no-owner --no-privileges \
  > "backup_owi_$(date -u +%Y%m%d_%H%M%S).dump"
```

### Restore dari Backup
```bash
cat backup_owi_YYYYMMDD_HHMMSS.dump | docker exec -i <POSTGRES_CONTAINER_NAME> \
  pg_restore -U "${POSTGRES_USER:-uma_app}" -d "${POSTGRES_DB:-uma_tournament}" --clean --if-exists --no-owner --no-privileges
```

> **Peringatan:** Jangan pernah menjalankan `docker compose down -v` di server produksi karena akan menghapus persistent volume `postgres_data` dan `redis_data`.

---

## 7. Prosedur Rollback

Jika deployment baru bermasalah setelah rilis:
1. **Rollback kode/image (tanpa perubahan skema destruktif):**
   - Di Dokploy, redeploy commit/tag stabil sebelumnya (atau `git revert` di branch deploy lalu klik **Deploy**).
   - Verifikasi `/ready` pada `backend` dan `/api/health` pada `frontend`, lalu jalankan `./scripts/smoke-check.sh`.
2. **Rollback setelah migrasi skema (forward-only migrations):**
   - Karena migrasi SQL bersifat immutable/forward-only, hentikan `backend` dan `frontend`, restore backup PostgreSQL yang diambil tepat sebelum deploy (lihat Bagian 6), lalu redeploy commit sebelumnya.
3. **Verifikasi akhir:**
   - Pastikan status container sehat (`healthy`), login/session berfungsi, dan log `backend` bebas error 5xx.
