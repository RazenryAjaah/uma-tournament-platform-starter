# Product Requirements — Uma Tournament Management Platform

## 1. Kebutuhan Fungsional Utama (Approved Baseline)
- **Competition Modes:** Mendukung mode `individual` dan `team` dalam sistem kompetisi dan scoring.
- **Draft Modes:** Mendukung `organizer_draft` dan `player_draft` yang dapat dipilih per turnamen.
- **Competition Formats:** Target format meliputi Single Elimination, Double Elimination, Round Robin, Swiss, dan Points/League System. Fitur tidak boleh diklaim tersedia sebelum diimplementasikan dan diuji.
- **Registration & Payment:** Mendukung registrasi gratis dan berbayar. Baseline MVP berbayar: Player registrasi → upload bukti pembayaran → Finance verifikasi (approve/reject) → status registrasi diperbarui.
- **Match & Race:** Satu Match dapat memiliki satu atau beberapa Race (`1..N`).
- **Result Entry & Verification:** Input manual oleh Race Operator (placement, peserta, bukti hasil, submit). Hanya hasil `verified` yang memengaruhi official standings. Pemisahan tugas wajib antara operator dan verifier (no self-verification secara default).
- **Result Correction:** Memerlukan permission khusus, *mandatory correction reason*, versi hasil baru (tanpa menghapus riwayat), audit trail, recalculation, dan pemeriksaan dampak advancement.
- **Scoring & Tie-break:** Configurable, versioned, deterministic, idempotent. Dikunci saat kompetisi dimulai. Team scoring default `all_members`, mendukung `top_n`. Tie-break terurut dan deterministik; jika masih seri ditandai `unresolved` untuk penyelesaian manual berotorisasi.
- **Realtime & Broadcast:** WebSocket untuk update live (draft, match, race, hasil, standings, pengumuman, broadcast) dan browser-based OBS overlay read-only.

## 2. Kebutuhan Non-Fungsional
- **Authoritative Data:** PostgreSQL sebagai sumber data utama; semua timestamp UTC.
- **Security:** RBAC berbasis resource scope (`platform`, `organization`, `tournament`), isolasi tenant, audit log *append-only*.
- **Reliability:** Transaksi atomik pada operasi kritis dan idempotency pada kalkulasi skor.
- **Maintainability:** Modular Monolith, OpenAPI, TypeScript strict, shared design system.
