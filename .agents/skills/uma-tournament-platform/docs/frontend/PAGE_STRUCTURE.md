# Page Structure (Next.js App Router)

- `/` — Landing / daftar turnamen publik.
- `/t/[slug]` — Halaman publik turnamen (overview, bracket, jadwal, standings, pengumuman).
- `/overlay/[slug]` — Browser-based OBS overlay (read-only, tanpa chrome admin).
- `/app/*` — Area Player (registrasi saya, status bayar, check-in, draft, jadwal).
- `/org/[orgId]/dashboard` — Ringkasan operasional organisasi.
- `/org/[orgId]/tournaments/[id]/*` — Panel operasional turnamen (config, registrations, finance, participants, teams, check-in, seeding, draft, stages, matches, races, verification, scoring, standings, broadcast, audit).
