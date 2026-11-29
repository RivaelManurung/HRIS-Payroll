# Absensi dan payroll

Dokumen ini menjelaskan bagaimana absensi memengaruhi gaji, urutan menyiapkan klien baru, dan hal yang harus diwaspadai. Privasi bukti absen ada di `ATTENDANCE_PRIVACY.md`.

## Cara kerja

Dua pengaturan (Pengaturan > Parameter perhitungan > Kehadiran), keduanya mati secara bawaan sehingga payroll yang ada tidak berubah:

| Pengaturan | Nilai | Efek |
|---|---|---|
| `attendance.payroll_integration` | `off` / `rules` | `rules` menerapkan aturan payroll absensi saat perhitungan |
| `attendance.overtime_verify` | `off` / `cap_to_attendance` | `cap_to_attendance` membatasi jam lembur yang ditarik ke periode |

**Aturan payroll absensi** (menu Kehadiran > Aturan payroll absensi, izin `settings.view` untuk melihat dan `settings.manage` untuk menambah) berversi tanggal efektif per perusahaan dan hanya bertambah (tabel `attendance_rule_versions`, `attendance_deduction_rules`, `attendance_allowance_rules`, dijaga trigger). Perhitungan memakai versi terbaru yang tanggal efektifnya jatuh pada atau sebelum akhir periode, dan menyalin ringkasan serta versi yang dipakai ke `result_snapshot.attendance` setiap slip. Versi baru harus bertanggal setelah versi terakhir dan setelah periode terkunci terakhir. Versi tanpa aturan mematikan semuanya mulai tanggal itu.

- **Potongan terlambat dan pulang lebih awal**: cara hitung nominal per kejadian, nominal per menit, atau persen upah harian per kejadian (basis poin; upah harian = gaji pokok dibagi pembagi `payroll.unpaid_leave_divisor`), dengan toleransi tambahan dan batas bulanan. Kejadian dihitung bila menit tercatat melebihi toleransi aturan; toleransi shift sudah berlaku lebih dulu saat absen disimpan. Potongan masuk ke "Potongan lain" dan dikenakan setelah pajak, jadi tidak mengurangi dasar PPh 21. Potongan alpa tidak ada di sini; alpa tetap lewat `attendance.absence_deduction_enabled` dan tidak digandakan.
- **Tunjangan kehadiran**: nominal per hari hadir atau per hari hadir tepat waktu (tanpa menit terlambat). Dicatat sebagai tunjangan tidak tetap: kena pajak, tidak masuk dasar BPJS.
- Hari yang dihitung: hari kerja menurut jadwal dan kalender libur, sejak tanggal masuk, sampai kemarin (zona waktu perusahaan). Libur dan hari dengan cuti disetujui dikecualikan; koreksi yang disetujui sudah tercermin di data harian. Cuti setengah hari memakai aturan yang sama dengan potongan alpa (seluruh hari dikecualikan).
- Kalender libur tahun periode wajib terisi bila integrasi menyala; bila kosong, perhitungan ditolak.
- Komponen `DED_LATE`, `DED_EARLY`, `ALLOW_ATTENDANCE` dibuat di migrasi 085 untuk perusahaan yang ada. Kode mesin tidak bergantung pada barisnya; perusahaan baru boleh membuatnya lewat katalog komponen.

**Verifikasi lembur**: dengan `cap_to_attendance`, sinkronisasi input payroll membayar paling banyak menit kerja di luar jam shift pada tanggal lembur (hari libur atau bukan hari kerja: seluruh menit kerja). Selisih ditulis di catatan input dan audit (`SYNC_PAYROLL_INPUTS.overtime_capped`). Tanpa absensi atau tanpa absen pulang pada hari itu, tidak ada yang dibayar dan pengajuan tetap belum terpakai, sehingga bisa ditarik lagi setelah absensi dikoreksi.

**Tampilan**: Tim hari ini (atasan melihat timnya, `attendance.view` melihat semua), Rekap bulanan dengan ekspor CSV/XLSX, dan ringkasan bulan di portal karyawan. Estimasi potongan hanya tampil bila integrasi menyala dan bukan angka final.

## Urutan menyiapkan klien baru

1. Zona waktu perusahaan (Profil perusahaan).
2. Kalender libur untuk tahun berjalan dan tahun periode payroll (impor libur nasional, lalu libur perusahaan).
3. Shift dan penugasan shift, termasuk toleransi.
4. Lokasi kerja dan kebijakan bukti (geofence, selfie, perangkat) bila dipakai; lihat dokumen privasi.
5. Pastikan atasan terdaftar di pemetaan atasan agar "Tim hari ini" dan koreksi tim berfungsi.
6. Aturan payroll absensi: tambah versi, lihat pratinjau pada bulan lalu, baru nyalakan `attendance.payroll_integration`. Nyalakan `attendance.overtime_verify` hanya bila data absen pulang cukup lengkap.
7. Jalankan satu periode percobaan dan periksa slip (bagian Kehadiran pada detail item payroll) sebelum dipakai sungguhan.

## Peringatan

- **Dasar hukum**: potongan karena terlambat atau pulang lebih awal sah hanya bila dasarnya tertulis di perjanjian kerja, peraturan perusahaan, atau PKB. Sistem tidak menilai itu; pemilik/klien yang memastikan. Konsultasikan dengan pihak hukum.
- Absensi web dapat dimanipulasi (lokasi, perangkat); tanda tinjauan bukan bukti kecurangan. Jangan memotong gaji dari absen yang masih ditandai tanpa ditinjau.
- Mengubah absensi di periode yang belum terkunci menandai perhitungan basi; hitung ulang sebelum review. Periode terkunci tidak berubah.
- Aturan tidak dapat diedit. Kesalahan dikoreksi dengan versi bertanggal efektif lebih baru, sehingga periode yang belum terkunci di antaranya tetap memakai versi lama.
- Menaikkan potongan atau menurunkan tunjangan secara sepihak dapat menimbulkan sengketa; komunikasikan sebelum tanggal efektif.
