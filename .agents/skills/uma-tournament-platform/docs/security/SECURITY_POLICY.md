# Security Policy — Uma Tournament Management Platform

- **Authentication & Password Hashing:** Password wajib di-hash dengan algoritma modern (`Argon2id` — `STATUS: PROPOSED`).
- **Session Management:** Cookie `HttpOnly`, `Secure`, `SameSite` atau mekanisme sesi tervalidasi server (`STATUS: REQUIRES PRODUCT DECISION` antara server session vs JWT+refresh).
- **Authorization:** Backend wajib memverifikasi RBAC + resource scope (`platform`, `organization`, `tournament`) di setiap protected endpoint. Frontend hiding bukan kontrol keamanan.
- **Tenant Isolation:** Setiap query data terikat eksplisit ke `organization_id` / `tournament_id`.
- **Web Protection:** Rate limiting (auth, upload, mutation), CSRF protection (bila cookie-based), XSS escaping, dan parameterized SQL (`pgx`).
- **File Upload:** Validasi MIME type, ekstensi, batas ukuran, rename acak, dan simpan di luar public web root.
- **Secrets Management:** Hanya via environment variables; dilarang commit secrets ke Git.
