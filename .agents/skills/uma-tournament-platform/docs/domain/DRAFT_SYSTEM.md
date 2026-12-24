# Draft System Domain

- Mendukung dua mode per turnamen:
  1. `organizer_draft`: penyelenggara menetapkan pilihan/assign berdasarkan aturan turnamen.
  2. `player_draft`: pemain/kapten melakukan pick secara bergiliran dalam `draft_sessions`.
- Setiap aksi pick tercatat sebagai baris baru di `draft_picks` dengan urutan giliran, aktor, dan timestamp UTC.
- Seluruh perubahan draft disiarkan via WebSocket (`draft.updated`).
- Durasi timer otomatis per giliran: `STATUS: REQUIRES PRODUCT DECISION`.
