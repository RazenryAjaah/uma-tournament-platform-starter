# Database Design — Uma Tournament Management Platform

- **Engine:** PostgreSQL (*authoritative source of truth*).
- **Isolasi Tenant:** Mayoritas tabel operasional menyertakan `organization_id` dan/atau `tournament_id` dengan index gabungan.
- **Timestamp:** Seluruh kolom waktu menggunakan `TIMESTAMPTZ` dalam UTC.
- **Primary Key:** `STATUS: PROPOSED` — gunakan UUIDv7 atau BIGINT identity secara konsisten.
- **Integrity:** Foreign key eksplisit, unique constraints untuk idempotency, check constraints untuk nilai numerik/enum kritis.
- **Versioning:** `race_results`, `scoring_rule_versions`, dan `audit_logs` bersifat *append-only* (tidak pernah dihapus).
- **Transactions:** Wajib pada approval pembayaran, submit/verifikasi/koreksi hasil, dan recalculation skor.
