# Daftar Fitur HRIS Lengkap: Manajemen Karyawan dan Payroll

## 1. Core HR / Manajemen Karyawan

### 1.1 Data Karyawan
- Data pribadi: nama, NIK KTP, tempat/tanggal lahir, agama, status nikah, golongan darah, alamat KTP dan domisili, foto
- Kontak: telepon, email pribadi dan kantor, kontak darurat
- Keluarga dan tanggungan (dasar PTKP dan BPJS)
- Data identitas dan legal: NPWP, nomor BPJS Kesehatan, BPJS Ketenagakerjaan, rekening bank
- Riwayat pendidikan, pengalaman kerja, sertifikasi, keahlian, bahasa
- Dokumen digital (KTP, KK, ijazah, kontrak) dengan tanggal kedaluwarsa dan pengingat
- Field kustom (custom fields) per perusahaan
- Import/export massal (Excel/CSV), deteksi duplikat
- Riwayat perubahan data (siapa mengubah apa, kapan), dengan approval untuk data sensitif

### 1.2 Struktur Organisasi
- Multi-perusahaan/entitas, cabang, lokasi kerja
- Divisi, departemen, unit, cost center
- Jabatan, level/grade, job family, job description
- Atasan langsung dan dotted-line manager, bagan organisasi (org chart)
- Manpower planning: posisi terisi vs kosong, headcount budget

### 1.3 Riwayat dan Status Kepegawaian
- Jenis hubungan kerja: PKWTT (tetap), PKWT (kontrak), probation, magang, harian lepas, outsourcing, konsultan
- Mutasi, promosi, demosi, rotasi, perubahan gaji, perpanjangan kontrak
- Pengingat kontrak/probation habis, evaluasi probation otomatis
- Masa kerja otomatis (tenure), kenaikan golongan berkala

### 1.4 Siklus Karyawan
- Onboarding: checklist, pengumpulan dokumen, orientasi, tanda tangan kontrak digital
- Offboarding: resign, PHK, pensiun, kontrak berakhir, exit interview, exit clearance, serah terima aset, penonaktifan akun
- Manajemen aset: laptop, HP, seragam, kendaraan, kartu akses (assign, return, kondisi)

### 1.5 Dokumen dan Surat
- Template surat: kontrak, SK pengangkatan, mutasi, surat peringatan (SP1-3), surat keterangan kerja, paklaring
- Generate PDF otomatis dengan nomor surat, e-sign
- Manajemen peraturan perusahaan (PP/PKB) dan bukti acknowledgment karyawan

### 1.6 Disiplin dan Hubungan Industrial
- Pelanggaran, SP, sanksi, masa berlaku SP
- Kasus dan keluhan karyawan (grievance), pembinaan
- Penghargaan dan apresiasi

---

## 2. Kehadiran (Time and Attendance)

- Clock in/out via web, mobile (GPS, geofence, selfie), mesin fingerprint/face recognition, QR
- Shift: pola shift, rotasi, tukar shift, shift malam, jadwal fleksibel, hybrid/WFH
- Multi-lokasi dan multi-timezone (WIB/WITA/WIT)
- Koreksi absensi dan pengajuan lupa absen, dengan approval
- Aturan toleransi terlambat, pulang cepat, istirahat, jam kerja minimum
- Rekap: hadir, terlambat, alpha, izin, sakit, dinas luar
- Deteksi anomali (fake GPS, absen ganda, di luar radius)
- Dinas luar dan kunjungan (visit check-in)
- Integrasi dan sinkronisasi dengan mesin absensi

---

## 3. Cuti dan Izin

- Jenis cuti: tahunan, sakit (dengan surat dokter), melahirkan, keguguran, menikah, duka, ibadah/haji, cuti besar, cuti tanpa gaji, izin khusus
- Kebijakan: hak cuti per masa kerja, pro-rata, carry-over, hangus, batas minimal saldo
- Pengajuan, approval berjenjang, delegasi saat atasan cuti
- Kalender cuti tim, deteksi bentrok
- Hari libur nasional dan cuti bersama (update tahunan SKB 3 Menteri)
- Cuti pengganti (compensatory off) dan uang cuti (cuti dicairkan)
- Kebijakan khusus berdasarkan gender, status, atau masa kerja

---

## 4. Lembur

- Pengajuan lembur (SPL), approval, realisasi vs rencana
- Perhitungan sesuai aturan (Kepmenaker 102/2004 dan turunannya): hari kerja, libur, 5/6 hari kerja, pengali jam pertama dan berikutnya
- Batas maksimal lembur per hari dan per bulan
- Lembur dibayar atau diganti cuti
- Lembur flat/lump sum untuk jabatan tertentu

