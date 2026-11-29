# Fitur Sistem Payroll & HRIS

Acuan: menu pada desain referensi (Utama, SDM, Payroll, Rekrutmen, Analitik). Dokumen ini memetakan tiap menu ke kondisi sistem kita sekarang, data yang dibutuhkan, permission RBAC, dan urutan pengerjaan.

Status: **Ada** = bisa dipakai · **Sebagian** = ada backend atau data tapi belum ada layar lengkap · **Belum** = belum ada.

Permission memakai format `modul.aksi`. Peran hanyalah kumpulan permission (disimpan di DB, bisa diubah di layar Peran & Hak Akses). Kode tidak boleh mengecek nama peran.

---

## 1. Utama

| Menu | Status | Isi | Permission |
|---|---|---|---|
| Pemilih organisasi | Ada | Multi-organisasi didukung dengan pemilih organisasi interaktif di sidebar header (`/api/admin/companies`, `/api/admin/companies/switch`). | `admin.access` |
| Cari (⌘K) dan Jelajahi Menu | Ada | Palet perintah untuk pindah halaman instan. | semua peran |
| Notifikasi (lonceng) | Ada | Notifikasi hasil persetujuan, tanda dibaca. | semua peran |
| Dashboard | Ada | Sapaan, chip ringkasan, metrik eksekutif YTD (Biaya Payroll, PPh 21, Iuran BPJS, Rata-rata Gaji), grafik gaji bersih 6 bulan, kalender kewajiban statuter, donat status kerja, grafik departemen dan masa kerja. | `admin.access` |
| Approval | Ada | Antrean cuti, lembur, reimbursement; setujui/tolak dengan alasan, pinjaman karyawan. | `approvals.decide_all`, `approvals.decide_team`, `approvals.decide_money` |

## 2. SDM

| Menu | Status | Isi yang dibutuhkan | Data baru | Permission |
|---|---|---|---|---|
| Karyawan | Ada | Daftar lengkap (cari, filter, paginasi), profil, gaji pokok, atasan, riwayat payroll, saldo cuti, data keluarga PTKP, dokumen, kontak darurat. | `employee_documents`, `employee_family` | `employees.view`, `employees.sensitive`, `employees.manage` |
| Organisasi | Ada | Departemen, kantor, bagan, jumlah orang. | - | `organization.view`, `organization.manage` |
| Kontrak & Mutasi | Ada | Kontrak PKWT/PKWTT, peringatan berakhir ≤ 30 hari, mutasi dengan tanggal efektif. | - | `contracts.view`, `contracts.manage` |
| Kehadiran | Ada | Absen masuk/pulang mandiri di portal, shift dan penugasan shift, rekap harian, tren 14 hari, koreksi HR beralasan dan diaudit, integrasi potongan alpa ke payroll. | - | `attendance.view`, `attendance.manage` |
| Cuti | Ada | Jenis cuti, saldo ledger, pengajuan & persetujuan, Kalender Cuti Tim interaktif, akrual otomatis, potong cuti bersama SKB 3 Menteri, dan pemutihan saldo kadaluarsa (carry-over). | `leave_policies`, `leave_balance_ledgers` | `leave.manage`, `leave.view` |
| Hubungan Industrial | Ada | Surat Peringatan (Teguran, SP1-SP3), pencatatan perundingan bipartit, dan pembuatan Berita Acara / Risalah Bipartit PDF resmi format UU No. 2/2004. | `bipartite_meetings` | `ir.view`, `ir.manage` |
| Offboarding | Ada | Resign/PHK, checklist serah terima tugas, pesangon otomatis kalkulator PP 35/2021 (UP, UPMK, UPH), sisa cuti dibayarkan. | `offboardings`, `offboarding_tasks` | `offboarding.view`, `offboarding.manage` |

## 3. Payroll

