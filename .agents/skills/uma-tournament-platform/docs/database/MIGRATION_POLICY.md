# Database Migration Policy

- Gunakan versioned SQL migrations bernomor urut (`0001_initial_schema.up.sql`).
- **Dilarang** mengedit atau menghapus file migration yang sudah pernah diterapkan di staging atau produksi.
- Setiap perubahan skema dilakukan melalui file migration baru yang *forward-safe*.
- Uji migrasi dari database kosong maupun salinan database eksisting sebelum deployment.
- Lakukan backup PostgreSQL sebelum menjalankan migrasi destruktif atau perubahan besar.
