# ADR 0001: Menggunakan Modular Monolith

- **Status:** Accepted
- **Tanggal:** 2026-12-22

## Konteks
Uma Tournament Management Platform memiliki 18 domain yang saling terhubung erat (registrasi, draft, match/race, verifikasi, scoring, standings, advancement, audit).

## Keputusan
Menggunakan arsitektur **Modular Monolith** pada backend Go (`net/http`, `pgx`) dengan batas modul tegas dan bebas *circular dependency*.

## Konsekuensi
- **Positif:** Transaksi ACID sederhana di satu PostgreSQL, latency internal rendah, deployment & debugging lebih cepat.
- **Negatif:** Membutuhkan disiplin review batas modul agar tidak berubah menjadi *big ball of mud*.
