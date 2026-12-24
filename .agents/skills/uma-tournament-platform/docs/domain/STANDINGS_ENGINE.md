# Standings Engine Domain

- Menghitung peringkat dari `score_entries` aktif untuk mode `individual` maupun `team`.
- Menerapkan `tie_break_rules` secara berurutan dan deterministik.
- Jika setelah seluruh aturan tie-break diterapkan masih terdapat seri, baris tersebut ditandai `unresolved` dan **membutuhkan manual tie resolution** oleh pengguna berwenang dengan mandatory reason dan audit log.
