# API Architecture — Uma Tournament Management Platform

## Konvensi REST API
- Base path: `/api/v1`
- Format payload: `application/json` (kecuali upload bukti bayar/hasil menggunakan `multipart/form-data`).
- Dokumentasi kontrak: OpenAPI 3.1 (`openapi.yaml`).
- Timestamp: ISO-8601 UTC (contoh: `2026-12-22T05:45:00Z`).
- Identifier: Konsisten per skema database (`STATUS: PROPOSED` — UUIDv7).

## Pola Endpoint Utama
- `/api/v1/auth/*` — login, logout, session info.
- `/api/v1/organizations/{orgId}/*` — manajemen organisasi & anggota.
- `/api/v1/tournaments/{tournamentId}/*` — konfigurasi, registrasi, tim, check-in, seeding, draft, stages, matches, races.
- `/api/v1/races/{raceId}/results` — submit hasil (Race Operator).
- `/api/v1/results/{resultId}/verify` — approve/reject hasil (Result Verifier).
- `/api/v1/results/{resultId}/correct` — koreksi hasil terverifikasi (permission khusus + alasan wajib).
- `/api/v1/tournaments/{tournamentId}/standings` — leaderboard & status tie-break.
- `/api/v1/public/tournaments/{slug}/*` — read-only untuk Spectator & OBS Overlay.
- `/healthz` & `/readyz` — liveness dan readiness probe.

## Format Error Standar
```json
{
  "error": {
    "code": "RESULT_SELF_VERIFICATION_FORBIDDEN",
    "message": "Operator tidak diperbolehkan memverifikasi hasil yang disubmit sendiri.",
    "details": {},
    "request_id": "req_01J..."
  }
}
```

## Idempotency
Operasi mutasi kritis (approval pembayaran, submit hasil, recalculate scoring) wajib mendukung header `Idempotency-Key` atau constraint unik di level database.
