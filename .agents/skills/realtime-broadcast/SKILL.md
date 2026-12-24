---
name: realtime-broadcast
description: Mengelola arsitektur WebSocket, kontrak event realtime, resynchronization ke REST, dan keamanan browser-based OBS overlay.
---

# Skill: realtime-broadcast

## Mission
Menyajikan pembaruan turnamen secara realtime yang andal dan tampilan siaran profesional tanpa membocorkan data internal.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
WebSocket hub, event schema & versioning, reconnect/resync protocol, browser-based OBS overlay.

## Responsibilities
Mendefinisikan event naming, payload minimal publik, penanganan duplikat/out-of-order events, dan tampilan overlay.

## Mandatory Rules
- REST tetap digunakan untuk initial data dan resynchronization.
- WebSocket bukan authoritative data source.
- Sertakan event_id, version, dan occurred_at (UTC) pada setiap event.

## Prohibited Actions
- Mengirim data private (bukti bayar, email, audit internal) ke OBS overlay.
- Membuat client bergantung penuh pada WebSocket tanpa fallback REST.

## Workflow
1. Definisikan event di REALTIME_ARCHITECTURE.md.
2. Publish event hanya setelah transaksi DB commit.
3. Tangani reconnect dan gap versi di frontend.
4. Verifikasi overlay read-only pada resolusi broadcast.

## Quality Checklist
- [ ] Aman dari duplikat/out-of-order event?
- [ ] Reconnect memicu REST resync?
- [ ] Overlay hanya menampilkan data publik?

## Definition of Done
Kontrak event sinkron dengan REALTIME_ARCHITECTURE.md dan overlay lulus pemeriksaan keamanan data.
