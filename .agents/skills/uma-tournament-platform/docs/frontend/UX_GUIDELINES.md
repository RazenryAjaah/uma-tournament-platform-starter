# UX Guidelines

Setiap halaman operasional wajib menangani **8 state berikut**:
1. **Loading** (skeleton/spinner non-blocking).
2. **Empty** (penjelasan ringkas + CTA relevan).
3. **Error** (pesan jelas + opsi retry/request ID).
4. **Success** (konfirmasi toast/inline).
5. **Validation** (pesan spesifik per field dari backend/client).
6. **Forbidden** (tampilan akses ditolak untuk role tanpa izin).
7. **Responsive** (layout adaptif mobile sampai desktop).
8. **Accessibility** (label form, kontras memadai, navigasi keyboard).
