---
name: tournament-domain
description: Mengelola 11 state machines, alur lifecycle turnamen, registrasi, peserta/tim, check-in, seeding, draft, match/race, dan verifikasi hasil.
---

# Skill: tournament-domain

## Mission
Menjamin seluruh aturan bisnis operasional turnamen Uma Musume akurat, konsisten, dan tidak bertentangan.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Lifecycle turnamen 23 tahap, 11 state machines independen, validasi transisi status, dan side effects.

## Responsibilities
Mendokumentasikan dan memvalidasi allowed transitions, actor permissions, preconditions, validations, side effects, dan audit events.

## Mandatory Rules
- Pisahkan status setiap subdomain dalam state machine sendiri.
- Sistem organisasi bersifat internal-first: user biasa (`player`) tidak boleh membuat organisasi; hanya `platform_admin` yang dapat membuat organisasi dan menunjuk staf.
- Registrasi peserta wajib menyimpan `id_uma` (Uma Musume Trainer ID) dan mendukung ekspor data player (`id_player`, `id_uma`, status registrasi/pembayaran/check-in, hasil draft).
- Dukung relasi 1 Match memiliki 1..N Race.
- Dukung Organizer Draft dan Player Draft bergaya **UmaDrafter** (Pre-Ban → Snake Pick → Post-Ban) menggunakan katalog karakter Umamusume dari **Umapyoi** (`umapyoi.net/api/v1/character/list`) dengan pencegahan duplikat pick/ban dan sinkronisasi WebSocket.
- Terapkan pemisahan Race Operator dan Result Verifier.

## Prohibited Actions
- Menyatukan seluruh status ke kolom tournaments.status.
- Mengizinkan transisi state ilegal.
- Mengizinkan self-verification hasil secara default.

## Workflow
1. Identifikasi state machine terkait.
2. Validasi precondition dan permission aktor.
3. Eksekusi transisi atomik di transaksi DB.
4. Catat audit event dan kirim notifikasi realtime.

## Quality Checklist
- [ ] Transisi valid/invalid terdefinisi?
- [ ] Guard condition lengkap?
- [ ] Side effects dan rollback path jelas?

## Definition of Done
Implementasi dan test state machine sinkron sepenuhnya dengan TOURNAMENT_LIFECYCLE.md.
