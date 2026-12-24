# Result Verification & Correction Domain

## Alur Input & Verifikasi
1. `Race Operator` menginput placement, peserta, dan bukti hasil → submit (`result: submitted`, `verification: pending`).
2. `Result Verifier` memeriksa hasil dan bukti → `approve` atau `reject` (alasan wajib saat menolak).
3. **Separation of Duties:** Secara default, sistem menolak verifikasi apabila `verifier_id == submitted_by`.
4. Hanya hasil berstatus `verified` yang diteruskan ke Scoring Engine dan memengaruhi official standings.

## Alur Koreksi Hasil Verified
Jika ditemukan kesalahan pada hasil yang sudah diverifikasi:
1. Wajib memiliki permission khusus (`result:correct`).
2. Wajib mengisi *correction reason*.
3. Sistem membuat versi hasil baru (`version + 1`); versi lama ditandai `superseded` dan **tidak boleh dihapus**.
4. Audit trail mencatat sebelum/sesudah, aktor, alasan, dan waktu UTC.
5. Memicu recalculation scoring & standings secara idempotent.
6. Sistem memeriksa dampak terhadap `advancement` yang sudah terjadi dan menandai peringatan untuk ditinjau admin.
