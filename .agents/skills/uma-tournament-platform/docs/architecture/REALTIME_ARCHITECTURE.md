# Realtime Architecture — Uma Tournament Management Platform

## Peran WebSocket
WebSocket digunakan untuk distribusi pembaruan live ke dashboard penyelenggara, pemain, penonton, dan OBS overlay. **WebSocket bukan authoritative data source**; REST API tetap digunakan untuk *initial load* dan *resynchronization*.

## Endpoint
- Terautentikasi (internal/player): `/ws/v1/tournaments/{tournamentId}`
- Publik read-only (spectator/overlay): `/ws/v1/public/tournaments/{slug}`

## Format Event Standar
```json
{
  "event_id": "evt_01J...",
  "type": "standings.updated",
  "tournament_id": "trn_01J...",
  "entity_id": "stg_01J...",
  "version": 14,
  "occurred_at": "2026-12-22T05:45:00Z",
  "payload": {}
}
```

## Daftar Event
- `draft.updated` — perubahan giliran atau pick draft.
- `match.status_changed` — perubahan status match.
- `race.status_changed` — perubahan status race.
- `result.verified` — hasil race resmi telah diverifikasi/dikoreksi.
- `standings.updated` — leaderboard terbaru tersedia.
- `announcement.published` — pengumuman baru dipublikasikan.
- `broadcast.updated` — perubahan konfigurasi overlay siaran.

## Penanganan Duplikat, Out-of-Order & Reconnect
1. Client menyimpan `last_version` per stream/entitas.
2. Event dengan `event_id` duplikat atau `version <= last_version` diabaikan.
3. Jika `version > last_version + 1` (gap) atau setelah koneksi terputus (*reconnect*), client wajib memanggil REST API untuk *resync*.

## OBS Overlay Security
Channel publik overlay hanya mengirimkan field publik (judul turnamen, stage, match, race, nama peserta/tim publik, standings resmi, pengumuman publik). Dilarang menyertakan data internal, kontak pribadi, atau bukti pembayaran.
