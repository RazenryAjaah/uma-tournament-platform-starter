# Registration Domain

- Mendukung tipe `free` dan `paid` per turnamen.
- Untuk registrasi `free`: pendaftaran yang lolos validasi kuota langsung berstatus `confirmed`.
- Untuk registrasi `paid` (MVP): Player mendaftar (`awaiting_payment`) → upload bukti transfer (`proof_submitted`) → Finance meninjau (`under_review`) → `approved` (registrasi `confirmed`) atau `rejected` (dengan alasan wajib).
- Integrasi payment gateway otomatis berstatus `STATUS: PROPOSED` untuk fase pasca-MVP.
- Pendaftaran wajib memeriksa duplikasi user/tim dan batas kuota dalam transaksi DB.