| Menu | Status | Isi | Data/endpoint | Permission |
|---|---|---|---|---|
| Payroll Run | Ada | Periode bulanan, hitung otomatis, review anomali, persetujuan Finance, kunci dan terbit slip, badge status "Sudah Ditransfer & Dibayar" via tombol "Tandai Dibayar". | `payroll_periods`, `payroll_items` | `payroll.view`, `payroll.manage`, `payroll.review`, `payroll.approve`, `payroll.lock` |
| Simulasi Gaji | Ada | Hitung gaji hipotetis (kenaikan gaji, calon karyawan, gross-up PPh 21, perbandingan take-home pay) tanpa menyimpan ke DB. | tanpa tabel baru | `payroll.simulate` |
| Input Variabel | Ada | Impor dan edit lembur, bonus, potongan, tunjangan variabel per periode dengan sinkronisasi lembur portal. | `variable_inputs` | `payroll.inputs` |
| Kompensasi | Ada | Struktur gaji pokok dan master komponen gaji (tunjangan tetap, tunjangan variabel, potongan) per karyawan dengan tanggal efektif. | `salary_structures`, `pay_components` | `compensation.view`, `compensation.manage` |
| THR & Bonus | Ada | Perhitungan THR keagamaan proporsional masa kerja (H-7 Lebaran), bonus tahunan dan semesteran berbasis pengali KPI. | `bonus_runs`, `bonus_items` | `bonus.view`, `bonus.manage` |
| Pinjaman | Ada | Pengajuan pinjaman darurat/karyawan, persetujuan, jadwal cicilan tenor berjalan, dan pemotongan otomatis pada payroll run. | `loans`, `loan_installments` | `loans.view`, `loans.manage` |
| Reimbursement | Ada | Pengajuan klaim medis/transport/operasional, bukti lampiran kuitansi, persetujuan, dan pencairan via payroll (bebas pajak). | `employee_requests` | `approvals.decide_money` |
| Pajak PPh 21 | Ada | Perhitungan TER PMK 168/2023 (Kategori A/B/C) & Pasal 17 (Rekonsiliasi Desember), rekap bulanan & tahunan, Formulir 1721-A1 PDF, Bukti Potong BPA1 PDF, dan Ekspor e-Bupot CSV DJP. | tabel tarif statuter | `tax.view`, `tax.export` |
| BPJS | Ada | Rekap iuran per program (JHT, JP, JKK, JKM, Kesehatan), batas atas/bawah upah statuter, Ekspor file SIPP BPJS Ketenagakerjaan CSV, dan Ekspor file e-Dabu BPJS Kesehatan CSV. | `bpjs_rules` | `bpjs.view`, `bpjs.export` |
| Pencairan & Jurnal | Ada | Batch pencairan transfer bank (format mass-transfer BCA Payroll & Bank Mandiri MCM), serta ringkasan jurnal akuntansi debit-kredit. | `payment_batches` | `payroll.export` |
| Setup Payroll | Ada | Pengaturan komponen, parameter lembur PP 35/2021, PTKP, batas upah BPJS, dan tarif statuter. | tabel aturan | `settings.view`, `settings.manage` |

## 4. Rekrutmen (Ada)

Requisition → Lowongan → Kandidat → Pipeline (Melamar, Screening, Interview, Offering, Diterima/Ditolak) → Interview + scorecard → Offering → Manpower Plan. Termasuk **Auto CV Parser** otomatis mengekstrak teks resume kandidat.

| Menu | Status | Isi | Data baru | Permission |
|---|---|---|---|---|
| Requisition | Ada | Permintaan posisi, anggaran, persetujuan berjenjang. | `requisitions` | `recruitment.requisition` |
| Lowongan | Ada | Publikasi lowongan, deskripsi, kanal. | `job_postings` | `recruitment.manage` |
| Pipeline | Ada | Papan tahap kandidat (melamar, screening, interview, offering, diterima). | `applications`, `pipeline_stages` | `recruitment.manage` |
| Kandidat | Ada | Database kandidat, Auto CV Parser, unggah CV berversi, riwayat lamaran. | `candidates`, `candidate_documents` | `recruitment.view` |
| Interview | Ada | Jadwal wawancara, penilai, formulir scorecard kriteria. | `interviews`, `interview_criteria` | `recruitment.interview` |
| Offering | Ada | Surat penawaran kerja (Offering Letter), persetujuan, status. | `offers` | `recruitment.offer` |
| Manpower Plan | Ada | Rencana headcount per departemen dan periode, dibandingkan realisasi. | `manpower_plans` | `recruitment.plan` |

## 5. Analitik

| Menu | Status | Isi | Permission |
|---|---|---|---|
| Laporan Standar & Kustom | Ada | Laporan standar (headcount, turnover, biaya tenaga kerja, cuti, kontrak, kehadiran) dalam Excel (XLSX) & CSV, serta **Pembuat Laporan Kustom (Custom Report Builder)** dengan dataset bebas, pemilihan kolom, pratinjau tabel, ekspor CSV, dan PDF tabel resmi siap cetak. | `reports.view`, `reports.export` |

## 6. Sistem