---

## 5. Payroll (Penggajian)

### 5.1 Master Komponen Gaji
- Gaji pokok, tunjangan tetap (jabatan, keluarga, perumahan), tunjangan tidak tetap (transport, makan, pulsa, shift, kehadiran)
- Komponen taxable vs non-taxable, masuk basis BPJS atau tidak
- Struktur gaji per grade/level, skala gaji, kenaikan berkala
- Formula kustom per komponen (rumus, kondisi, prorata, per hari/jam)
- Template gaji per kelompok karyawan

### 5.2 Proses Perhitungan
- Periode payroll: bulanan, mingguan, dua mingguan, harian, per proyek
- Prorata karyawan masuk/keluar di tengah bulan
- Integrasi otomatis absensi, cuti, dan lembur ke gaji
- Potongan: alpha, terlambat, kasbon, pinjaman, cicilan, koperasi, iuran, denda, asuransi
- Pendapatan tambahan: bonus, insentif, komisi, THR, gaji ke-13/14, uang jasa, reimburse
- Retroaktif: koreksi gaji bulan lalu, kenaikan berlaku mundur, penyesuaian otomatis
- Simulasi/preview sebelum finalisasi, dan perbandingan dengan bulan sebelumnya
- Multi-currency (jika ada karyawan ekspat)

### 5.3 Pajak PPh 21
- Skema TER (PMK 168/2023) untuk bulanan Jan-Nov, dan perhitungan akhir tahun (Desember) dengan tarif Pasal 17
- Metode: gross, gross-up, net (ditanggung perusahaan)
- PTKP otomatis sesuai status (TK/K/HB, tanggungan)
- Biaya jabatan, iuran pensiun/JHT sebagai pengurang
- Pajak atas THR, bonus, pesangon, pensiun, honorarium, jasa produksi
- Karyawan baru/keluar tengah tahun, pindahan dari perusahaan lain (bukti potong 1721-A1 sebelumnya)
- Karyawan tanpa NPWP (tarif +20%), WNA, pegawai harian lepas
- Pajak ditanggung perusahaan (tunjangan pajak)

### 5.4 BPJS dan Jaminan Sosial
- BPJS Kesehatan (4% perusahaan, 1% karyawan, batas upah, maksimal 5 anggota keluarga)
- BPJS Ketenagakerjaan: JHT (3,7% + 2%), JP (2% + 1%, batas upah), JKK (0,24-1,74% sesuai risiko), JKM (0,3%)
- Basis upah, batas atas, dan iuran tambahan keluarga
- Jaminan pensiun, DPLK/dana pensiun, asuransi swasta

### 5.5 Siklus dan Output
- Alur: draft → hitung → review → approval → lock/close → bayar → jurnal
- Re-run per karyawan, unlock dengan otorisasi dan log
- Slip gaji PDF (password-protected), kirim via email/WhatsApp/portal
- Bulk transfer: file format bank (BCA, Mandiri, BNI, BRI, CIMB, dll), status pembayaran
- Pembayaran cash, via e-wallet, atau payment gateway
- Pesangon, UPMK, uang penggantian hak, final settlement (sesuai UU Cipta Kerja/PP 35/2021)
- Pinjaman dan kasbon: plafon, tenor, cicilan otomatis, saldo, pelunasan dini
- Pencairan THR (paling lambat H-7 hari raya keagamaan), perhitungan prorata masa kerja
- Validasi upah minimum (UMK/UMP/UMSK): peringatan gaji di bawah UMR

---

## 6. Reimbursement dan Klaim

- Jenis klaim: medis, rawat jalan/inap, kacamata, transport, parkir, dinas, pulsa
- Plafon per level dan per tahun, upload bukti, approval berjenjang
- Perjalanan dinas: pengajuan, uang muka, per diem, pertanggungjawaban, settlement
- Pencairan klaim bersama payroll atau terpisah
- Integrasi benefit asuransi kesehatan dan manajemen provider

---

## 7. Rekrutmen (ATS)

- Permintaan tenaga kerja (MPP/requisition) dan approval
- Posting lowongan, career page, multi-channel
- Database pelamar, parsing CV, talent pool
- Pipeline: screening, tes, interview, penilaian, offering, hired
- Penjadwalan interview, scorecard, feedback
- Offering letter dan konversi pelamar menjadi karyawan (data otomatis ke Core HR)
- Referral karyawan

---

## 8. Kinerja dan Pengembangan

