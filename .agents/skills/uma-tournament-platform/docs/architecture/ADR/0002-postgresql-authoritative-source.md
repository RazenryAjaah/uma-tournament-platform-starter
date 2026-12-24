# ADR 0002: PostgreSQL sebagai Authoritative Source of Truth

- **Status:** Accepted
- **Tanggal:** 2026-12-22

## Konteks
Platform membutuhkan jaminan integritas transaksi untuk pembayaran, verifikasi hasil, kalkulasi skor deterministik, dan jejak audit.

## Keputusan
PostgreSQL ditetapkan sebagai satu-satunya *authoritative source of truth*. Redis (bila diaktifkan) hanya digunakan sebagai cache/pub-sub sementara, dan WebSocket hanya sebagai kanal distribusi event.

## Konsekuensi
- **Positif:** Pemulihan data andal, konsistensi tinggi melalui constraint dan transaksi.
- **Negatif:** Query analitik berat di masa depan mungkin memerlukan read-replica atau materialized view.
