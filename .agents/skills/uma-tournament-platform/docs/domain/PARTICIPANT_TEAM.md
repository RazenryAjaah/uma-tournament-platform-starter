# Participant & Team Domain

- Mendukung mode `individual` dan `team`.
- `participants` dibuat dari `registrations` yang telah berstatus `confirmed`.
- Pada mode `team`, anggota tim dicatat pada `team_members` dengan peran kapten/anggota.
- Roster tim dikunci (`locked`) ketika kompetisi memasuki status `in_progress`. Perubahan roster pasca-lock membutuhkan elevated permission dan audit reason.
