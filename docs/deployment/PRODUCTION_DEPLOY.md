# OWI — Production Deployment Guide (Docker Compose & Dokploy)

Panduan resmi untuk men-deploy **OWI — Portal Pendaftaran Turnamen Uma Musume** ke VPS/server produksi menggunakan **Dokploy** atau **Docker Compose** di balik TLS Reverse Proxy (Traefik / Caddy / Nginx).

---

## 1. Arsitektur Produksi (`compose.prod.yml`)

- **`postgres`** (`postgres:17-alpine`): Sumber data otoritatif; **tidak membuka port ke publik** (hanya jaringan internal Docker).
- **`redis`** (`redis:7-alpine`): Cache/koordinasi dengan autentikasi password wajib (`REDIS_PASSWORD`); **tidak membuka port ke publik**.
- **`migrate`** (one-shot): Menjalankan `/app/migrate up` otomatis sebelum container `backend` mulai berjalan.
- **`backend`** (Go API + Lightweight Disgo Bot): Port internal `8080`, health check di `/health` & `/ready`.
- **`frontend`** (Next.js App Router): Port internal `3000`, health check di `/api/health`.

---

## 2. Routing Domain & TLS (Dokploy / Traefik)

Siapkan dua subdomain HTTPS (TLS aktif otomatis via Let's Encrypt di Dokploy):

| Service | Container Port | Contoh Domain |
| --- | --- | --- |
| `frontend` | `3000` | `https://owi.domainanda.com` |
| `backend` | `8080` | `https://api.owi.domainanda.com` |

> **Penting:** Pastikan reverse proxy meneruskan header WebSocket (`Upgrade` & `Connection`) untuk `backend` (`/ws/tournaments/*`) serta `X-Forwarded-Proto: https`.

---

## 3. Environment Variables Produksi Wajib

Salin dan isi variabel berikut di **Dokploy → Environment** (jangan pernah commit `.env` ke Git!):

```env
APP_ENV=production
LOG_LEVEL=info

# Database & Redis (gunakan password acak 32+ karakter, URL-safe alfanumerik)
POSTGRES_DB=uma_tournament
POSTGRES_USER=uma_app
POSTGRES_PASSWORD=<RANDOM_32_CHAR_PASSWORD>
REDIS_PASSWORD=<RANDOM_32_CHAR_REDIS_PASSWORD>

# Domain HTTPS (wajib HTTPS di produksi karena cookie sesi Secure=true)
CORS_ALLOWED_ORIGINS=https://owi.domainanda.com
NEXT_PUBLIC_API_BASE_URL=https://api.owi.domainanda.com

# Midtrans Payment Gateway (opsional untuk turnamen berbayar otomatis)
MIDTRANS_ENABLED=true
MIDTRANS_ENV=production
MIDTRANS_SERVER_KEY=<MIDTRANS_PROD_SERVER_KEY>
MIDTRANS_CLIENT_KEY=<MIDTRANS_PROD_CLIENT_KEY>
MIDTRANS_SIGNATURE_SECRET_KEY=<MIDTRANS_PROD_SIGNATURE_SECRET>
MIDTRANS_FINISH_URL=https://owi.domainanda.com/app

# OWI Discord Bot & Top Bar Server Link
DISCORD_BOT_ENABLED=true
DISCORD_BOT_TOKEN=<DISCORD_BOT_TOKEN>
DISCORD_DEFAULT_CHANNEL_ID=
DISCORD_GUILD_ID=<OPTIONAL_SERVER_ID>
DISCORD_PUBLIC_BASE_URL=https://owi.domainanda.com
DISCORD_SERVER_INVITE_URL=https://discord.gg/<INVITE_CODE_ANDA>
DISCORD_SERVER_NAME=OWI Discord

# Discord OAuth2 (Login & Foto Profil Discord)
DISCORD_OAUTH_ENABLED=true
DISCORD_OAUTH_CLIENT_ID=<DISCORD_APP_CLIENT_ID>
DISCORD_OAUTH_CLIENT_SECRET=<DISCORD_APP_CLIENT_SECRET>
DISCORD_OAUTH_REDIRECT_URL=https://api.owi.domainanda.com/api/v1/auth/discord/callback
DISCORD_OAUTH_FRONTEND_URL=https://owi.domainanda.com
```

---

## 4. Konfigurasi Eksternal Sebelum Go-Live

1. **Discord Developer Portal → OAuth2 → Redirects**:
   - Tambahkan exact URL produksi: `https://api.owi.domainanda.com/api/v1/auth/discord/callback`
   - Klik **Save Changes**.
2. **Midtrans Dashboard → Settings → Payment Notification URL**:
   - Atur Webhook URL ke: `https://api.owi.domainanda.com/api/v1/webhooks/midtrans`
3. **Bootstrap Platform Admin Pertama**:
   Setelah container berjalan sehat, jalankan sekali saja untuk akun admin pertama:
   ```bash
   docker compose -f compose.prod.yml exec backend /app/admin grant-platform-admin --email admin@domainanda.com --reason "Initial production owner"
   ```

---

## 5. Deploy & Verifikasi

```bash
# Validasi konfigurasi compose produksi
docker compose -f compose.prod.yml config

# Build & jalankan stack produksi (migrasi berjalan otomatis!)
docker compose -f compose.prod.yml up -d --build --wait

# Cek status seluruh container
docker compose -f compose.prod.yml ps

# Verifikasi kesiapan API, DB, Redis, dan Discord Bot
curl -fsS https://api.owi.domainanda.com/ready
curl -fsS https://api.owi.domainanda.com/api/v1/public/discord/status
curl -fsS https://owi.domainanda.com/api/health
```

---

## 6. Backup & Restore PostgreSQL

### Backup Harian (Disarankan via Cron / Dokploy Scheduled Backup)
```bash
docker compose -f compose.prod.yml exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-uma_app}" -d "${POSTGRES_DB:-uma_tournament}" --format=custom \
  > "backup_owi_$(date +%Y%m%d_%H%M%S).dump"
```

### Restore dari Backup
```bash
cat backup_owi_YYYYMMDD_HHMMSS.dump | docker compose -f compose.prod.yml exec -T postgres \
  pg_restore -U "${POSTGRES_USER:-uma_app}" -d "${POSTGRES_DB:-uma_tournament}" --clean --if-exists
```

> **Peringatan:** Jangan pernah menjalankan `docker compose down -v` di server produksi karena akan menghapus volume `postgres_data`.
