# Modul Pinjaman Karyawan — Desain

Tanggal: 2026-11-28 · Status: menunggu persetujuan user (setelah builder check) · Referensi: modul kredit CBSV2
(`~/Documents/DKn/CBSV2/dots-cbs-backend/internal/loan/domain`: `schedule.go`, `penalty.go`,
`repayment_order.go`, `payoff.go`, `reschedule.go`, `batch_employer.go`).

## 1. Tujuan dan alasan

Modul sekarang hanya: pokok, tenor, cicilan sama besar, status cicilan `scheduled|deducted|cancelled`.
Tidak ada bunga, denda, tunggakan, pelunasan dipercepat, tunda cicilan, riwayat pembayaran, atau pengajuan
dari portal. Halaman detail hanya tabel jadwal. Tujuannya: pinjaman karyawan yang lengkap dan bisa
dipertanggungjawabkan secara keuangan, dibayar lewat potong gaji.

Sukses = (a) kebijakan bunga/denda perusahaan bisa diatur tanpa ubah kode, (b) setiap rupiah tercatat
sebagai riwayat yang tidak bisa diubah, (c) kasus "gaji tidak cukup", "lunas dipercepat", "tunda", dan
"karyawan keluar" punya perilaku yang jelas, (d) halaman detail menjawab "berapa sisa, kapan jatuh tempo,
apa yang menunggak".

## 2. Bukan tujuan

- Bukan pinjaman dari bank/pihak ketiga, bukan koperasi simpan pinjam penuh, tidak ada jurnal akuntansi
  (GL) — hanya subledger pinjaman dan integrasi potongan payroll.
