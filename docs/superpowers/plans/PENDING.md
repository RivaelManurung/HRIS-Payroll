# Pekerjaan yang masih tertunda

Terakhir diperbarui: 2026-11-27. Sumber kebenaran untuk apa yang belum selesai; hapus butir yang sudah selesai.

## Butuh keputusan atau bahan dari pemilik produk

| # | Item | Yang dibutuhkan |
|---|------|-----------------|
| 1 | Periode November 2026 di `payroll_db` rusak (snapshot karyawan tiga kali lipat: 42 baris, bruto Rp 612 juta, seharusnya 14 baris dan Rp 204 juta) | Izin memperbaiki. Usul: buat periode baru lalu hitung ulang (bug penyebabnya sudah diperbaiki dan dijaga tes). Setelah itu jalankan ulang migrasi 040 (indeks unik snapshot) di `payroll_db`. |
| 2 | Migrasi 046 (modul pinjaman fase 1) belum diterapkan ke `payroll_db` | Izin menerapkan setelah `pg_dump`. Sudah diterapkan ke `payroll_test` saja. Tanpa itu halaman pinjaman baru memanggil endpoint yang belum cocok dengan skema dev. |
| 3 | Bukti potong PPh 21 (1721-A1 / BPA1) | Contoh formulir atau rujukan format resmi yang dipakai. Jangan menebak kolom. |

## Fitur belum dibuat

0. **Modul pinjaman fase 2-4** (spesifikasi `specs/2026-11-28-loan-module-design.md`): potongan payroll dengan tunggakan dan batas 50% bruto (user sudah setuju), denda opsional, pengajuan dari portal + approval, pelunasan dipercepat, tunda cicilan, offboarding, waiver/write-off. Fase 1 selesai kode dan tes.

1. **Pembangun laporan kustom**: pilih kolom dan filter, simpan sebagai templat per klien, unggah dan versi laporan per halaman. Gaya laporan korporat, siap produksi. Pakai pola templat dokumen yang sudah ada (versi append-only, merge field).
2. **Pengaturan notifikasi**: kanal (dalam aplikasi, email, WhatsApp), siapa menerima notifikasi apa, dan jadwal pengingat (kontrak berakhir, batas bayar BPJS, dan sebagainya).
3. **Ekspor PDF untuk laporan tabel** (XLSX dan CSV sudah ada).
4. **Pengaturan keamanan lanjutan**: masa berlaku sesi (kini tetap 24 jam), kunci akun setelah gagal login berulang (rate limit login sudah ada, kunci akun belum), wajib ganti sandi sementara pada login pertama.

## Perlu dirapikan

- `TestTemplatePreview` gagal (versi templat tidak dikenal mengembalikan 200, seharusnya 404). Handler dan tes tidak berubah sejak baseline.
- Guard overflow int64 pada bunga FLAT (`principal*rateBps*tenor`) dan `BuildSchedule` dengan `Method` tak dikenal jatuh ke NONE: handler memvalidasi lewat `Valid()`, tapi fungsinya belum menolak sendiri.

- Kartu pada grid peran (`/admin/roles`) tinggi tidak seragam; beri `items-start`.
- Layar baru belum pernah dilihat di browser: penilaian KPI, form tahap pipeline, form templat KPI, ganti sandi, reset sandi, unggah lampiran cuti. Periksa di 375px dan 1440px, terang dan gelap.
- Seeder `backend/seeds/demo_all.py` masih menghitung ulang beberapa bagian (absensi, lembur, manpower) di setiap jalan; aman tetapi hitungan "created" menyesatkan.
- Templat KPI belum bisa diedit atau dinonaktifkan (hanya dibuat).
- Pipeline: dialog "Tambah tahap" belum memberi tahu bahwa kode tahap tidak bisa diubah setelah dibuat.

## Catatan teknis yang perlu diingat

- Hasil KPI final bersifat append-only (trigger). Pembersihan data uji memakai `session_replication_role = replica` dalam transaksi.
- Tindakan disiplin dihitung dalam KPI bila belum dicabut dan masa berlakunya beririsan dengan tahun siklus (siklus belum punya tanggal sendiri).
- Skala nilai KPI tidak dapat diubah selagi ada siklus pada tahap kalibrasi.
- `DEMO_PASSWORD_LOGIN=true` hanya untuk demo lokal; produksi wajib `APP_ENV=production` dan `JWT_SECRET` minimal 32 karakter.
- Token yang terbit di detik yang sama dengan penggantian sandi masih diterima (jendela kurang dari satu detik).
