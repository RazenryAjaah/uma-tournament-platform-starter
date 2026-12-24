# Monitoring & Logging

- **Logging:** Structured JSON logs dengan `timestamp` (UTC), `level`, `request_id`, `module`, dan `error_code` (tanpa mencatat password/secret/token).
- **Liveness Probe:** `GET /healthz` — memastikan proses HTTP hidup.
- **Readiness Probe:** `GET /readyz` — memeriksa koneksi aktif ke PostgreSQL.