- Tidak ada akad syariah (murabahah/ta'zir), sindikasi, jaminan, kolektibilitas bank (PAR/CKPN), EIR.
- Tidak ada pencairan ke rekening bank; pencairan dicatat sebagai status, pembayaran dilakukan di luar sistem.
- Anti-tujuan: denda yang diam-diam dihitung karena default; potongan yang membuat gaji bersih negatif.

## 3. Keputusan user (dikonfirmasi)

- Bunga dan denda **bisa diatur per jenis pinjaman**; bawaan **bunga 0 dan denda mati**.

## 4. Keputusan saya (Ruling — user boleh membantah)

Format: Ruling: keputusan — alasan — biaya bila salah.

1. Ruling: jenis pinjaman = tabel `loan_products` per perusahaan — kebijakan beda per jenis (kasbon, pinjaman
   darurat, motor) — bila salah, tinggal satu jenis saja yang dipakai.
2. Ruling: metode bunga hanya `NONE`, `FLAT`, `ANNUITY` — cukup untuk kasus karyawan; `DECLINING_BALANCE`
   ditunda — bila salah, tambah metode di satu fungsi jadwal.
3. Ruling: saldo dan tunggakan **diturunkan dari riwayat**, tidak disimpan sebagai kolom (pola CBS `arrears.go`)
   — mencegah angka tersimpan beda dengan fakta — biaya: query sedikit lebih berat; cache boleh nanti.
4. Ruling: urutan alokasi pembayaran: **bunga, pokok, denda**, paling lama dulu (CBS `repayment_order.go`)
   — bila salah, ubah satu daftar.
5. Ruling: denda dihitung **hanya saat dibayar** (basis kas, CBS `penalty.go`), tidak dijurnal tiap malam
   — bila salah, tidak ada dampak buku karena tidak ada GL.
6. Ruling: batas total potongan utang per gaji = **50% upah** sebagai pengaturan perusahaan, bawaan 50%
   — setahu saya PP 36/2021 Pasal 65 membatasi itu; **user harus memastikan** — bila salah, ubah angka di pengaturan.
7. Ruling: uang bulan ini yang tidak cukup untuk dipotong menjadi **tunggakan** yang ditagih di bulan berikutnya
   bersama cicilan baru, tetap dalam batas 50%; jadwal tidak otomatis diperpanjang — bila salah, pilih "geser tenor".
8. Ruling: tunda cicilan **maksimal N bulan per pinjaman** (pengaturan, bawaan 3), butuh approval, jadwal
   bergeser, bunga flat/anuitas **tidak bertambah** selama tunda kecuali jenis pinjaman bilang lain — bila salah, ubah per jenis.
9. Ruling: pelunasan dipercepat = sisa pokok + bunga berjalan (+ denda terutang); diskon bunga/denda hanya
   lewat approval dan dibatasi persen per jenis — mengikuti CBS `payoff.go`.

## 5. Perilaku

### 5.1 Jenis pinjaman (`loan_products`)
Nama, aktif, plafon sebagai kelipatan gaji pokok (0 = tak terbatas), plafon nominal, tenor maksimal,
masa kerja minimal (bulan), metode bunga, bunga per tahun (persen, 0 bila `NONE`), denda hidup/mati,
jenis denda `RATE_PER_DAY` atau `FLAT_PER_MONTH`, nilai denda, masa tenggang (hari), batas total denda
(persen dari pokok, 0 = tanpa batas), tunda maksimal (bulan), diskon pelunasan maksimal (persen).
Tidak ada hard delete; nonaktifkan.

### 5.2 Siklus pinjaman
`diajukan → disetujui → aktif → lunas | ditutup | ditolak/dibatalkan`.
Pengajuan dari portal karyawan atau dibuat HR. Memakai mekanisme approval yang sudah ada (jenis `loan`).
Perpindahan status hanya lewat metode transisi yang memeriksa status sekarang. Validasi saat diajukan:
plafon, tenor, masa kerja, tidak ada pinjaman aktif melebihi batas jumlah (pengaturan, bawaan 1 aktif per jenis).

### 5.3 Jadwal
Dibangun sekali saat disetujui, dengan metode jenisnya, sisa pembulatan jatuh ke cicilan terakhir.
Setiap baris punya pokok, bunga, total. Perubahan jadwal (tunda, pelunasan sebagian) membuat **versi baru**
dan menyimpan versi lama; baris yang sudah jatuh tempo tidak berubah.

### 5.4 Pembayaran (riwayat tak bisa diubah)
Tabel `loan_ledger`: baris tambah-saja (trigger blok UPDATE, DELETE, TRUNCATE) untuk: pencairan, tagihan
cicilan, pembayaran (dengan pembagian pokok/bunga/denda), denda, tunda, penghapusan/diskon, koreksi.
Koreksi = baris pembalik yang merujuk baris asli. Pembayaran punya kunci idempoten
(`payroll_period_id + loan_id`), sehingga proses payroll yang diulang tidak memotong dua kali.

### 5.5 Potongan payroll
Saat payroll disinkronkan (`pullLoanInstallments`), tiap pinjaman aktif memberi
`min(tagihan bulan ini + tunggakan, sisa, batas 50% upah dikurangi potongan utang lain)`.
Saat periode dikunci (`settleLoanInstallments`) potongan benar-benar dicatat sebagai pembayaran, dialokasikan
berurutan (butir 4). Kekurangan menjadi tunggakan. Semua dalam satu `DB::transaction`-setara (`tx`) dengan
audit. Gaji bersih tidak boleh negatif karena potongan pinjaman.

### 5.6 Denda (bila hidup di jenisnya)
Dihitung dari tunggakan per cicilan setelah masa tenggang, sesuai jenis dan batas total. Ditampilkan sebagai
terutang di detail dan kuotasi pelunasan; ikut ditagih lewat potongan payroll (butir 4: setelah bunga dan pokok).
Waiver denda lewat approval, tercatat sebagai baris ledger.

### 5.7 Pelunasan dipercepat dan tunda
Pelunasan: layar kuotasi per tanggal, pembayaran penuh menutup pinjaman. Pelunasan sebagian: **tidak di v1**
(ditolak dengan pesan jelas) — dana awal ditunggu sebagai titipan tidak dibangun. Tunda: pilih bulan,
approval, jadwal versi baru.

### 5.8 Karyawan keluar
Offboarding (`handlers_offboarding.go`) menampilkan sisa pinjaman dari ledger (bukan dari `scheduled`).
Penyelesaian offboarding mensyaratkan pinjaman lunas, atau sisa diputuskan lewat approval: dipotong dari gaji
terakhir (otomatis dalam batas 50%; sisanya menjadi piutang yang dicatat, bukan dihapus), atau dihapus
(write-off) dengan alasan dan approval.

### 5.9 Tampilan
- Detail pinjaman: kartu ringkasan (pokok, terbayar, sisa, tunggakan, denda terutang, cicilan berikutnya),
  tab Jadwal, Riwayat pembayaran, Aturan (snapshot aturan jenis saat dicairkan), tombol Pelunasan, Tunda, Tutup.
- Daftar: kolom sisa, tunggakan, status; filter jenis dan status.
- Halaman buat: pilih jenis, simulasi jadwal langsung (hitung di server).
- Portal: daftar pinjaman saya, simulasi, ajukan, lihat jadwal dan riwayat.
- Semua teks Indonesia; hanya komponen shadcn; form penuh halaman; konfirmasi dialog menjelaskan akibat.

### 5.10 Izin
`loans.view`, `loans.manage` sudah ada. Tambah: `loans.approve`, `loans.waive` (diskon/waiver/write-off).
Pinjaman diakses hanya oleh pemilik (portal) atau pemegang izin di perusahaan yang sama; uji 403 lintas lingkup.

## 6. Data yang berubah

Tabel baru: `loan_products`, `loan_schedule_versions`/baris jadwal, `loan_ledger`. `loans` mendapat
`product_id`, `rules_snapshot` (jsonb), status baru. Migrasi baru saja; migrasi lama tidak diubah.
**Pinjaman aktif yang ada (18 aktif, 3 ditutup di DB dev) dimigrasikan**: jenis "Pinjaman karyawan",
bunga 0, jadwal lama menjadi versi 1, cicilan `deducted` diubah menjadi baris pembayaran di ledger.
Uang selalu `bigint` rupiah.

## 7. Pengujian

TDD. Unit murni untuk jadwal (flat, anuitas, pembulatan), alokasi, denda (tenggang, batas), kuotasi pelunasan.
Invarian: jumlah ledger = saldo, append-only, pembayaran tak dobel saat payroll diulang, potongan tak melebihi
50% atau membuat net negatif, pembayaran + sisa = pokok + bunga + denda. Matriks otorisasi per peran × rute.
Uji migrasi data lama. Semua perintah verifikasi proyek harus lulus.

## 8. Diserahkan ke pembangun

Nama tabel/kolom persis, bentuk API, pembagian tahap, tata letak visual rinci, pembulatan bunga anuitas
(selama jumlah total tepat dan selisih jatuh ke cicilan terakhir).

## 9. Fase

1. Jenis pinjaman + jadwal bunga + ledger + migrasi data lama + halaman detail baru.
2. Potongan payroll dengan tunggakan, batas 50%, denda.
3. Pengajuan portal + approval + simulasi.
4. Pelunasan dipercepat, tunda, offboarding, waiver.

## 10. Penjelasan setelah builder check (keputusan saya, kecuali butir 10.2)

Semua di bawah ini Ruling saya; user boleh membantah.

### 10.1 Tagihan, tunggakan, dan kekurangan potongan
- Tagihan bulan ini = baris jadwal yang jatuh tempo pada atau sebelum bulan itu dan belum terbayar.
  Tunggakan = tagihan dari bulan sebelumnya yang belum terbayar. Keduanya diturunkan dari ledger.
- Kekurangan potongan **tidak memperpanjang jadwal**. Pinjaman tetap `aktif` melewati tenor sampai saldo nol,
  dan payroll terus memotong tunggakan tiap bulan dalam batas potongan.
- Bunga flat dan anuitas **tidak bertambah** karena tunggakan (jadwal tetap). Biaya keterlambatan hanya denda,
  dan hanya bila jenisnya menyalakan denda.
- Cicilan terakhir yang lebih besar dari sisa dipotong sebesar sisa saja.

### 10.2 Batas potongan (PERLU KONFIRMASI USER)
Usulan: **batas = 50% dari penghasilan bruto periode itu**; potongan utang lain = semua `DED_LOAN` dan
`other_deductions` bertipe utang/kasbon. Bila dana tidak cukup untuk semua pinjaman, pinjaman **tertua dulu**.
Jumlah dibekukan saat sinkron payroll dan dicatat apa adanya saat periode dikunci; bila input payroll berubah,
sinkron diulang. Net tidak boleh negatif karena pinjaman. Angka 50% dan dasar "bruto" harus dipastikan user.

### 10.3 Kunci idempoten
Pembayaran payroll: unik `(loan_id, payroll_period_id, kind='payroll')`. Pembayaran manual (tunai, transfer,
pelunasan, mantan karyawan): kunci klien unik per pembayaran. Koreksi = baris pembalik, tidak memakai kunci periode.

### 10.4 Rumus
- FLAT: bunga total = pokok × bunga/tahun × tenor/12, dibagi rata per cicilan; sisa pembulatan di cicilan terakhir.
- ANNUITY: bunga bulanan = bunga/tahun ÷ 12 (tanpa hitungan hari); cicilan pertama jatuh tempo pada `start_month`.
- Tunda: total bunga tidak berubah; jadwal bergeser.
- Pelunasan: sisa pokok + bunga yang sudah ditagih + denda terutang. Bunga bulan-bulan yang belum ditagih
  **tidak dikenakan**. Diskon hanya atas bunga/denda, dibatasi persen per jenis, lewat approval.
- Denda: `RATE_PER_DAY` = persen per hari atas nominal cicilan yang menunggak (pokok + bunga) setelah masa
  tenggang; `FLAT_PER_MONTH` = nominal tetap per bulan terlambat; batas total = persen dari pokok per pinjaman.
- Ruling 5 diperjelas: denda **dihitung saat dibaca** (tidak disimpan) dan hanya menjadi uang saat dibayar.
- Bila CBSV2 dan teks ini berbeda, teks ini yang menang.

### 10.5 Migrasi data
Hanya data dev; data server sungguhan tidak disentuh tanpa izin dan cadangan DB. Cicilan `deducted` menjadi
baris pembayaran (memakai `deducted_at` dan `payroll_period_id`), `loans.created_at` menjadi baris pencairan,
cicilan `cancelled` tidak punya baris ledger. Bila riwayat tidak lengkap, dibuat baris saldo awal.

### 10.6 Approval
Pemohon tidak boleh menyetujui pinjamannya sendiri; pinjaman yang dibuat HR atas nama karyawan tetap butuh
persetujuan orang lain. `loans.approve` untuk pengajuan, tunda, dan diskon; `loans.waive` untuk waiver denda
dan write-off. Pembangun membaca mekanisme approval yang ada dan memperluasnya bila perlu.

### 10.7 Karyawan keluar
Sisa setelah gaji terakhir tetap sebagai pinjaman `aktif` dengan penanda karyawan keluar; HR mencatat
pembayaran manual atau mengajukan write-off. Pinjaman `ditutup` hanya saat saldo nol atau write-off disetujui.

### 10.8 Pembayaran manual
HR boleh mencatat pembayaran non-payroll (tunai/transfer/pelunasan) dengan kanal, tanggal, dan kunci klien.

### 10.9 Kecil
Tenor melewati akhir kontrak: peringatan, tidak memblokir. `ditolak` dan `dibatalkan` adalah status akhir
terpisah. Snapshot aturan diambil saat disetujui; `disetujui → aktif` terjadi saat HR menandai uang sudah dicairkan.