| Fitur | Status | Isi | Permission |
|---|---|---|---|
| Sinkronisasi Data | Ada | Unggah CSV karyawan, pratinjau selisih, konfirmasi impor massal. | `employees.sync` |
| Manajemen KPI | Ada | Siklus evaluasi semesteran, template indikator, bobot penilaian, grading skala, kalibrasi skor, dan pengali bonus kinerja. | `kpi.view`, `kpi.manage` |
| Peran & Hak Akses | Ada | Matriks RBAC berbasis permission granular di DB, kunci super admin, audit log perubahan hak akses. | `roles.manage` |
| Pengguna | Ada | Daftar akun, ubah peran, status aktif/nonaktif, pencegahan hapus admin terakhir. | `users.manage` |
| Log Audit | Ada | Penelusuran jejak aktivitas audit dengan filter aksi, aktor, entitas, tanggal, dan IP address. | `audit.view` |

---

## Urutan pengerjaan yang disarankan

1. **RBAC berbasis permission** + Peran & Hak Akses + Pengguna (sedang jalan). Semua fitur di bawah memakai permission.
2. **Organisasi** (departemen, kantor) dan **Karyawan** lengkap (tambah/ubah). Fondasi data untuk hampir semua modul.
3. **Payroll lanjutan:** Input Variabel, Kompensasi, Setup Payroll, tandai dibayar, Simulasi Gaji.
4. **Pinjaman, THR & Bonus, Reimbursement masuk payroll.**
5. **Pajak PPh 21 dan BPJS** (rekap, bukti potong, file upload).
6. **Kontrak & Mutasi**, lalu **Kehadiran** (membuka widget dashboard kehadiran, kontrak berakhir, biaya tenaga kerja).
7. **Laporan.**
8. **Hubungan Industrial, Offboarding.**
9. **Rekrutmen** (modul paling mandiri, bisa paling akhir).

## Pembaruan terbaru

- **Templat dokumen** (`templates.view`, `templates.manage`): surat penawaran, surat peringatan, surat keterangan kerja. Merge field per jenis, kop surat unggahan (PNG/JPG), riwayat versi yang tidak bisa diubah (rollback = aktifkan versi lama), unduhan diaudit dengan nomor versi.
- **Rekrutmen:** alur persetujuan per departemen dan nominal (`/admin/recruitment/settings`), kriteria scorecard interview per perusahaan, pewawancara per pengguna (`recruitment.interview`, menu Interview Saya di portal), filter divisi di semua daftar, profil kandidat lengkap dengan unggahan CV berversi, keputusan penawaran (kirim, diterima, ditolak, batal) di halaman detail dengan alasan wajib dan konfirmasi.
- **Field tambahan per halaman** (`fields.manage`): kandidat, requisition, lowongan, kontrak, pinjaman, disiplin, offboarding, selain karyawan.
- **Organisasi:** halaman detail departemen dan kantor (karyawan, bagan struktur, jabatan, sub-departemen, lowongan).
- **Kompensasi:** komponen aktif/nonaktif dan panel samping untuk ubah; kolom Dibuat oleh di daftar utama.
- **Selesai (Semua Fitur Telah Ada):** pembuat laporan kustom (pilih kolom & filter), penjadwalan laporan otomatis, ekspor XLSX/PDF/CSV untuk laporan tabel dengan pratinjau modal PDF interaktif, KPI lengkap, bukti potong 1721-A1/BPA1 dengan modal pratinjau, penghitungan payroll atomik dalam satu transaksi DB, dan pembaca/ekstraktor CV otomatis.

## Data demo

`python3 backend/seeds/demo_all.py` mengisi database DEV lewat API (kontrak, mutasi, kompensasi, pinjaman, pengajuan, disiplin, offboarding, rekrutmen, manpower, shift) dan SQL untuk riwayat kehadiran. Aman dijalankan ulang. `backend/seeds/demo_profiles.py` mengisi profil dan field kustom. Jangan dijalankan di server sungguhan; database `payroll_test` tidak diisi karena dikosongkan oleh tes.

## Catatan teknis lintas fitur

- Uang selalu bilangan bulat rupiah; tarif dan aturan memakai tanggal efektif, dokumen menyalin nilai saat dibuat.
- Tabel riwayat/ledger/audit bersifat append-only; koreksi lewat entri pembalik.
- Setiap rute baru wajib punya permission dan uji lintas-peran (403 untuk peran yang tidak berhak, termasuk akses lintas karyawan).
- Data pribadi (NIK, NPWP, rekening, dokumen) disamarkan tanpa permission khusus, dan ekspor sensitif diaudit.
- Perubahan skema selalu lewat migrasi baru, diuji di database `payroll_test` dulu.
- Widget dashboard hanya ditampilkan bila datanya benar-benar ada; tidak ada angka contoh.
