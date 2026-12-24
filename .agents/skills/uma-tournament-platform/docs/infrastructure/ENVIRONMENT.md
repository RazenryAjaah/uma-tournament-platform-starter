# Environment Variables

Seluruh konfigurasi sensitif dikelola via environment variables (didokumentasikan tanpa nilai asli di `.env.example`):
- `APP_ENV`, `APP_PORT`, `LOG_LEVEL`
- `DATABASE_URL` (PostgreSQL connection string)
- `REDIS_URL` (opsional)
- `SESSION_SECRET` / `AUTH_KEY`
- `UPLOAD_STORAGE_PATH` / `OBJECT_STORAGE_*`
- `NEXT_PUBLIC_API_BASE_URL`, `NEXT_PUBLIC_WS_BASE_URL`
- `CORS_ALLOWED_ORIGINS`
