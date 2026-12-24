# Audit Policy

Setiap aksi sensitif (perubahan role, konfigurasi turnamen, verifikasi/penolakan pembayaran, perubahan roster pasca-lock, submit/verifikasi/koreksi hasil, perubahan scoring rule, manual tie resolution, advancement override) wajib mencatat log *append-only* di `audit_logs`:
- `actor_id`, `organization_id`, `tournament_id`
- `action`, `entity_type`, `entity_id`
- `before_json`, `after_json`
- `reason` (wajib untuk rejection, koreksi, dan perubahan pasca-lock)
- `ip_address` / `request_id`
- `created_at` (UTC)
