# Backup & Restore Policy

- **Backup:** Eksekusi `pg_dump` terjadwal ke penyimpanan off-site (`STATUS: REQUIRES PRODUCT DECISION` untuk jadwal dan lama retensi).
- **Pre-migration Backup:** Wajib dilakukan sebelum migrasi skema mayor di produksi.
- **Restore Test:** Lakukan uji restore berkala ke database staging terisolasi untuk memastikan file backup valid dan dapat dibaca.
