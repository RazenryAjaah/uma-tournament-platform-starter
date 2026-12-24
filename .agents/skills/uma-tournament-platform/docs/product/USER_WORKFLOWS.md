# User Workflows — Uma Tournament Management Platform

## 1. Setup & Publikasi Turnamen
Organization Admin / Tournament Admin membuat turnamen → memilih mode (`individual`/`team`), draft mode (`organizer_draft`/`player_draft`), format kompetisi, dan scoring rules → publikasi turnamen → buka registrasi.

## 2. Registrasi & Pembayaran Berbayar (MVP)
Player mendaftar → status registrasi `awaiting_payment` → Player mengunggah bukti pembayaran → Finance meninjau → `approved` (registrasi `confirmed`) atau `rejected` (dengan alasan, Player dapat mengunggah ulang).

## 3. Check-in, Seeding & Draft
Organizer membuka check-in → peserta melakukan check-in → seeding ditetapkan → sesi draft dibuka (`organizer_draft` atau `player_draft`) → pick tersimpan dan disiarkan via WebSocket.

## 4. Operasional Match, Race & Verifikasi Hasil
Race Operator memulai race → memasukkan hasil (placement, peserta, bukti) → submit hasil → Result Verifier memeriksa bukti → `approve` (memicu Scoring Engine → Standings → Advancement) atau `reject` dengan alasan wajib.

## 5. Koreksi Hasil Verified
Pengguna berizin khusus mengajukan koreksi dengan *mandatory reason* → sistem membuat versi hasil baru tanpa menghapus versi lama → audit trail tercatat → Scoring Engine menghitung ulang secara idempotent → sistem memeriksa dampak pada advancement.

## 6. Broadcast & Spectator
Spectator mengakses halaman publik `/t/[slug]`; operator siaran memuat `/overlay/[slug]` di OBS Browser Source yang hanya menampilkan data publik secara realtime.