- KPI/OKR: penetapan, bobot, target, realisasi, cascading atasan-bawahan
- Penilaian: self review, atasan, 360 derajat, kalibrasi, skala nilai
- Periode review: tahunan, semesteran, kuartalan, probation review
- Hasil kinerja terhubung ke bonus, kenaikan gaji, promosi
- PIP (Performance Improvement Plan), one-on-one, catatan coaching
- Talent management: 9-box, succession planning, career path, kompetensi dan gap analysis
- Pelatihan: katalog, jadwal, pendaftaran, anggaran, evaluasi, sertifikat, ikatan dinas
- LMS sederhana atau integrasi (e-learning, kuis)

---

## 9. Employee dan Manager Self-Service (Portal Karyawan)

### 9.1 Portal Karyawan
- Profil dan update data (dengan approval HR)
- Slip gaji, bukti potong PPh 21, riwayat gaji
- Pengajuan cuti, izin, lembur, koreksi absensi, reimbursement, pinjaman
- Saldo cuti, kalender, rekap kehadiran
- KPI/penilaian kinerja dan target
- Dokumen pribadi dan surat (permintaan surat keterangan kerja)
- Pengumuman, kebijakan perusahaan, direktori karyawan, ulang tahun/anniversary
- Notifikasi (in-app, email, WhatsApp)

### 9.2 Portal Manager
- Approval inbox
- Dashboard tim dan kehadiran tim
- Penilaian bawahan
- Kalender cuti tim

---

## 10. Workflow, Approval, dan Notifikasi

- Workflow engine: approval berjenjang, paralel, kondisional (berdasarkan nominal/level)
- Delegasi dan pengganti approver, eskalasi otomatis jika lewat SLA
- Template notifikasi, pengingat terjadwal (kontrak habis, dokumen expired, ulang tahun)
- Approval via email/WhatsApp

---

## 11. Laporan, Analitik, dan Kepatuhan

### 11.1 Laporan Operasional
- Daftar karyawan, headcount, mutasi, karyawan baru/keluar
- Absensi, cuti, lembur, keterlambatan
- Rekap payroll per periode, per departemen, per cost center, per komponen
- Perbandingan payroll antarperiode (variance report)

### 11.2 Laporan Kepatuhan (Indonesia)
- Bukti potong PPh 21: 1721-A1 (tahunan), 1721-VI, format e-Bupot
- Export untuk e-Filing / Coretax (SPT Masa PPh 21, SPT Tahunan)
- Laporan BPJS Kesehatan dan Ketenagakerjaan (format upload SIPP/e-Dabu)
- Wajib Lapor Ketenagakerjaan (WLKP), laporan K3
- Laporan upah minimum dan struktur skala upah
- Pelaporan ke instansi (Disnaker) dan BPS

### 11.3 Analitik HR
- Dashboard: headcount, turnover rate, absenteeism, biaya tenaga kerja, demografi, masa kerja, rasio gender
- Tren lembur dan cuti, cost per employee, rasio payroll terhadap pendapatan
- Forecast biaya tenaga kerja dan simulasi kenaikan gaji
- Report builder kustom dan export (Excel/PDF/CSV)

---

## 12. Integrasi Akuntansi dan Keuangan

- Jurnal otomatis payroll (beban gaji, hutang pajak PPh 21, hutang BPJS, hutang gaji, kasbon)
- Mapping akun COA per komponen dan per cost center
- Integrasi ERP/accounting (Odoo, Accurate, Jurnal, Zahir, SAP, dll)
- Alokasi biaya per proyek atau departemen
- Rekonsiliasi pembayaran dengan bank

---

## 13. Keamanan, Akses, dan Audit

- Role-based access control (super admin, HR admin, payroll admin, finance, manager, karyawan, auditor)
- Hak akses per perusahaan, cabang, departemen, dan per field (misalnya gaji hanya untuk payroll admin)
- Audit log lengkap: perubahan gaji, data sensitif, approval, login
- Enkripsi data sensitif, SSO/2FA, kebijakan password, session management
- Kepatuhan UU PDP (Perlindungan Data Pribadi): consent, retensi, hak akses/hapus data
- Backup dan restore, data archiving
- Maker-checker (pembuat ≠ penyetuju) untuk perubahan kritis

---

## 14. Konfigurasi dan Integrasi Platform

- Pengaturan perusahaan: kalender kerja, kebijakan, rumus, penomoran, template
- Multi-company, multi-bahasa (ID/EN), multi-timezone
- REST API dan webhook, SSO (Google/Microsoft), import/export massal
- Integrasi: mesin absensi, bank (host-to-host), WhatsApp gateway, email, e-sign, DJP, BPJS, ERP, kalender (Google/Outlook)
- Aplikasi mobile (karyawan dan manager)
