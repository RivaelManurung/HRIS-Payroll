# Riset Keputusan: Hal yang Tertunda, Mana yang Bisa Diatur Klien, dan Absensi

Tanggal: 2026-11-29 · Dasar: empat riset read-only (regulasi dengan sumber, keadaan kode, praktik absensi, celah absensi). Belum ada kode yang diubah. Laporan lengkap ada di Lampiran A–D (kecuali dikutip, isinya bahasa Indonesia).

## Status pelaksanaan (2026-11-29)

| Bagian | Hasil |
|---|---|
| Absensi tahap 1–2 | Selesai: penjaga aturan di tombol absen, zona waktu per perusahaan, kalender libur yang dikelola, shift lintas tengah malam (migrasi 067–070) |
| Absensi tahap 3 | Selesai: lokasi kerja dan geofence (bawaan: ditandai untuk ditinjau), selfie sebagai bukti tanpa pencocokan wajah, pengikatan perangkat ringan, persetujuan data pribadi, kejadian absen append-only, retensi (alat CLI), batas laju (migrasi 074–078). Panduan privasi di `docs/ops/ATTENDANCE_PRIVACY.md` |
| Absensi tahap 4–5 | Selesai: koreksi berpersetujuan dengan riwayat append-only, absensi terkunci saat periode payroll locked/paid (aplikasi + trigger), perhitungan ditandai basi saat absensi berubah, potongan terlambat/pulang cepat dan tunjangan per hari hadir sebagai aturan berversi (bawaan mati), verifikasi lembur dari absensi (bawaan mati) (migrasi 079–085). Panduan di `docs/ops/ATTENDANCE_PAYROLL.md` |
| Absensi tahap 6 | Selesai: Tim hari ini (atasan), rekap bulanan HR dengan ekspor CSV/XLSX, ringkasan bulan ini di portal |
| Butir 7 (saldo cuti negatif) | Selesai: `allow_negative`, `max_negative`, `balance_mode` per tipe cuti; SICK tanpa batas saldo (migrasi 071) |
| Butir 8 (batas potongan utang) dan batas lembur | Selesai: potongan utang maks 50%, lembur maks 4 jam/hari dan 18 jam/minggu; nilai tersimpan di atas batas dipotong saat dibaca |
| Butir 9 (sisa potongan pinjaman) | Selesai: `loan.unapplied_deduction_policy` = `reject_lock` (bawaan) atau `carry_forward` (migrasi 072) |
| Butir 12 (batas pengaturan lain) | **Belum**: nilai hukumnya belum terverifikasi. Daftar yang harus dicek: `thr.multiplier`, `thr.min_service_months`, `payroll.non_npwp_surcharge`, `payroll.overtime_hourly_divisor`, `contract.pkwt_max_months`, `contract.probation_max_months` |
| Butir 1, 2, 3, 4, 5, 6, 10, 11 | **Belum**: lihat daftar keputusan di bagian 1 (PTKP K/I dan pemetaan TER, dasar upah lembur, bug lembur hari libur nasional, pesangon, prorata, ambang persetujuan kedua, pemutihan utang, data dev) |


## Cara membaca

Setiap hal diberi satu dari tiga label:
- **HUKUM**: ditetapkan peraturan. Klien **tidak boleh** mengubahnya. Dibuat sebagai *rule set berversi tanggal efektif* yang hanya diubah Super Admin lewat API aturan (supaya perubahan peraturan tidak butuh deploy).
- **KEBIJAKAN**: peraturan diam atau memberi ruang. **Klien yang mengatur** lewat pengaturan perusahaan, dengan batas bawah/atas dari hukum.
- **BATAS HUKUM + KEBIJAKAN**: hukum menetapkan batas, klien memilih nilai di dalam batas itu.

Tingkat keyakinan sumber: **T** terkonfirmasi (teks primer atau dua sumber independen), **B** belum pasti, **X** tidak ditemukan. Angka regulasi **tidak boleh dikodekan** sebelum diverifikasi ulang terhadap teks resminya (lihat peringatan di bawah).

### Peringatan yang harus dibaca dulu
1. **Klaim UU 27/2026 (Pelindungan Ketenagakerjaan) belum saya verifikasi sendiri.** Pemeriksa regulasi melaporkan UU itu berlaku sejak 28 Okt 2026, mencabut UU 13/2003, dan mengubah pengali pesangon serta dasar hukum lembur. Teksnya dibaca dari hasil OCR yang berisik, dan itu terjadi setelah tanggal pengetahuan saya, jadi **perlu dicek ke sumber resmi (JDIH/peraturan.go.id) oleh Anda atau konsultan** sebelum pengali pesangon dikodekan. Yang tidak bergantung pada klaim itu: PTKP masih PMK 101/2016, pajak pesangon PP 68/2009, batas potongan upah 50% (PP 36/2021 Pasal 65).
2. Salah satu halaman vendor yang dibuka pemeriksa memuat teks instruksi tersembunyi; teks itu diabaikan dan tidak dipakai sebagai sumber.
3. Hal yang **tidak ditemukan** dasar hukumnya (jangan diklaim "wajib hukum"): perlakuan pajak pemutihan utang karyawan, iuran BPJS bulan keluar, retensi data absensi, kewajiban umum mencatat kehadiran, saldo cuti negatif.

---

## 1. Hal yang tertunda: hukum atau kebijakan, dan bagaimana dibuat bisa diatur

| # | Hal | Jenis | Yang tetap (hukum) | Yang diatur klien | Rancangan | Ukuran | Butuh keputusan |
|---|---|---|---|---|---|---|---|
| 1 | **PTKP status K/I/0–3** | HUKUM | PTKP: TK/0 54 jt, K/I/0 112,5 jt, K/I/3 126 jt (PMK 101/2016) [T]. Kenaikan PTKP disetujui prinsip tetapi besaran dan tanggal belum ada [T] | Tidak ada | Tambah 4 baris K/I ke rule set PTKP berversi (tabel `ptkp_values` sudah mendukung versi); versi baru tinggal ditambah saat PMK terbit | S | **Pemetaan K/I ke kategori TER tidak ada di PP 58/2023 maupun PMK 168** [B]. Contoh DJP menunjukkan K/I hanya status SPT Tahunan: suami dipotong sebagai K/n, istri TK/0. Itu inferensi, **tanyakan konsultan pajak** sebelum dipakai |
| 2 | **Lembur: pengali dan batas** | HUKUM + BATAS | Pengali: hari kerja jam 1 ×1,5, jam 2+ ×2; libur 6 hari kerja jam 1–7 ×2, jam 8 ×3, jam 9–11 ×4; libur 5 hari kerja jam 1–8 ×2, jam 9 ×3, jam 10–12 ×4. Batas 4 jam/hari dan 18 jam/minggu. Pembagi 173 [T]. KEP.102/2004 sudah dicabut (Permenaker 23/2021) [T] | Skema pekan kerja (5/6 hari) per perusahaan atau departemen; batas jam **lebih rendah** dari 4/18; lembur wajib persetujuan; pembulatan menit; komponen upah dasar | Rule set `overtime_rule_*` berversi (L); pengaturan skema dan batas per perusahaan (S) | L | **Dasar upah sejam belum pasti** [B]: pokok + tunjangan tetap atau aturan 75% — teks tidak menyelesaikan konfliknya. Kode sekarang memakai gaji pokok saja |
| 3 | **Lembur hari libur nasional salah dihitung (bug)** | BUG | – | – | `DayTypeFor` tidak membaca tabel `holidays`, jadi libur nasional dihitung pengali hari kerja (nominal **naik** setelah diperbaiki) | S | Konfirmasi karena angka gaji berubah |
| 4 | **Pesangon dan uang PHK** | HUKUM + KEBIJAKAN | Tabel masa kerja: pesangon 1–9 bulan, UPMK 2–10 bulan [T]. Pajak pesangon PP 68/2009: final 0% s.d. 50 jt, 5% s.d. 100 jt, 15% s.d. 500 jt, 25% di atasnya [T] | **Pengali per alasan PHK** (tabel dapat diubah), komponen yang ikut dihitung, perjanjian yang lebih menguntungkan (PKB), persetujuan pembayaran | Tabel `severance_rules` berversi (pengali per alasan, default mengikuti dokumen resmi terverifikasi) + tabel penyelesaian offboarding yang masuk payroll (L). Pajak pesangon: rule set berversi, bukan pengaturan klien | L | **Pengali per alasan berubah menurut klaim UU 27/2026 (Pasal 236–249) [B]**: hapus pengali 0,5, pensiun 2× (sebelumnya 1,75×), "efisiensi" hilang dari daftar alasan. Jangan dikodekan sebelum diverifikasi. Sekarang alasan `other` jatuh ke pengali penuh |
| 5 | **Karyawan masuk/keluar tengah bulan (prorata)** | KEBIJAKAN | PPh 21 masa parsial: PMK 168 Pasal 15 dan Lampiran I.2 [T]. 25/21 hanya untuk upah harian [T] | **Metode prorata**: hari kalender / hari kerja / pembagi tetap; berlaku ke pokok saja atau juga tunjangan; aturan tanggal potong | Kunci `payroll.proration_method` dan `payroll.proration_scope`; salin metode ke baris item (`is_prorated`, dasar hitung) agar riwayat tidak berubah. Saat ini **tidak ada prorata sama sekali** dan karyawan dipilih hanya dari `is_active` | M–L | **Metode default yang dipilih**; iuran BPJS bulan masuk belum pasti [B], bulan keluar tidak ditemukan [X] |
| 6 | **Persetujuan kedua (ambang nominal)** | KEBIJAKAN | – | Ambang per jenis komponen (bonus, penyesuaian, reimbursement, lembur) dan siapa penyetujunya; bawaan **mati** | Tabel `approval_thresholds` (pola `approval_workflows.min_amount` yang sudah ada); izin dari RBAC yang ada | M–L | Nilai ambang adalah milik klien, jadi tidak perlu keputusan di sini |
| 7 | **Saldo cuti negatif dan cuti sakit** | KEBIJAKAN + HUKUM | Cuti sakit berbayar bertingkat 100/75/50/25% [T, klaim UU 27/2026 Pasal 149(3)]; cuti tahunan 12 hari. Saldo negatif tidak diatur [X] | Per tipe cuti: boleh negatif atau tidak, batas negatif, mode saldo (akrual atau jatah tahunan), pembulatan | Kolom `allow_negative`, `max_negative`, `balance_mode` pada `leave_types` (pola kolom per tipe); perbaiki seed SICK | M | Aturan bertingkat cuti sakit: cek klaim UU sebelum dikodekan |
| 8 | **Potongan utang/cicilan** | BATAS HUKUM + KEBIJAKAN | Maks 50% dari setiap pembayaran upah (PP 36/2021 Pasal 65), perjanjian tertulis (Pasal 63(3)) [T] | Persentase **sama atau lebih kecil** dari 50 | Pengaturan `loan.max_deduction_percent` sudah ada; **rapatkan maksimumnya dari 100 ke 50** | S | – |
| 9 | **Sisa potongan pinjaman tak terpakai saat lock** | KEBIJAKAN | – | Pilihan: tolak lock, bawa ke periode berikut sebagai pengurang tagihan, atau kembalikan lewat penyesuaian | Pengaturan perusahaan `loan.unapplied_deduction_policy` (bawaan `reject_lock`); tingkat perusahaan, bukan per jenis pinjaman, karena `loan_ledger` tidak bisa menampung kredit | S (`reject_lock`) / M | Pilih bawaan |
| 10 | **Pemutihan utang karyawan** | HUKUM (tidak jelas) | Hanya UU PPh Pasal 4(1)k yang dikutip sekunder [B]; **tidak ada aturan eksplisit** [X] | – | Tetap sebagai peringatan di dialog (sudah ada). Tidak dikodekan sebagai aturan pajak | – | **Tanya konsultan pajak** sebelum go-live |
| 11 | **Data dev bermasalah** | BUKAN KONFIGURASI | – | – | Desember negatif: bangun DB dev baru dari seed yang sudah diperbaiki (periode paid tidak bisa dihitung ulang karena trigger append-only). `locked_at` NULL 24 periode: isi lewat migrasi bernomor | S–M | Izin untuk menyentuh data dev |
| 12 | **Batas pengaturan lebih longgar dari hukum** | KEAMANAN KONFIGURASI | – | – | Registri mengizinkan admin klien melanggar hukum: `thr.multiplier` min 0, `thr.min_service_months` maks 24, `non_npwp_surcharge` min 0, `loan.max_deduction_percent` maks 100, pembagi lembur 100–300, PKWT maks 120, probation maks 12. Pasang batas dari nilai resmi terverifikasi | S | Nilai batas dari riset (butuh verifikasi) |

### Yang tetap hardcode (karena hukum atau integritas, bukan kebijakan)
Rumus dasar PPh 21 dan struktur TER (hanya **tabel** angkanya yang berversi), sifat append-only ledger dan audit, aturan kunci periode, enkripsi PII, pengali THR minimum menurut hukum, dan pembagi 173 selama belum ada perubahan peraturan (disimpan sebagai bagian rule set lembur, bukan pengaturan klien). Rincian alasan per butir ada di Lampiran B bagian 8.

### Urutan kerja yang disarankan
1. **Tanpa keputusan baru, bisa mulai sekarang:** rapatkan batas pengaturan (#12, S), `leave_types` kolom saldo negatif + perbaikan seed (#7, M), `loan.unapplied_deduction_policy` mode tolak (#9, S), K/I di rule set PTKP tanpa memetakan TER (#1, S).
2. **Butuh konfirmasi Anda lebih dulu:** bug lembur hari libur (#3, nominal naik), prorata (#5, pilih metode default), ambang persetujuan (#6).
3. **Butuh verifikasi sumber resmi dulu:** pengali pesangon dan alasan PHK (#4), dasar upah lembur (#2), cuti sakit bertingkat (#7).
4. **Butuh nasihat pajak:** pemetaan K/I ke TER (#1), pemutihan utang (#10).

---

## 2. Absensi: keadaan sekarang dan rancangan yang layak produksi

### Yang terlihat di layar yang Anda kirim
"Masuk hari ini 18:44" dan "Pulang hari ini 18:44" di **hari Minggu**, terlambat 644 menit, durasi 2 detik. Itu bukan kebetulan: kode tidak memeriksa apa pun.

### Celah terbukti (data nyata `payroll_db`)
1. **Tidak ada bukti kehadiran**: tanpa lokasi, foto, perangkat, IP, audit, atau pembatasan laju. Titip absen dan absen dari rumah lolos.
2. **Tanpa aturan hari**: tidak memeriksa hari kerja, kalender libur, cuti disetujui, jendela shift, atau durasi minimum. Data: 1 baris absen di hari Minggu dan **777 baris absen saat cuti disetujui**.
3. **Koreksi HR langsung berlaku**, menimpa nilai asli tanpa riwayat, tanpa persetujuan, dan HR bisa mengoreksi dirinya sendiri.
4. **Tidak terkunci setelah periode payroll dikunci**, dan koreksi tidak membuat hasil hitung ditandai basi (24 periode paid).
5. **Kalender libur kosong dan tidak bisa dikelola**: hanya 22 baris libur nasional 2024, tanpa endpoint atau UI. Bila potongan tidak hadir diaktifkan, semua libur 2025–2026 dihitung "tidak hadir".
6. **Zona waktu dikodekan Asia/Jakarta**, tanpa kolom zona waktu per perusahaan: klien WITA/WIT mendapat tanggal kerja dan keterlambatan yang salah. Ini masalah **multi-tenant** langsung.
7. **Shift tidak bisa lintas tengah malam**, tidak berversi (mengedit shift mengubah makna riwayat), dan toleransi ada di shift, bukan pengaturan perusahaan.
8. Payroll hanya melihat ada/tidaknya clock-in; terlambat dan pulang cepat tidak berpengaruh, dan jam lembur diketik tanpa dicocokkan dengan absensi. 345 baris punya `late_minutes` 1–10 yang tidak mungkin dihasilkan rumus sekarang.

### Praktik yang layak produksi (ringkasan dari riset)
- **Pola yang sama di seluruh pasar:** simpan **kejadian absen mentah yang append-only** (waktu server UTC + zona tenant, kunci idempotensi), lalu **turunkan** rekap harian (terlambat, pulang cepat, alpa, lembur). Koreksi adalah kejadian baru, bukan penimpaan, dan terkunci saat periode payroll dikunci.
- **Web tidak bisa menyaingi aplikasi native untuk anti-kecurangan** [T]: browser tidak punya sinyal mock location atau device attestation, dan Geolocation API tidak menjamin posisi asli. Mitigasi realistis: validasi server, geofence dengan batas akurasi, selfie sebagai **bukti** (bukan bukti identitas), pengikatan perangkat ringan, rekap anomali untuk ditinjau HR. Jangan memasarkan "deteksi fake GPS" untuk versi web.
- **Lembur:** harus ada perintah pengusaha dan persetujuan pekerja tertulis atau digital, plus daftar pelaksanaan (PP 35/2021 Pasal 28) [T]. Lembur tanpa persetujuan tidak boleh dihitung otomatis. Batas 4 jam/hari dan 18 jam/minggu (angka 3/14 yang masih beredar adalah aturan lama) [T].
- **Privasi (UU 27/2022):** foto wajah yang dipakai untuk **pencocokan** adalah data biometrik = data pribadi spesifik (Pasal 4(2)), memicu dasar pemrosesan, penilaian dampak, retensi dan penghapusan, serta pemberitahuan kebocoran 3×24 jam [T]. Data lokasi tidak disebut spesifik, tetapi pelacakan terus-menerus berisiko. **Selfie sebagai bukti tanpa pencocokan wajah** di fase awal menghindari beban terberat.
- Perbandingan Talenta, Gadjian/Hadirr, dan HashMicro: semuanya GPS + geofence + selfie, shift, lembur dengan persetujuan, integrasi payroll. Klaim vendor, belum diuji independen. Offline sync dan deteksi mock location ada di aplikasi native mereka.

### Rencana bertahap (dari analisis celah; rinci di Lampiran D)
| Tahap | Isi | Ukuran |
|---|---|---|
| 1 | **Penjaga aturan di clock**: hari kerja, kalender libur, cuti disetujui, jendela waktu shift, durasi minimum, absen ganda, jam dari server, idempotensi | S–M |
| 2 | **Zona waktu dan kalender per tenant**: kolom zona waktu perusahaan, kalender libur yang bisa dikelola (nasional + cuti bersama + libur perusahaan), shift lintas tengah malam dan berversi | M |
| 3 | **Bukti kehadiran**: lokasi + akurasi + geofence per lokasi kerja, selfie bukti, pengikatan perangkat ringan, kejadian mentah append-only | M–L |
| 4 | **Koreksi berpersetujuan dan riwayat**: pengajuan koreksi dengan alasan dan penyetuju, batas hari mundur, tidak boleh koreksi diri sendiri, jejak perubahan | M |
| 5 | **Integrasi payroll dan penguncian**: kunci absensi saat periode dikunci, tandai perhitungan basi, potongan terlambat/alpa dan lembur dari absensi yang disetujui | M |
| 6 | **UI dan pelaporan**: layar absen yang jelas (jam server, shift, lokasi terverifikasi, tombol sesuai keadaan), tampilan tim untuk manajer, rekap dan anomali untuk HR | S–M |

### Setelan yang bisa diatur klien (usulan; daftar lengkap dengan bawaan ada di Lampiran C bagian 9)
Zona waktu perusahaan; hari kerja dan kalender libur; jadwal shift dan toleransi terlambat; jendela absen yang sah sebelum/sesudah shift; durasi minimum; pembulatan; radius geofence dan akurasi maksimum; absen di luar geofence = tolak atau tandai; selfie wajib atau tidak; absen di hari libur (tolak / lembur menunggu persetujuan); kebijakan koreksi (batas hari mundur, penyetuju); potongan terlambat/alpa; retensi (isi setelah nasihat hukum).

### Pertanyaan keputusan untuk Anda (yang menentukan bentuk akhir)
1. **Face recognition atau selfie bukti saja?** Pencocokan wajah menambah beban UU PDP (penilaian dampak, persetujuan eksplisit, opsi non-biometrik). Saran saya: **selfie bukti saja** di fase awal.
2. **Web/PWA saja, atau aplikasi native kelak?** Menentukan apakah klaim anti-fake-GPS boleh dipasarkan.
3. Absen di luar geofence: **tolak** atau **tandai untuk persetujuan**? (Saran: tandai, lebih ramah untuk dinas luar.)
4. Absen di hari libur: tolak, lembur menunggu persetujuan, atau hadir biasa? (Saran: lembur menunggu persetujuan.)
5. Siapa penyetuju koreksi, berapa hari mundur bawaan, dan boleh mengoreksi periode yang sudah dihitung payroll?
6. Potongan terlambat/alpa dan uang makan/transport per kehadiran dihitung otomatis di payroll? Aturan itu milik klien (berversi).
7. Jadwal yang wajib di rilis awal: tetap saja, atau juga bergilir/fleksibel dan lintas tengah malam?
8. Perlu mode offline? (Konsekuensinya waktu tidak tepercaya; saran: wajib online di fase awal.)
9. Retensi selfie, koordinat mentah, dan rekap: **tanyakan nasihat hukum**, tidak ada angka resmi yang ditemukan.
10. Peran produk: sebagai prosesor data klien (perlu perjanjian pemrosesan data dan SOP kebocoran 3×24 jam)? Apakah penyedia liveness/face pihak ketiga di luar negeri dapat diterima (UU PDP Pasal 56)?

---



---

# Lampiran A: Regulasi (dengan sumber dan tingkat keyakinan)

# Riset Regulasi Payroll Indonesia (read-only)

Tanggal riset: 29 November 2026. Sumber primer diunduh ke `dl/` dan dibaca langsung via `pdftotext`.
Legenda keyakinan: **TERKONFIRMASI** = teks primer terbaca langsung atau dua sumber independen;
**BELUM PASTI** = satu sumber sekunder / inferensi dari contoh resmi / teks ambigu; **TIDAK DITEMUKAN**.

## 0. TEMUAN PALING PENTING SEBELUM MEMBACA TOPIK

1. **UU 27/2026 tentang Pelindungan Ketenagakerjaan sudah berlaku sejak 28 Okt 2026** (Pasal 313: berlaku saat diundangkan,
   tanpa masa transisi di teks). Pasal 311 mencabut UU 13/2003 dan Bab IV Bag. 1 Pasal 80 huruf a + Bag. 2 Pasal 81 lampiran UU 6/2023.
   Pasal 310: peraturan pelaksana UU 13/2003 dan UU 6/2023 (termasuk PP 35/2021, PP 36/2021) "tetap berlaku sepanjang tidak bertentangan".
   Pasal 312: PP pelaksana UU baru wajib terbit paling lama 1 tahun (s.d. 28 Okt 2027). Status: TERKONFIRMASI (teks primer).
   Sebagian artikel blog menulis "masa transisi 1 tahun / berlaku Oktober 2027"; itu keliru atau merujuk batas waktu PP pelaksana (Pasal 312).
   Nasib tiap pasal PP 35/36 yang bertentangan dengan UU baru: BELUM PASTI (tidak ada daftar resmi pasal yang gugur).
2. **Kepmenakertrans KEP.102/MEN/VI/2004 SUDAH DICABUT** oleh Permenaker 23/2021 Pasal 1 huruf f (berlaku surut 2 Feb 2021). Jangan dipakai.
3. **PTKP tetap PMK 101/PMK.010/2016** (Rp54 jt). Kenaikan baru disetujui prinsip (surat Mensesneg 20 Okt 2026), besaran dan tanggal belum ada, PMK belum terbit.
4. **PPh pesangon: PP 68/2009 masih berlaku dan final** (0/5/15/25%), bukan Pasal 17. PP 58/2023 dan PMK 168/2023 tidak menyebut pesangon.
5. **Pengali pesangon berubah di UU 27/2026**: pengali 0,5 (PP 35) hilang; tabel pesangon per masa kerja tetap sama. Detail di Topik 3.

Catatan keamanan: satu halaman web (gadjian.com) memuat teks instruksi tersembunyi yang meminta peringkasan tertentu; diabaikan, tidak dijadikan sumber.
Catatan kualitas: teks UU 27/2026 hasil OCR berisik (typo huruf); angka dibaca ganda (angka + terbilang) dan konsisten.

---

## 1. PTKP dan kategori TER

**Ringkasan.** PTKP resmi masih PMK 101/PMK.010/2016 (berlaku Tahun Pajak 2016, tidak ada perubahan 2024 s.d. akhir Nov 2026): Rp54 jt wajib pajak,
+Rp4,5 jt kawin, +Rp54 jt istri digabung, +Rp4,5 jt per tanggungan (maks. 3). Kategori TER A/B/C ditetapkan oleh **PP 58/2023 Pasal 2 ayat (4)** (bukan PMK 168)
dan hanya mengenal status TK/0-3 dan K/0-3. **Status K/I/* tidak masuk pemetaan TER**; K/I adalah status di SPT Tahunan, bukan di pemotongan oleh pemberi kerja.
Dasar kategori ditentukan pada **awal tahun pajak** (PP 58 Pasal 2 ayat (3)). Masa Desember / Masa Pajak Terakhir tidak memakai TER melainkan tarif Pasal 17.

### 1a. Nilai PTKP

| Status | PTKP/tahun (Rp) | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| TK/0 | 54.000.000 | PMK 101/PMK.010/2016 huruf a | https://jdih.kemenkeu.go.id/api/download/abtrak/2016/101~PMK.010~2016Per.pdf | TERKONFIRMASI |
| TK/1 | 58.500.000 | idem a + d | idem; tabel di Buku DJP hal. 47 | TERKONFIRMASI |
| TK/2 | 63.000.000 | idem | https://static.pajak.go.id/download/kalkulator/Buku_PPh2126_Release_20240108.pdf | TERKONFIRMASI |
| TK/3 | 67.500.000 | idem | idem | TERKONFIRMASI |
| K/0 | 58.500.000 | idem a + b | idem | TERKONFIRMASI |
| K/1 | 63.000.000 | idem | idem | TERKONFIRMASI |
| K/2 | 67.500.000 | idem | idem | TERKONFIRMASI |
| K/3 | 72.000.000 | idem | idem | TERKONFIRMASI |
| K/I/0 | 112.500.000 | idem a + b + c (54+4,5+54) | idem | TERKONFIRMASI |
| K/I/1 | 117.000.000 | idem + 1x d | idem | TERKONFIRMASI |
| K/I/2 | 121.500.000 | idem | idem | TERKONFIRMASI |
| K/I/3 | 126.000.000 | idem | idem | TERKONFIRMASI |
| Perubahan 2024-2026 | Tidak ada; rencana naik belum final | DDTC 23 Okt 2026: persetujuan prinsip Presiden, surat Mensesneg B-40/M/SDK/KI.00/10/2026 tgl 20 Okt 2026, besaran/tanggal belum ditetapkan, tanpa PMK. PajakOnline 1 Okt 2026: sama | https://news.ddtc.co.id/berita/nasional/1823526/kenaikan-ptkp-sudah-kantongi-persetujuan-prinsip-dari-prabowo ; https://www.pajakonline.com/pemerintah-hitung-penyesuaian-ptkp-besaran-baru-belum-diputuskan/ | TERKONFIRMASI (dua sumber) bahwa belum ada PMK baru; BELUM PASTI kapan/berapa |

Catatan: teks PMK 101 yang dibaca adalah abstrak JDIH Kemenkeu (huruf a-d terbaca); hasil kali per status dihitung dari huruf a-d dan cocok dengan tabel DJP.
Nilai PTKP karyawati: kawin = hanya PTKP diri sendiri (TK/0), kecuali ada surat kecamatan bahwa suami tidak berpenghasilan, maka PTKP diri + kawin + tanggungan (PMK 168 Pasal 9 ayat (2), (3)).
Tanggungan ditentukan **awal tahun kalender** (PMK 168 Pasal 9 ayat (4)); pengecualian hanya untuk Pegawai yang baru datang dan menetap di Indonesia: awal bulan kedatangan (ayat (5)).

### 1b. Pemetaan TER

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Kategori A | TK/0, TK/1, K/0 | PP 58/2023 Pasal 2 ayat (4) huruf a | https://jdih.kemenkeu.go.id/download/e47c3fc4-a912-4bf1-bcad-335fee3f71f8/2023pp058.pdf | TERKONFIRMASI (teks primer) |
| Kategori B | TK/2, TK/3, K/1, K/2 | PP 58/2023 Pasal 2 ayat (4) huruf b | idem | TERKONFIRMASI |
| Kategori C | K/3 | PP 58/2023 Pasal 2 ayat (4) huruf c | idem | TERKONFIRMASI |
| Penentuan kategori | berdasarkan status/PTKP "pada awal tahun pajak" | PP 58/2023 Pasal 2 ayat (3) | idem | TERKONFIRMASI |
| Berlaku | 1 Jan 2024 | PP 58/2023 Pasal 5 | idem | TERKONFIRMASI |
| Tarif lampiran | A, B, C bulanan dan D harian ada di Lampiran PP 58 | PP 58 Pasal 2 ayat (5), (6) | idem | TERKONFIRMASI |
| K/I/0..K/I/3 dalam TER | **Tidak ada kategori sendiri**; tidak disebut di PP 58 Pasal 2(4) maupun PMK 168 | PP 58 Pasal 2(4); PMK 168 (tidak ada hit "K/I") | idem; https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf | TERKONFIRMASI bahwa tidak disebut |
| Cara memotong pegawai K/I | Suami dipotong dengan status K/n (contoh DJP: PTKP suami 58,5 jt = K/0), istri TK/0; gabungan baru di SPT Tahunan memakai K/I/n | Buku DJP "PPh 21/26" hal. 47-54 (contoh Tn. F/Ny. E) | https://static.pajak.go.id/download/kalkulator/Buku_PPh2126_Release_20240108.pdf | BELUM PASTI (inferensi dari contoh DJP; tidak ada pasal eksplisit "K/I dipetakan ke K/n") |
| PMK 168 / PP 58 diubah 2025-2026? | Tidak ditemukan perubahan; materi DJP Des 2025 masih merujuk PP 58, PMK 168, PER-11/PJ/2025 | pencarian DJP/DDTC | https://news.ddtc.co.id/tags/pmk-1682023 | BELUM PASTI (pencarian tidak menyeluruh) |

### 1c. Penghitungan Desember / Masa Pajak Terakhir / Pasal 17

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| TER dipakai | setiap Masa Pajak selain Masa Pajak Terakhir: TER bulanan x bruto sebulan | PMK 168 Pasal 15 ayat (1) huruf a | https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf | TERKONFIRMASI |
| Masa Pajak Terakhir | Desember, atau bulan pegawai berhenti | PMK 168 Pasal 1 angka 18 | idem | TERKONFIRMASI |
| Pajak Masa Terakhir | pajak setahun/bagian tahun (tarif Pasal 17 ayat (1) huruf a) dikurangi pajak yang sudah dipotong Jan-Nov | PMK 168 Pasal 15 ayat (1) huruf b, (2) | idem | TERKONFIRMASI |
| Penghasilan kena pajak | neto - PTKP, dibulatkan ke bawah ribuan | PMK 168 Pasal 8 ayat (3), (4) | idem | TERKONFIRMASI |
| Pengurang | biaya jabatan 5% maks Rp500.000/bulan (contoh: 4 bulan = maks 2.000.000), iuran pensiun/JHT yang dibayar pegawai, zakat/sumbangan wajib | PMK 168 Pasal 10 ayat (1); contoh Lampiran I.2.1.1 | idem | TERKONFIRMASI |
| Lapisan Pasal 17 ayat (1) huruf a | 5% s.d. 60 jt; 15% >60-250 jt; 25% >250-500 jt; 30% >500 jt-5 M; 35% >5 M | UU 7/2021 (HPP); contoh PMK 168 memakai 5% x 60 jt + 15% sisa | https://www.pajak.go.id/en/node/72315 ; PMK 168 contoh Tuan C | TERKONFIRMASI (DJP + contoh PMK untuk dua lapisan pertama); lapisan atas dari DJP saja |
| Kelebihan potong | dikembalikan pemotong ke pegawai paling lambat akhir bulan berikutnya setelah Masa Pajak Terakhir | PMK 168 Lampiran I.2 angka 7 | idem | TERKONFIRMASI |

**Diserahkan ke kebijakan perusahaan (bisa dikonfigurasi) - Topik 1:** gross-up/tanggung pajak oleh perusahaan (PP 36 Pasal 68 ayat (2): PPh boleh dibebankan ke pengusaha atau pekerja menurut PK/PP/PKB); pencatatan K/I di master data (hanya untuk SPT, tidak untuk TER).

**Yang tidak dapat dipastikan - Topik 1:** (i) pemetaan eksplisit K/I ke kategori TER (tidak ada pasal; hanya inferensi dari contoh DJP); (ii) besaran dan tanggal PTKP baru; (iii) teks lengkap PMK 101 (hanya abstrak JDIH yang terbaca); (iv) PER-2/PJ/2024 gagal diunduh (halaman HTML), tidak dibaca.

---

## 2. Lembur

**Ringkasan.** Dasar terkini: **UU 27/2026 Pasal 115-116 dan 125** (berlaku 28 Okt 2026), yang isi angka lembur-nya identik dengan **PP 35/2021 Pasal 26-33**.
PP 35 tetap berlaku sebagai aturan rinci (UU 27 Pasal 310, 116 ayat (5), 125 ayat (6) menunjuk PP/Permen lanjutan, yang belum terbit). KEP.102/2004 dicabut (Permenaker 23/2021).
Perubahan substansi yang ditemukan: dasar upah sejam di UU 27 = **upah pokok + tunjangan tetap / 173** (tanpa aturan 75% PP 35 Pasal 32 ayat (4)); alasan: lihat butir "tidak pasti".

### 2a. Skema pengali (Upah sejam = (upah pokok + tunjangan tetap) / 173)

| Skema | Jam ke-n | Pengali | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|---|
| Hari kerja biasa (5 atau 6 hari) | jam 1 | 1,5 | UU 27/2026 Pasal 116(2)a; PP 35 Pasal 31(1)a | https://peraturan.bpk.go.id/Download/425330/UU%20Nomor%2027%20Tahun%202026.pdf ; https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf | TERKONFIRMASI (primer, dua instrumen) |
| idem | jam 2 dan seterusnya | 2 | Pasal 116(2)b; PP 35 Pasal 31(1)b | idem | TERKONFIRMASI |
| **6 hari kerja / 40 jam** (7 jam/hari), istirahat mingguan atau libur resmi | jam 1-7 | 2 | UU 27 Pasal 125(3)a.1; PP 35 Pasal 31(2)a | idem | TERKONFIRMASI |
| idem | jam 8 | 3 | Pasal 125(3)a.2; PP 35 Pasal 31(2)a.2 | idem | TERKONFIRMASI |
| idem | jam 9, 10, 11 | 4 | Pasal 125(3)a.3; PP 35 Pasal 31(2)a.3 | idem | TERKONFIRMASI |
| 6 hari kerja, **libur resmi jatuh pada hari kerja terpendek** | jam 1-5 | 2 | Pasal 125(3)b.1; PP 35 Pasal 31(2)b.1 | idem | TERKONFIRMASI |
| idem | jam 6 | 3 | Pasal 125(3)b.2 | idem | TERKONFIRMASI |
| idem | jam 7, 8, 9 | 4 | Pasal 125(3)b.3 | idem | TERKONFIRMASI |
| **5 hari kerja / 40 jam** (8 jam/hari), istirahat mingguan (2 hari) atau libur resmi | jam 1-8 | 2 | UU 27 Pasal 125(4)a; PP 35 Pasal 31(3)a | idem | TERKONFIRMASI |
| idem | jam 9 | 3 | Pasal 125(4)b; PP 35 Pasal 31(3)b | idem | TERKONFIRMASI |
| idem | jam 10, 11, 12 | 4 | Pasal 125(4)c; PP 35 Pasal 31(3)c | idem | TERKONFIRMASI |

Catatan: 8 jam kerja pada hari libur untuk 5 hari kerja = jam 1-8 dibayar 2x (bukan 7 jam); untuk 6 hari kerja 7 jam pertama 2x lalu jam ke-8 3x. Jam tidak harus berurutan (hukumonline, sekunder).
Pekerja memakai hari libur resmi hanya jika jenis/sifat pekerjaan terus-menerus atau berdasar kesepakatan (UU 27 Pasal 125(2); jenis/sifat diatur Permen, ayat (6), belum terbit).

### 2b. Batas, dasar upah, pengecualian

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Waktu kerja | 7 jam/hari & 40 jam/minggu (6 hari); 8 jam/hari & 40 jam/minggu (5 hari) | UU 27 Pasal 115(2); PP 35 Pasal 21(2) | idem | TERKONFIRMASI |
| Batas lembur | maks 4 jam/hari dan 18 jam/minggu | UU 27 Pasal 116(1)c; PP 35 Pasal 26(1) | idem | TERKONFIRMASI |
| Batas tidak berlaku pada | lembur di istirahat mingguan/libur resmi (PP 35 Pasal 26(2)); sektor/pekerjaan tertentu (UU 27 Pasal 116(4); PP 35 Pasal 30) | idem | idem | TERKONFIRMASI; apakah ayat 26(2) PP 35 masih berlaku penuh = BELUM PASTI (UU 27 tidak mengulangnya) |
| Syarat lembur | persetujuan pekerja + perintah tertulis/digital; sanksi administratif jika dilanggar | UU 27 Pasal 116(1)a-b, 117; PP 35 Pasal 28 | idem | TERKONFIRMASI |
| Pembagi upah sejam | 1/173 x upah sebulan | UU 27 Pasal 116(3), 125(5); PP 35 Pasal 32(2) | idem | TERKONFIRMASI |
| Komponen dasar | Upah pokok + tunjangan tetap (UU 27). PP 35 Pasal 32(3): pokok+tetap = 100%; Pasal 32(4): jika ada tunjangan tidak tetap dan pokok+tetap < 75% total, dasar = 75% total | UU 27 Pasal 116(3); PP 35 Pasal 32(3)-(4) | idem | TERKONFIRMASI teks; BELUM PASTI mana yang menang (lihat butir tidak pasti) |
| Struktur upah | upah pokok minimal 75% dari (pokok + tunjangan tetap) | UU 27 Pasal 150 | idem | TERKONFIRMASI |
| Upah harian | upah sebulan = upah sehari x 25 (6 hari) atau x 21 (5 hari) | PP 35 Pasal 33(1); PP 36 Pasal 17 (arah sebaliknya: upah sehari = upah sebulan / 25 atau / 21) | https://peraturan.go.id/files3/pp-no-36-tahun-2021_asli.pdf | TERKONFIRMASI |
| Upah satuan hasil | upah sebulan = rata-rata 12 bulan terakhir; jika < upah minimum, pakai upah minimum | PP 35 Pasal 33(2)-(3) | PP 35 | TERKONFIRMASI |
| Pengecualian jabatan | golongan jabatan tertentu (pemikir/perencana/pelaksana/pengendali, waktu kerja tak terbatas, upah lebih tinggi) tidak dibayar lembur; **harus diatur di PK/PP/PKB**, bila tidak diatur maka lembur wajib dibayar | PP 35 Pasal 27(2)-(5) | PP 35 | TERKONFIRMASI untuk PP 35; UU 27 tidak memuat ketentuan ini (BELUM PASTI masih berlaku) |
| Makan minum | min 1.400 kkal bila lembur >= 4 jam; tidak boleh diganti uang | PP 35 Pasal 29(1)c, (2) | PP 35 | TERKONFIRMASI (UU 27 tidak mengulang; BELUM PASTI) |
| Lembur "sebutan lain" | jika lebih baik dari PP, tetap berlaku | PP 35 Pasal 34 | PP 35 | TERKONFIRMASI |
| KEP.102/MEN/VI/2004 | dicabut; berlaku surut sejak 2 Feb 2021 | Permenaker 23/2021 Pasal 1 huruf f | https://www.peraturan.go.id/files/bn1257-2021.pdf | TERKONFIRMASI (primer) |

**Diserahkan ke kebijakan perusahaan (bisa dikonfigurasi):** golongan jabatan yang dikecualikan lembur (PK/PP/PKB); pelaksanaan jam kerja/shift (PP 35 Pasal 21(4); UU 27 Pasal 115(4)); skema lebih baik dari minimum; cara pencatatan daftar pelaksanaan lembur (PP 35 Pasal 28(2)-(3)); bentuk persetujuan (daftar bersedia lembur boleh).

**Yang tidak dapat dipastikan - Topik 2:** (i) konflik dasar upah sejam UU 27 Pasal 116(3) vs PP 35 Pasal 32(4) (75% total) dan apakah PP tetap dipakai; (ii) status Pasal 26(2), 27, 29 PP 35 setelah UU 27; (iii) PP lembur turunan UU 27 (Pasal 116(5)) belum ditemukan; (iv) pengecualian jenis/sifat pekerjaan libur resmi (Permen belum terbit). Saran konfigurasi: pembagi 173 dan basis pokok+tetap sebagai default, basis 75% sebagai opsi.

---

## 3. Pesangon dan hak PHK

**Ringkasan.** Tabel uang pesangon dan UPMK per masa kerja **tidak berubah** (UU 27/2026 Pasal 232 = PP 35 Pasal 40 = UU 13/2003 Pasal 156 versi Cipta Kerja; UU 27 menyebutnya "paling sedikit").
Uang penggantian hak: cuti tahunan belum diambil & belum gugur, ongkos pulang, hal lain di PK/PP/PKB (15% lama sudah tidak ada). Dasar upah: upah pokok + tunjangan tetap.
**Pengali per alasan PHK berubah** di UU 27/2026 Pasal 236-249 dibanding PP 35 Pasal 41-57; PHK karena "efisiensi" tidak lagi ada dalam daftar alasan UU 27 Pasal 231.
Pajak: PP 68/2009 (final 0/5/15/25%).

### 3a. Tabel nilai per masa kerja (Pasal 232 UU 27/2026 = Pasal 40 PP 35)

| Masa kerja (MK) | Uang pesangon (bulan upah) | MK | UPMK (bulan upah) |
|---|---|---|---|
| < 1 th | 1 | < 3 th | 0 |
| 1 - <2 | 2 | 3 - <6 | 2 |
| 2 - <3 | 3 | 6 - <9 | 3 |
| 3 - <4 | 4 | 9 - <12 | 4 |
| 4 - <5 | 5 | 12 - <15 | 5 |
| 5 - <6 | 6 | 15 - <18 | 6 |
| 6 - <7 | 7 | 18 - <21 | 7 |
| 7 - <8 | 8 | 21 - <24 | 8 |
| >= 8 | 9 | >= 24 | 10 |

Dasar: UU 27/2026 Pasal 232(2)-(3); PP 35/2021 Pasal 40(2)-(3). URL: https://peraturan.bpk.go.id/Download/425330/UU%20Nomor%2027%20Tahun%202026.pdf ; https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf. Keyakinan: TERKONFIRMASI (dua instrumen primer, tabel identik). Pengali hasil dikali tabel ini.

### 3b. Pengali per alasan (P = pesangon, K = UPMK, H = uang penggantian hak; angka = pengali atas tabel 3a)

| Alasan PHK | PP 35/2021 | UU 27/2026 (berlaku 28 Okt 2026) | Keyakinan |
|---|---|---|---|
| Merger/akuisisi, pekerja tidak bersedia lanjut | P1, K1, H (Pasal 41; pengambilalihan: Pasal 42(1)) | P1, K1, H (Pasal 236(1)) | TERKONFIRMASI |
| idem, pengusaha tidak bersedia menerima | P1, K1, H (Pasal 41) | **P2**, K1, H (Pasal 236(2)) | TERKONFIRMASI |
| Pengambilalihan, syarat kerja berubah, pekerja tidak mau | P0,5, K1, H (Pasal 42(2)) | tidak ada pasal terpisah (Pasal 231a/236) | TERKONFIRMASI absensi; BELUM PASTI efek |
| Efisiensi karena rugi | P0,5, K1, H (Pasal 43(1)) | **efisiensi tidak ada di daftar alasan Pasal 231** | TERKONFIRMASI absensi |
| Efisiensi cegah rugi | P1, K1, H (Pasal 43(2)) | idem tidak ada | idem |
| Tutup karena rugi terus-menerus 2 tahun | P0,5, K1, H (Pasal 44(1)) | P1, K1, H (Pasal 237) | TERKONFIRMASI |
| Tutup bukan karena rugi / keputusan pemilik tutup permanen | P1, K1, H (Pasal 44(2)) | P1, **K1,5**, H (Pasal 238) | TERKONFIRMASI |
| Force majeure tutup | P0,5, K1, H (Pasal 45(1)); tidak tutup P0,75 (Pasal 45(2)) | P1, K1, H (Pasal 239, tanpa pembedaan tutup) | TERKONFIRMASI |
| PKPU | rugi P0,5, K1, H; bukan rugi P1, K1, H (Pasal 46) | P1, K1, H (Pasal 240) | TERKONFIRMASI |
| Pailit | P0,5, K1, H (Pasal 47) | P1, K1, H (Pasal 240) | TERKONFIRMASI |
| Pengusaha berbuat (Pasal 36g / 231g) atas permohonan pekerja | P1, K1, H (Pasal 48) | **P2**, K1, H (Pasal 241(1)) | TERKONFIRMASI |
| Putusan: pengusaha tidak berbuat | H + uang pisah (Pasal 49) | H + uang pisah (Pasal 241(2)) | TERKONFIRMASI |
| Mengundurkan diri (tertulis 30 hari, tidak ikatan dinas, tetap bekerja) | H + uang pisah (Pasal 50) | H + uang pisah (Pasal 242) | TERKONFIRMASI |
| Mangkir >= 5 hari kerja, dipanggil 2x patut tertulis | H + uang pisah (Pasal 51) | H + uang pisah; "dikualifikasikan mengundurkan diri" (Pasal 243) | TERKONFIRMASI |
| Pelanggaran dengan SP1-SP3 | P0,5, K1, H (Pasal 52(1)) | **P1**, K1, H (Pasal 244) | TERKONFIRMASI |
| Pelanggaran bersifat mendesak | H + uang pisah, tanpa pemberitahuan (Pasal 52(2)-(3)) | tidak ada pasal terpisah ditemukan | BELUM PASTI |
| Ditahan 6 bulan, merugikan perusahaan | H + uang pisah (Pasal 54(1)) | H + uang pisah (Pasal 245(3)) | TERKONFIRMASI |
| Ditahan 6 bulan, tidak merugikan | K1, H (Pasal 54(2)) | K1, H (Pasal 245(4)) | TERKONFIRMASI |
| Bantuan keluarga selama ditahan | 25/35/45/50% upah untuk 1/2/3/>=4 tanggungan, maks 6 bulan | sama (Pasal 245(1)-(2)) | TERKONFIRMASI |
| Sakit berkepanjangan/cacat > 12 bulan | P2, K1, H (Pasal 55) | P2, **K2**, H (Pasal 246; pekerja yang mengajukan) | TERKONFIRMASI (angka dan terbilang konsisten) |
| Pensiun | **P1,75**, K1, H (Pasal 56) | **P2**, K1, H (Pasal 247) | TERKONFIRMASI |
| Meninggal dunia (ke ahli waris) | P2, K1, H (Pasal 57) | P2, K1, H (Pasal 249) | TERKONFIRMASI |
| Iuran pensiun pemberi kerja boleh diperhitungkan, selisih dibayar | Pasal 58 | Pasal 248 (diatur lain di PK/PP/PKB boleh) | TERKONFIRMASI |
| Usaha mikro/kecil | besaran sesuai kesepakatan (Pasal 59) | Pasal 250 | TERKONFIRMASI |
| Uang pisah | besaran di PK/PP/PKB | Pasal 233: bila tidak diatur "dapat ditetapkan paling sedikit 1 bulan upah"; yang lebih baik di PK/PP/PKB tetap berlaku | TERKONFIRMASI |
| Dana cadangan pesangon | tidak ada | Pasal 253: wajib, dikelola lembaga pemerintah, kecuali mikro/kecil; teknis lewat PP (belum terbit) | TERKONFIRMASI |

Pembayaran: skorsing selama sengketa tetap bayar upah (UU 27 Pasal 235).

### 3c. Dasar upah dan komponen

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Komponen upah pesangon/UPMK | upah pokok + tunjangan tetap (termasuk untuk keluarga); jika upah tanpa tunjangan, itu dasarnya; jika pokok + tunjangan tidak tetap, hanya pokok | UU 27 Pasal 234(1); PP 36 Pasal 66 | idem + https://peraturan.go.id/files3/pp-no-36-tahun-2021_asli.pdf | TERKONFIRMASI |
| Upah harian | upah sebulan = 30 x upah sehari | UU 27 Pasal 234(2); PP 36 Pasal 67(1)a | idem | TERKONFIRMASI |
| Upah satuan hasil | rata-rata 12 bulan terakhir; bila di bawah upah minimum, pakai upah minimum | UU 27 Pasal 234(3)-(4); PP 36 Pasal 67 | idem | TERKONFIRMASI |
| Uang penggantian hak | cuti tahunan belum diambil dan belum gugur; ongkos pulang pekerja dan keluarga; hal lain PK/PP/PKB | UU 27 Pasal 232(4); PP 35 Pasal 40(4) | idem | TERKONFIRMASI |
| Masa kerja | dihitung dari tanggal masuk (tidak ada definisi pembulatan hari ditemukan) | - | - | TIDAK DITEMUKAN |

### 3d. Pajak penghasilan atas pesangon

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Sifat | PPh 21 **final** atas pesangon yang dibayar sekaligus | PP 68/2009 Pasal 2(1) | https://peraturan.bpk.go.id/Download/36688/PP_No_68_2009.pdf | TERKONFIRMASI |
| Definisi pesangon | penghasilan, apa pun namanya, terkait berakhirnya masa kerja/PHK, **termasuk UPMK dan uang penggantian hak** | PP 68/2009 Pasal 1 angka 4 | idem | TERKONFIRMASI |
| "Sekaligus" | seluruh/sebagian dibayar dalam paling lama 2 tahun kalender | PP 68/2009 Pasal 2(2) | idem | TERKONFIRMASI |
| Tarif | 0% sampai Rp50 jt; 5% >50-100 jt; 15% >100-500 jt; 25% >500 jt (atas penghasilan bruto) | PP 68/2009 Pasal 4 | idem | TERKONFIRMASI |
| Bagian tahun ke-3 dan seterusnya | tarif Pasal 17(1)a atas bruto tahun itu, **tidak final**, jadi kredit pajak | PP 68/2009 Pasal 6 | idem | TERKONFIRMASI |
| Kewajiban pada tarif 0% | tetap hitung, potong, setor, lapor, beri bukti potong | PP 68/2009 Pasal 7(3) | idem | TERKONFIRMASI |
| Status PP 68/2009 | tidak diubah/dicabut (BPK: hanya mencabut PP 149/2000) | JDIH BPK | https://peraturan.bpk.go.id/Details/4994/pp-no-68-tahun-2009 | TERKONFIRMASI |
| Efek PP 58/2023 dan PMK 168/2023 | tidak menyebut pesangon (pencarian "pesangon" di kedua teks: 0 hasil); PMK 168 hanya mengatur penarikan manfaat pensiun saat masih pegawai | teks primer | idem | TERKONFIRMASI |
| Efek UU HPP | mengubah lapisan Pasal 17 (5/15/25/30/35), **tidak** mengubah lapisan pesangon PP 68; DDTC dan @kring_pajak menyatakan PP 68 masih rujukan | DDTC | https://news.ddtc.co.id/ada-uu-hpp-bagaimana-ketentuan-lapisan-tarif-pph-untuk-pesangon-36479 | BELUM PASTI (hanya snippet pencarian DDTC; konsisten dengan status BPK) |
| PTKP / TER pada pesangon | tidak dipakai (final atas bruto) | PP 68/2009 Pasal 2, 4 | idem | TERKONFIRMASI |

**Diserahkan ke kebijakan perusahaan (bisa dikonfigurasi):** uang pisah (nilai dan syarat); komponen "hal-hal lain" uang penggantian hak; pengakuan "gugur" cuti; perhitungan pensiun vs pesangon (Pasal 248(4) boleh diatur lain); pembayaran bertahap (jaga dalam 2 tahun kalender agar final); usaha mikro/kecil: kesepakatan.

**Yang tidak dapat dipastikan - Topik 3:** (i) mana yang dipakai sekarang untuk pengali P0,5/P0,75/P1,75 PP 35, karena UU 27 Pasal 310 hanya mempertahankan pasal PP yang tidak bertentangan, tanpa daftar; saran: tabel pengali **dapat dikonfigurasi per alasan, default mengikuti UU 27 Pasal 236-249** (UU lebih tinggi dan berlaku sejak 28 Okt 2026), PP 35 untuk alasan yang tidak diatur UU (pelanggaran mendesak); (ii) PHK efisiensi masih boleh atau tidak; (iii) PP pelaksana Pasal 252 dan dana cadangan Pasal 253 belum terbit; (iv) apakah PHK yang dimulai sebelum 28 Okt 2026 memakai tabel lama (tidak ada ketentuan peralihan pesangon; Pasal 302-309 hanya alih daya, K3, lembaga).

---

## 4. Karyawan masuk/keluar di tengah bulan

**Ringkasan.** Peraturan **tidak mengharuskan** rumus proporsional upah bulan parsial. Yang ada: prinsip "tidak bekerja tidak dibayar" dan pembagi **hanya untuk upah yang ditetapkan harian** (25 / 21).
Pembagi kalender vs hari kerja untuk gaji bulanan, serta iuran BPJS bulan masuk/keluar, tidak diatur tegas (hanya sebagian). PPh 21 diatur rinci: Masa Pajak boleh "bagian dari bulan", TER dipakai sampai bulan sebelum Masa Pajak Terakhir, dan ada perhitungan ulang pada bulan berhenti.

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Upah tidak dibayar jika tidak masuk/tidak bekerja (kecuali berhalangan, kegiatan lain, istirahat/cuti, pengusaha tidak mempekerjakan) | prinsip no work no pay | PP 36 Pasal 40(1)-(2); UU 27 Pasal 149(1)-(2) | https://peraturan.go.id/files3/pp-no-36-tahun-2021_asli.pdf ; UU 27 | TERKONFIRMASI |
| Upah sehari bila upah ditetapkan harian | upah sebulan / 25 (6 hari) atau / 21 (5 hari) | PP 36 Pasal 17 | idem | TERKONFIRMASI |
| Pembagi untuk gaji bulanan masuk/keluar tengah bulan | tidak ada aturan; 25/21/30/jumlah hari kalender semua tidak diwajibkan | PP 36; UU 27 | - | TIDAK DITEMUKAN |
| Upah bila bekerja kurang dari sebulan | tidak ada pasal khusus; berlaku prinsip Pasal 40 dan jaminan upah minimum (Pasal 23(3): dilarang membayar di bawah upah minimum bulanan) | PP 36 Pasal 23(3), 40 | idem | TIDAK DITEMUKAN aturan prorata; BELUM PASTI apakah upah minimum diprorata untuk bulan parsial |
| Periode pembayaran | harian/mingguan/bulanan; jangka waktu bayar tidak lebih dari 1 bulan | PP 36 Pasal 55(3)-(4) | idem | TERKONFIRMASI |
| Upah per jam | hanya pekerja paruh waktu; formula upah sebulan / 126 sebagai batas bawah | PP 36 Pasal 16 | idem | TERKONFIRMASI |
| Pasal 23-27 PP 36 | itu aturan **upah minimum** (bukan prorata) | PP 36 Pasal 23-27; diubah PP 51/2023 dan PP 49/2025 (hanya formula upah minimum) | https://www.peraturan.go.id/files/pp-no-49-tahun-2025.pdf | TERKONFIRMASI |
| Hak PHK saat keluar | uang penggantian hak: cuti belum diambil dan belum gugur, dll. | UU 27 Pasal 232(4) | UU 27 | TERKONFIRMASI |
| PPh 21: Masa Pajak | satu bulan kalender **atau bagian dari bulan** | PMK 168 Pasal 1 angka 17 | https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf | TERKONFIRMASI |
| PPh 21: masuk tengah tahun (subjek pajak sudah ada sejak awal tahun, mis. WNI) | TER Jan.. atas bruto bulan itu; Desember tarif Pasal 17 atas penghasilan selama bekerja; **PTKP setahun penuh** tanpa disetahunkan; biaya jabatan maks Rp500.000 x bulan bekerja | PMK 168 Lampiran I.2 angka 6a; contoh Tuan B (masuk 1 Sep 2024) | idem | TERKONFIRMASI |
| PPh 21: kewajiban pajak subjektif baru mulai setelah Januari / berakhir sebelum Desember (mis. WNA datang/pergi) | penghasilan neto **disetahunkan**, pajak dikali bulan/12; PTKP setahun | PMK 168 Pasal 15(3); Lampiran I.2 angka 6c; contoh Tuan C (12/4) dan Tuan E | idem | TERKONFIRMASI |
| PPh 21: berhenti di tengah tahun | Masa Pajak Terakhir = bulan berhenti; hitung ulang pajak setahun/bagian tahun (Pasal 17) dikurangi yang sudah dipotong; kelebihan dikembalikan paling lambat akhir bulan berikutnya | PMK 168 Pasal 15(1)b, Lampiran I.2 angka 7; contoh Tuan D (berhenti 1 Sep 2024, Masa Terakhir Agustus) | idem | TERKONFIRMASI |
| PTKP pegawai masuk tengah tahun | status awal tahun kalender; pengecualian hanya untuk yang baru datang dan menetap di Indonesia (awal bulan kedatangan) | PMK 168 Pasal 9(4)-(5) | idem | TERKONFIRMASI; status pegawai baru yang menikah setelah Januari: BELUM PASTI (tidak diulas) |
| Pindah kerja dalam tahun yang sama | penghasilan dari pemberi kerja sebelumnya digabung via bukti potong A1 (contoh Tuan D di PT W lalu PT AB) | PMK 168 Lampiran I.2.2.2 | idem | TERKONFIRMASI |
| BPJS Ketenagakerjaan (JP): iuran bulan masuk | iuran pertama dibayar **lunas untuk bulan iuran saat pekerja mulai menjadi peserta**; daftarkan pekerja baru paling lama 30 hari sejak mulai bekerja; iuran bulanan paling lambat tgl 15 bulan berikutnya, denda 2%/bulan | Peraturan BPJS Ketenagakerjaan 5/2015 Pasal 2(2), 20(3)-(4), 21 | https://www.peraturan.go.id/files/bn1769-2015.pdf | BELUM PASTI (instrumen 2015 untuk JP; belum dicek penggantinya; berlaku untuk semua program per Pasal 20(4) "seluruh jenis program") |
| BPJS Kesehatan | pemberi kerja memungut dan menyetor iuran paling lambat tgl 10 setiap bulan | Perpres 82/2018 Pasal 39(1) | https://peraturan.bpk.go.id/Download/254897/Perpres%20Nomor%2082%20Tahun%202018.pdf | TERKONFIRMASI (teks 2018; diubah Perpres 75/2019, 64/2020, 59/2024: BELUM PASTI isi pasal masa kini) |
| BPJS: iuran bulan keluar (pekerja berhenti tengah bulan) | tidak ditemukan aturan prorata maupun pembebasan | - | - | TIDAK DITEMUKAN |

**Diserahkan ke kebijakan perusahaan (bisa dikonfigurasi):** metode prorata gaji bulan parsial (kalender / hari kerja 21 atau 25 / tetap 30) dan pembulatan; komponen tunjangan yang ikut diprorata; tanggal pembayaran gaji akhir; pembebanan iuran BPJS bulan masuk/keluar (full month vs prorata) selama mengikuti ketentuan BPJS; upah minimum sebagai batas bawah bulan penuh.

**Yang tidak dapat dipastikan - Topik 4:** (i) rumus prorata wajib (tidak ada); (ii) iuran BPJS bulan keluar dan konfirmasi aturan terkini bulan masuk untuk JHT/JKK/JKM/JKN; (iii) apakah prorata di bawah upah minimum bulanan melanggar PP 36 Pasal 23(3).

---

## 5. Tambahan singkat

### 5a. Batas potongan upah untuk utang/cicilan

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Jenis potongan yang boleh | denda; ganti rugi; uang muka upah; sewa rumah/barang perusahaan; **utang atau cicilan utang**; kelebihan pembayaran upah | PP 36 Pasal 63(1) | https://peraturan.go.id/files3/pp-no-36-tahun-2021_asli.pdf | TERKONFIRMASI |
| Syarat | denda/ganti rugi/uang muka: sesuai PK/PP/PKB; sewa dan **utang/cicilan: kesepakatan atau perjanjian tertulis**; kelebihan bayar: tanpa persetujuan | PP 36 Pasal 63(2)-(4) | idem | TERKONFIRMASI |
| Batas | "Jumlah keseluruhan pemotongan Upah sebagaimana dimaksud dalam Pasal 63 **paling banyak 50% dari setiap pembayaran Upah yang diterima Pekerja/Buruh**" | PP 36 Pasal 65 | idem | TERKONFIRMASI (kutipan dari teks primer) |
| Pihak ketiga | hanya dengan surat kuasa pekerja yang dapat ditarik; kecuali kewajiban ke negara dan iuran jaminan sosial | PP 36 Pasal 64 | idem | TERKONFIRMASI |
| Dasar "upah" | per pembayaran upah yang diterima (bukan upah pokok); upah = imbalan uang termasuk tunjangan | PP 36 Pasal 65; UU 27 Pasal 1 angka 36 | idem | TERKONFIRMASI |
| Perubahan | Pasal 63-65 tidak diubah PP 51/2023 maupun PP 49/2025 (daftar pasal yang diubah: s.d. 35, 49, 69, 71, 81A-C); UU 27 tidak memuat aturan potongan, sehingga PP 36 berlaku (Pasal 310) | teks PP 51/2023, PP 49/2025 | https://peraturan.go.id/files/pp-no-51-tahun-2023.pdf | TERKONFIRMASI |
| Apakah PPh/iuran BPJS ikut dalam 50% | Pasal 65 hanya merujuk potongan Pasal 63; PPh dan iuran wajib bukan item Pasal 63 | tafsir teks | - | BELUM PASTI |

### 5b. Pemutihan/penghapusan utang karyawan: apakah penghasilan kena pajak bagi karyawan?

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Pembebasan utang umum | "keuntungan karena pembebasan utang, kecuali sampai dengan jumlah tertentu yang ditetapkan dengan PP" adalah objek PPh; Penjelasan: pembebasan utang dianggap penghasilan bagi yang semula berutang | UU PPh Pasal 4(1) huruf k (dikutip DDTC) | https://news.ddtc.co.id/berita/nasional/1806784/catat-keuntungan-karena-pembebasan-utang-termasuk-objek-pph | BELUM PASTI (satu sumber sekunder; teks UU tidak dibaca langsung) |
| Pengecualian | debitur kecil (KUT, KUR, KPR sangat sederhana) lewat PP; nomor PP dan ambang tidak ditemukan | idem | idem | TIDAK DITEMUKAN |
| Ketentuan khusus utang karyawan ke pemberi kerja | **Tidak ada ketentuan eksplisit** yang ditemukan; PMK 168 Pasal 5(1)a, (2) menyebut penghasilan pegawai tetap "dengan nama dan dalam bentuk apa pun, termasuk natura dan/atau kenikmatan" | PMK 168 Pasal 5 | https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf | TIDAK DITEMUKAN (ketentuan eksplisit); tafsir bahwa dipotong PPh 21 = BELUM PASTI |

Implikasi: perlakukan sebagai kemungkinan penghasilan pegawai pada bulan penghapusan (masuk bruto TER bulan itu) sampai ada konfirmasi konsultan pajak; flag dapat dikonfigurasi. Sisi perusahaan: penghapusan piutang tak tertagih diatur UU PPh Pasal 6(1)h (syarat tambahan), di luar lingkup payroll.

### 5c. Cuti tahunan, saldo negatif, cuti sakit

| Aturan | Nilai | Dasar hukum | URL | Keyakinan |
|---|---|---|---|---|
| Cuti tahunan | paling sedikit 12 hari kerja **setelah bekerja 12 bulan terus-menerus**; cuti bersama pemerintah tidak mengurangi cuti tahunan; pelaksanaan diatur PK/PP/PKB | UU 27 Pasal 118(5)-(7); (PP 35 tidak mengatur cuti tahunan) | UU 27 | TERKONFIRMASI |
| Upah saat cuti/istirahat | upah penuh | UU 27 Pasal 123(1); PP 36 Pasal 40(2)c, (5) | idem | TERKONFIRMASI |
| Istirahat panjang | 30 hari kalender setelah 5 tahun berturut-turut atau kelipatannya (UU 27 memuatnya sebagai kewajiban; PP 35 Pasal 35 sebelumnya hanya "perusahaan tertentu"); mengambilnya meniadakan cuti tahunan tahun itu | UU 27 Pasal 118(2)c, (4) | UU 27 | TERKONFIRMASI teks; BELUM PASTI penerapan (PP pelaksana belum ada) |
| Saldo cuti negatif (ambil cuti melebihi hak) | **tidak diatur**; hari melebihi saldo secara umum tunduk pada "tidak bekerja tidak dibayar"; memotong upah untuk cuti yang sudah terlanjur dibayar memerlukan perjanjian tertulis dan tunduk batas 50% | UU 27 Pasal 149(1); PP 36 Pasal 40(1), 63(1)e, (3), 65 | idem | TIDAK DITEMUKAN aturan khusus; sisanya TERKONFIRMASI sebagai penerapan pasal |
| Cuti gugur/hangus, carry over, akrual bulanan | **tidak diatur** (hanya disebut "belum diambil dan belum gugur") | UU 27 Pasal 232(4)a | UU 27 | TIDAK DITEMUKAN (diserahkan ke PK/PP/PKB) |
| Cuti sakit, upah bertingkat | 4 bulan pertama 100%; 4 bulan kedua 75%; 4 bulan ketiga 50%; bulan selanjutnya 25% sampai PHK; sakit harus menurut keterangan dokter | UU 27 Pasal 149(2)a, (3) dan Penjelasan; PP 36 Pasal 41(1) | idem | TERKONFIRMASI |
| Sakit > 12 bulan | dasar PHK | UU 27 Pasal 231m; PP 35 Pasal 36m | idem | TERKONFIRMASI |
| Haid | tidak wajib bekerja paling lama 2 hari bila sakit dan memberitahu; upah dibayar | UU 27 Pasal 120, 149(2)b; PP 36 Pasal 41(2) | idem | TERKONFIRMASI |
| Cuti lain berupah | menikah 3 hari; menikahkan/khitan/baptis anak 2 hari; istri melahirkan/keguguran 2 hari (UU 27 + paling lama 3 hari berikutnya); keluarga inti meninggal 2 hari; anggota serumah meninggal 1 hari | UU 27 Pasal 149(4); PP 36 Pasal 41(3) | idem | TERKONFIRMASI |
| Cuti melahirkan | paling singkat 3 bulan, dapat diperpanjang 3 bulan dengan surat dokter; upah penuh 3 bulan pertama dan bulan keempat, 75% bulan kelima-keenam; keguguran 1,5 bulan | UU 27 Pasal 121, 123(2)-(3) | UU 27 | TERKONFIRMASI (OCR; rincian bulan ke-4 dan 75% dari teks yang berisik, sebaiknya dicek ulang) |

**Diserahkan ke kebijakan perusahaan (bisa dikonfigurasi):** tanggal timbul hak cuti (setelah 12 bulan vs akrual bulanan), carry over dan masa hangus, batas saldo negatif atau cuti di muka, cara potong bila saldo minus, jenis cuti tambahan, besaran uang pisah.

**Yang tidak dapat dipastikan - Topik 5:** nomor PP dan ambang pembebasan utang kecil; perlakuan PPh 21 atas penghapusan pinjaman karyawan; apakah PPh/BPJS dihitung dalam batas 50%; ketentuan hangus cuti.

---

## Lampiran: tautan sumber utama

- UU 27/2026 (PDF, 176 hlm): https://peraturan.bpk.go.id/Download/425330/UU%20Nomor%2027%20Tahun%202026.pdf (halaman: https://peraturan.bpk.go.id/Details/359755/uu-no-27-tahun-2026-pelindungan-ketenagakerjaan)
- PP 35/2021: https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf
- PP 36/2021: https://peraturan.go.id/files3/pp-no-36-tahun-2021_asli.pdf ; PP 51/2023: https://peraturan.go.id/files/pp-no-51-tahun-2023.pdf ; PP 49/2025: https://www.peraturan.go.id/files/pp-no-49-tahun-2025.pdf
- Permenaker 23/2021: https://www.peraturan.go.id/files/bn1257-2021.pdf
- PP 58/2023: https://jdih.kemenkeu.go.id/download/e47c3fc4-a912-4bf1-bcad-335fee3f71f8/2023pp058.pdf ; PMK 168/2023: https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf
- PMK 101/2016 (abstrak): https://jdih.kemenkeu.go.id/api/download/abtrak/2016/101~PMK.010~2016Per.pdf ; Buku DJP PPh 21/26: https://static.pajak.go.id/download/kalkulator/Buku_PPh2126_Release_20240108.pdf
- PP 68/2009: https://peraturan.bpk.go.id/Download/36688/PP_No_68_2009.pdf
- Peraturan BPJS TK 5/2015: https://www.peraturan.go.id/files/bn1769-2015.pdf ; Perpres 82/2018: https://peraturan.bpk.go.id/Download/254897/Perpres%20Nomor%2082%20Tahun%202018.pdf


---

# Lampiran B: Keadaan kode dan rancangan pengaturan klien

# Keadaan Kode Saat Ini dan Rancangan Pengaturan oleh Klien

Riset read-only atas `/home/rivael/Documents/Free/Next/Payroll/SIstem-payroll` (Go + chi + PostgreSQL; Next.js). Tidak ada file proyek atau data yang diubah; database hanya dibaca dengan SELECT. Tanggal acuan 2026-11-29, cabang `feat/payroll-loans-audit-hardening`. Path relatif ke `backend/internal/` kecuali disebut lain.

Penanda: **[TERBUKTI]** dari kode atau SELECT, **[DUGAAN]** kesimpulan yang belum dijalankan. Nilai angka regulasi tidak diusulkan di sini; tempatnya diberi tanda `NILAI RESMI DARI RISET REGULASI`.

## 0. Pola yang sudah ada dan akan dipakai ulang

| Kode | Pola | Cocok untuk | Bukti |
|---|---|---|---|
| M1 | `company_settings` + registri `settings.Definitions` (tipe, min, maks, label Indonesia, audit `UPDATE_SETTINGS`). Satu nilai per perusahaan, tanpa tanggal efektif. UI otomatis dari definisi. | Kebijakan skalar perusahaan | `domain/settings/settings.go:36-76`, `delivery/http/handlers_settings.go:60-95`, UI `frontend/src/components/app/settings/parameters-tab.tsx` |
| M2 | Kolom kebijakan per jenis (`loan_products`, `leave_types`, `pay_components`) dan dokumen menyalin nilainya (`loans.rules_snapshot`). | Kebijakan yang berbeda per jenis | `loan_products` (kolom `max_postpone_months`, `penalty_*`, `early_repayment`), `handlers_loan_book.go:49-70` |
| M3 | Rule set global berversi `effective_start`, append-only (trigger `rule_tables_append_only`), dipilih lewat tanggal akhir periode; izin `tax.rules.manage` (Super Admin). | Nilai hukum yang berubah karena regulasi | `migrations/059`, `064`, `delivery/http/rules_store.go:70-120` |
| M4 | `approval_workflows` + `approval_workflow_steps` (departemen, `min_amount`, langkah per peran atau pengguna); rantai disalin ke rekaman saat diajukan (`recruitment_approvals`); pemilih `SelectWorkflow(all, dept, amount)`; pengaju tidak boleh memutuskan langkahnya sendiri. Kini `CHECK kind IN ('requisition','offer')`. | Persetujuan bertingkat berdasar nominal | `migrations/028`, `handlers_workflows.go:20-45,252-262` |

Fakta penting: `company_settings` di `payroll_db` kosong (tidak ada satu pun override). Seluruh perilaku sekarang adalah nilai bawaan registri. `payroll_periods` tidak punya trigger, sedangkan `payroll_items`, `payroll_runs`, `payslips` dijaga `payroll_history_guard` saat periode `locked/paid` (`migrations/057`).

---

## 1. Lembur

### A. Cara kerja sekarang

1. **Pengajuan**: karyawan lewat portal, `HandleSubmitRequest` (`handlers_approvals.go:208-262`). Validasi hanya `0 < jam <= 24` (baris 233-236). Tidak ada batas jam per hari atau pekan, tidak ada pengecekan sudah ada absensi atau jadwal.
2. **Persetujuan**: `HandleDecideRequest` (`handlers_approvals.go:326-420`) memakai `approval.CanDecide` (`domain/approval/approval.go:28-41`): `approvals.decide_all`, atau `approvals.decide_team` bila pemohon bawahan langsung (`supervisor_mappings`). `decide_money` hanya reimbursement dan pinjaman, jadi **lembur tidak pernah disetujui Finance**. Satu langkah, tanpa ambang nominal. Diri sendiri tidak boleh memutuskan.
3. **Nominal dihitung saat sinkron, bukan saat disetujui**: `HandleSyncPeriodInputs` (`handlers_payroll_inputs.go:197-285`) menarik `employee_requests` berstatus approved yang `request_date` jatuh di periode, menghitung lewat `overtime.Calculate`, lalu menulis `variable_inputs` (`source='request'`, unik per `source_ref_id`, jadi sekali tarik tidak berubah walau pengaturan diubah kemudian).
4. **Dasar upah**: `SELECT base_salary FROM salary_structures ... effective_start_date <= tanggal_pengajuan` (`handlers_payroll_inputs.go:253-254`). **Hanya gaji pokok**. Komentar tipe `Result.WageBase` menyebut "Base Salary + Fixed Allowances" (`domain/overtime/overtime.go:47`), jadi kode dan niat berbeda **[TERBUKTI]**.
5. **Rumus** (`overtime.go:54-115`): upah sejam = dasar / pembagi; satu pengajuan = satu hari. Hari kerja: jam 1 x `workday_first_hour`, sisa x `workday_next_hours`. Hari istirahat: 8 jam pertama, jam ke-9, jam ke-10 dst. dengan tiga pengali. Pembulatan sekali di akhir per pengajuan.
6. **Hari kerja vs libur**: `DayTypeFor(date, saturdayIsRest)` (`overtime.go:117-129`) hanya melihat Minggu dan (opsional) Sabtu. Komentar baris 118: "National holidays are not considered here". Sinkron memanggil fungsi ini langsung (`handlers_payroll_inputs.go:258`) sehingga **hari libur nasional di hari kerja diperlakukan sebagai hari kerja biasa (pengali lebih rendah)** **[TERBUKTI]**. Padahal `workdayCalendar` untuk potongan cuti dan absensi sudah memeriksa tabel `holidays` (`handlers_payroll_calc_data.go:78-99`).
7. **5 vs 6 hari kerja**: hanya satu bool `overtime.saturday_is_rest_day`. Batas jam per tingkat (1 / 8 / 9 / 10+) hardcode di `overtime.go:84-105` dan hanya cocok untuk satu pola pekan; pola 6 hari tidak bisa dinyatakan (DYN-05 di audit).

### Hardcode vs sudah pengaturan

| Butir | Status | Lokasi |
|---|---|---|
| Pembagi 173 | Setting `payroll.overtime_hourly_divisor`, min 100 maks 300 (rentang jauh lebih longgar dari angka hukum) | `settings.go:37` |
| 5 pengali | Setting `overtime.*` (1 sampai 10) | `settings.go:41-45` |
| Sabtu hari istirahat | Setting bool | `settings.go:39` |
| Batas jam tiap tingkat | **Hardcode** | `overtime.go:84-105` |
| Batas jam per hari/pekan | **Tidak ada** | `handlers_approvals.go:233` hanya 0 sampai 24 |
| Dasar upah | **Hardcode** `base_salary` saja | `handlers_payroll_inputs.go:253` |
| Libur nasional | **Tidak dipakai** pada penentuan pengali | `overtime.go:118`, `handlers_payroll_inputs.go:258` |
| Kelayakan lembur per karyawan | **Tidak ada** (semua yang punya akun portal) | - |
| Salinan nilai bawaan | Tiga tempat (`DefaultConfig` di `overtime.go:28`, `settings.go`, fallback `pick`) | - |
| Jalur manual | `HandleAddPeriodInput` menerima kode `OVERTIME` dari pemegang `payroll.inputs` tanpa pengajuan atau persetujuan, batas hanya `maxSalary` | `handlers_payroll_inputs.go:100-150` |

### B. Rancangan yang diusulkan

Pemisahan: **struktur tingkat dan batas hukum** = rule set global berversi (M3); **pilihan perusahaan** = setting (M1); **angka yang dipakai tersalin ke baris input** (prinsip dokumen menyalin nilai).

| Elemen | Kunci / skema | Tipe, bawaan, min-maks | Versi efektif | Izin | UI | Dampak ke perhitungan | Risiko regresi | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Pola pekan | Setting `payroll.work_week_days` (menggantikan `overtime.saturday_is_rest_day`; migrasi nilai: true -> 5, false -> 6) | Int, bawaan 5, pilihan 5 atau 6 (Min 5 Max 6) | Tidak (cukup audit; nilai tersalin ke input) | `settings.manage` (ada) | Setup Payroll > Parameter perhitungan, grup "Lembur" | `DayTypeFor`, `workdayCalendar`, `isWorkday`, dan hitung hari kerja cuti memakai satu sumber | Sedang: lima tempat membaca kunci lama (`handlers_attendance.go:63`, `handlers_payroll_calc_data.go:95`, `handlers_payroll_inputs.go:246`); cuti `CountWorkingDays` hardcode Sabtu-Minggu (`domain/leave/leave.go:58`) harus ikut | M |
| Struktur tingkat lembur | Tabel `overtime_rule_versions(effective_start date PK, hourly_divisor int, max_hours_per_day numeric(4,1), max_hours_per_week numeric(5,1))` dan `overtime_rule_tiers(effective_start, work_week_days smallint, day_kind text CHECK IN ('workday','rest_day','short_rest_day'), from_hour numeric(4,1), to_hour numeric(4,1) NULL, multiplier numeric(4,2), PK(effective_start, work_week_days, day_kind, from_hour))`. Trigger append-only yang sama dengan 059. Awal diisi dengan nilai kode sekarang (5 hari) agar perilaku tidak berubah. | Isi: `NILAI RESMI DARI RISET REGULASI` | Ya, dipilih lewat tanggal akhir periode atau `request_date` | `tax.rules.manage` (Super Admin; berlaku semua perusahaan). Pertimbangkan ganti nama jadi `statutory.rules.manage` | Setup Payroll > Tarif regulasi (`rates-tab.tsx`) | `overtime.Calculate` menerima tabel tingkat, bukan if-else; pengali per perusahaan di setting dihapus atau jadi "tambahan di atas ketentuan" | Tinggi bila tidak ada tes pembanding: tulis dulu tes yang membekukan hasil lama untuk 5 hari | L |
| Pengali di atas ketentuan (opsional) | Setting `overtime.company_multiplier_floor` (Decimal, bawaan 1.0, min 1, maks 10): hasil = max(tingkat resmi x ..., ...) hanya bila bisnis meminta | Ditunda sampai diminta | - | `settings.manage` | Setup Payroll | - | - | S |
| Pembagi 173 | Pindah ke `overtime_rule_versions.hourly_divisor`; hapus setting `payroll.overtime_hourly_divisor` atau batasi 1 nilai (lihat bagian 8) | `NILAI RESMI DARI RISET REGULASI` | Ya | idem | idem | Kunci lama di `company_settings` perlu diabaikan seperti DYN-02 untuk BPJS | Sedang | S |
| Dasar upah | Kolom `pay_components.is_overtime_base boolean NOT NULL DEFAULT false` (pola `is_bpjs_base`/`is_taxable`); `BASE` selalu ikut. Dasar = `base_salary` + tunjangan tetap berflag pada tanggal efektif (`loadAllowancesOn`) | Bawaan: kepatuhan hukum diputuskan di riset regulasi | Mengikuti `salary_structures.effective_start_date` | `compensation.manage` (ada, kelola komponen) | Halaman komponen kompensasi | Nilai lembur naik bagi yang punya tunjangan tetap; hanya berlaku untuk tarikan baru | Sedang: perubahan angka uang, butuh persetujuan pemilik produk sebelum aktif; sertakan anomali `OVERTIME_BASIS_CHANGED` | M |
| Batas jam | Pada versi aturan (batas hukum) + setting perusahaan lebih ketat: `overtime.max_hours_per_day` (Decimal, bawaan 0 = ikut aturan, 0-24) dan `overtime.max_hours_per_week` (0-84). Tegakkan saat pengajuan (tolak) dan saat sinkron (anomali) | Maks efektif = min(aturan, perusahaan) | Aturan ya, setting tidak | `settings.manage` | Setup Payroll | Pengajuan baru bisa ditolak: tampilkan pesan Indonesia | Rendah | M |
| Hari libur | Gunakan `holidays` (data, sudah ada) di `DayTypeFor` -> fungsi `DayKind(date, workWeekDays, isHoliday)`; libur nasional = hari istirahat | - | - | - | - | Mengubah nominal lembur di hari libur nasional (naik); data lama tidak berubah karena input unik | Sedang: ubah angka; umumkan | S |
| Kelayakan | Kolom `employee_profiles.overtime_eligible boolean NOT NULL DEFAULT true`; pengajuan ditolak bila false. Kriteria hukum jabatan yang tidak berhak lembur: `NILAI RESMI DARI RISET REGULASI` | Bool | Tidak | `employees.manage` | Profil karyawan | Menolak pengajuan lembur | Rendah | S |
| Rincian di input | Kolom `variable_inputs.calc_basis jsonb` (dasar upah, pembagi, tingkat, tanggal efektif aturan, jam). Mengganti catatan teks "Lembur disetujui" | JSON | Salinan | - | Detail input periode | Audit dan sengketa slip | Rendah | S |
| Persetujuan nominal | Lihat bagian 4 (`approval_thresholds`, jenis `overtime`) | - | - | - | - | - | - | - |

Catatan arsitektur: jalur manual `OVERTIME` di `HandleAddPeriodInput` melewati persetujuan. Pilihan: hapus `OVERTIME` dari `inputComponents` (`handlers_payroll_inputs.go:18`) atau wajibkan alasan dan ambang bagian 4. Rekomendasi: tetap boleh tetapi lewat ambang yang sama dan wajib alasan.

---

## 2. Pesangon dan penyelesaian offboarding

### A. Cara kerja sekarang

- **Hanya tampilan, tidak masuk payroll [TERBUKTI]**. `HandleGetOffboarding` (`handlers_offboarding.go:73-146`) menghitung `offboarding.CalculateSeverance` lalu mengembalikan JSON `settlement`/`severance`; tidak ada tabel penyelesaian, tidak ada `variable_inputs`, tidak ada persetujuan, tidak ada tanda dibayar. `HandleCompleteOffboarding` (`:250-333`) hanya memeriksa daftar tugas dan pinjaman aktif, lalu `is_active=false` untuk snapshot master, kontrak ditutup (`end_date`), akun dinonaktifkan, pengajuan pending dibatalkan.
- **Dasar upah**: `base_salary` terbaru tanpa filter tanggal, `ORDER BY effective_start_date DESC LIMIT 1` (`handlers_offboarding.go:100-101`), jadi struktur bergaji dengan tanggal efektif di masa depan bisa terpilih. Hanya gaji pokok; tunjangan tetap tidak ikut (FIN-24).
- **Alasan PHK**: formulir menerima `resign, termination, contract_end, retirement, other` (`:161`). Fungsi (`domain/offboarding/offboarding.go:113-153`) juga mengenal `sp3`, `efficiency_loss/efisiensi`, `deceased/meninggal` yang **tidak dapat dicapai dari API**. `other` jatuh ke `default` pengali 1,0 untuk pesangon dan UPMK, yaitu PHK penuh, padahal jenis ini bebas isi. `termination` dipetakan ke aturan SP3 (0,5 dan 1,0).
- **Tabel hukum** (UP per tahun, UPMK, pengali per alasan) berupa `switch` di Go, nilai dan kutipan pasal tertanam di `offboarding.go:70-153`. Tidak membawa versi aturan di hasil.
- **Kompensasi PKWT** (`contract_end`): `bulan/12 x upah`, dihitung untuk semua `contract_end` tanpa memeriksa jenis kontrak (`employment_contracts`: pkwt atau pkwtt) (`offboarding.go:120-127`).
- **Uang cuti**: jumlah saldo ledger dari **semua jenis cuti berbayar** (`handlers_offboarding.go:107-108`, termasuk SICK negatif dan melahirkan) dibagi `payroll.unpaid_leave_divisor` (21) (`:126`); tidak ada penanda jenis cuti mana yang boleh dicairkan.
- **Pinjaman**: hanya `CanComplete` menolak bila masih ada pinjaman aktif (`offboarding.go:11-21`); tidak ada opsi memotong pesangon untuk melunasi.

### Yang hilang dibanding praktik umum

1. Dokumen penyelesaian tersimpan (baris per komponen, status, pemberi persetujuan, salinan nilai dan versi aturan).
2. Gaji bulan terakhir prorata dan THR proporsional untuk yang keluar sebelum hari raya (aturan: `NILAI RESMI DARI RISET REGULASI`).
3. Potongan pinjaman dan klaim yang tertunda, refund sisa potongan.
4. Pajak penghasilan atas pesangon (tarif khusus); tidak ada kode sama sekali. Sumber aturan: riset regulasi.
5. Aliran uang: nilai penyelesaian masuk periode payroll atau transfer terpisah, dan tanda "dibayar".
6. Pembatalan bila offboarding dibatalkan setelah penyelesaian disetujui.
7. Bukti pemisahan tugas (siapa menghitung, siapa menyetujui).

### B. Rancangan yang diusulkan

| Elemen | Kunci / skema | Tipe, bawaan | Versi efektif | Izin | UI | Dampak | Risiko | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Dokumen penyelesaian | Tabel `offboarding_settlements(id, company_id, offboarding_id UNIQUE, status CHECK IN ('draft','approved','paid','cancelled'), wage_basis bigint, wage_basis_components jsonb, rule_version text, prepared_by, approved_by, approved_at, period_id NULL, created_at)` dan `offboarding_settlement_lines(id, settlement_id, code text, label text, kind CHECK IN ('earning','deduction'), amount bigint CHECK (amount > 0), taxable bool, source text, note)`. Append-only setelah `approved` (trigger gaya `payroll_history_guard`). Uang bigint rupiah. | Status awal `draft` | Salinan versi aturan di `rule_version` | Baru `offboarding.settlement.approve`; buat dan ubah draf dengan `offboarding.manage`. Pemisahan: penyiap tidak boleh menyetujui (pola `requireDifferentActor`) | Halaman detail offboarding: tab "Penyelesaian" | Mengganti `settlement` JSON tampilan; `Complete` mewajibkan status minimal `approved` bila setting `offboarding.require_settlement` aktif | Rendah (fitur baru, tidak mengubah perhitungan lama) | L |
| Masuk payroll | Saat disetujui, baris menjadi `variable_inputs` (`source='settlement'`, `source_ref_id=line.id`) pada periode yang memuat `last_working_date`; komponen baru `pay_components` `SEVERANCE`, `LEAVE_PAYOUT` (seed per perusahaan seperti `011_bonus_runs.sql`) dengan flag pajak `NILAI RESMI DARI RISET REGULASI` | - | - | `payroll.inputs` | - | Memerlukan perubahan engine: komponen khusus di luar TER bulanan (PPh pesangon) | Tinggi karena pajak; kerjakan setelah riset regulasi | L |
| Dasar upah pesangon | Setting `severance.wage_basis` (Text pilihan: `base` atau `base_plus_fixed`), bawaan = hasil riset regulasi. Memakai flag `pay_components.is_fixed` yang sudah ada | `NILAI RESMI DARI RISET REGULASI` | Tidak; tersalin ke `wage_basis_components` | `settings.manage` | Setup Payroll grup "Offboarding" | Mengubah hasil tampilan saat ini | Rendah | S |
| Jenis cuti yang dicairkan | Kolom `leave_types.cash_out_on_exit boolean NOT NULL DEFAULT false` (hanya cuti tahunan menyala) | Bool | Tidak | `settings.manage` (halaman jenis cuti) | `/admin/settings/leave-types/[id]` | Uang cuti tidak lagi menjumlah semua jenis | Sedang: nilai berubah | S |
| Pembagi uang cuti | Setting `severance.leave_payout_divisor` (Int, bawaan 21, 1-31), terpisah dari `payroll.unpaid_leave_divisor` agar dua konsep tidak terkunci bersama | Int | Tidak | `settings.manage` | idem | - | Rendah | S |
| Alasan PHK | Tabel acuan `termination_reasons` global (kode, label Indonesia, pasal, pengali UP, pengali UPMK, kompensasi PKWT ya/tidak). Rekomendasi: **tetap tabel di Go** berenum (sesuai keputusan audit DYN-06), dengan `RuleVersion` tersimpan di hasil; pindah ke rule set M3 hanya bila regulasi berubah sering. Kunci `other` ditangani sebagai nominal manual. | Isi: `NILAI RESMI DARI RISET REGULASI` | `rule_version` string | - | - | Merapikan whitelist vs `switch` | Rendah | M |
| Kebijakan di atas ketentuan | Tabel `severance_policies(company_id, reason_code, extra_up_months numeric(4,2) DEFAULT 0, extra_upmk_months numeric(4,2) DEFAULT 0, UNIQUE(company_id, reason_code))` hanya bila ada PKB atau kebijakan internal; tidak dibangun sebelum diminta | - | `effective_start date` bila dibangun | `settings.manage` | - | - | - | M (ditunda) |
| Sisa pinjaman | Setting `offboarding.loan_settlement` (Text: `block` bawaan, `net_from_settlement`); `net_from_settlement` membuat baris potongan dan pelunasan lewat jalur `HandleLoanPayoff` | `block` mempertahankan perilaku | Tidak | `settings.manage` | Setup Payroll | - | Sedang (menyentuh buku pinjaman) | M |

---

## 3. Karyawan masuk atau keluar di tengah bulan

### A. Cara kerja sekarang [TERBUKTI]

- **Himpunan karyawan**: `HandleCalculatePayroll` menyalin ke `employee_snapshots` periode **semua snapshot master berstatus `is_active`** (`handlers.go:635-648`), tanpa filter tanggal. `loadPeriodEmployees` membaca `join_date` tetapi `calcEmployee.joinDate` tidak pernah dipakai di perhitungan (`handlers.go:484-504`). Karyawan yang `join_date`-nya setelah akhir periode tetap dibayar penuh; yang baru masuk tanggal 20 mendapat gaji sebulan penuh.
- **Prorata**: engine mempunyai cabang `IsProrated`/`ActiveWorkingDays`/`WorkingDaysInMonth` (`domain/payroll/engine.go:16-26`), tetapi **handler tidak pernah mengisinya** (`grep` hanya menemukan model, engine, tes). Bila suatu hari diisi, hanya `BaseSalary` yang diprorata; tunjangan tetap tetap penuh (`engine.go:30-55`), BPJS dihitung dari dasar prorata ditambah tunjangan penuh (`engine.go:63`).
- **Pembagi potongan cuti**: `WorkingDaysInMonth` kosong, jadi dipakai `payroll.unpaid_leave_divisor` = 21 (`engine.go:68-75`, `rules_store.go:196`).
- **PPh 21**: `isDec := periodMonth == 12` (`handlers.go:704`); `IsDecemberOrLeaver` hanya benar untuk Desember. Penghentian kerja di Juni **tidak memicu** rekonsiliasi Pasal 17; karyawan itu dipotong TER biasa (`engine.go:89-105`). Karyawan masuk pertengahan tahun mendapat anomali `DECEMBER_PARTIAL_HISTORY` bila riwayat kurang dari 11 bulan (`handlers.go:760-766`), tetapi tidak ada penyesuaian PTKP atau penghasilan setahun.
- **Keluar**: `HandleCompleteOffboarding` mematikan `is_active` master (`handlers_offboarding.go:308`). Jika dijalankan **sebelum** perhitungan pertama periode terakhir, snapshot tidak disalin dan gaji bulan terakhir tidak pernah dibayar. Jika sesudah, snapshot sudah ada dan gaji penuh terbayar (tidak ada prorata). Tidak ada keterkaitan dengan `offboardings.last_working_date`.
- **Akhir kontrak**: `employment_contracts.end_date` tidak dibaca payroll sama sekali; hanya peringatan `contract.expiry_warning_days` (`settings.go:65`). Kontrak PKWT yang lewat tetap dibayar sampai ada offboarding manual.
- **Status per periode**: `employee_snapshots` per periode (kolom `period_id`) menyimpan `is_active`, tetapi nilainya selalu benar karena hanya yang aktif disalin; tidak ada kolom tanggal keluar atau alasan di snapshot.
- Data dev: 74 karyawan; **0** item payroll dengan `join_date` di tengah periode (seed tidak menghasilkan kasus ini), jadi kasus ini belum pernah terlatih oleh data.

### B. Rancangan yang diusulkan

Keputusan produk yang tidak dapat saya tebak: hari kalender atau hari kerja sebagai pembagi prorata, dan apakah tunjangan ikut diprorata (FIN-09). Rancangan menyediakan keduanya sebagai pengaturan dengan bawaan = perilaku engine yang sudah ditulis (hari kerja).

| Elemen | Kunci / skema | Tipe, bawaan, min-maks | Versi efektif | Izin | UI | Dampak | Risiko | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Seleksi karyawan | Tanpa pengaturan (aturan baku): masuk jika `join_date <= end_date` dan (`last_working_date IS NULL` atau `last_working_date >= start_date`). Sumber `last_working_date`: `offboardings` berstatus `in_progress` atau `completed`. Ubah `HandleCompleteOffboarding` agar tidak menghilangkan karyawan dari periode yang memuat `last_working_date` (snapshot master tetap boleh `is_active=false`; seleksi memakai `offboardings`) | - | - | - | - | Karyawan baru keluar dari bulan sebelum masuk, leaver dibayar sampai hari terakhir | Tinggi: mengubah siapa yang dibayar; tes: joiner tgl 20, leaver tgl 15, `join_date` setelah akhir periode, offboarding selesai sebelum kalkulasi | M |
| Metode prorata | Setting `payroll.proration_method` (Text: `working_days` bawaan, `calendar_days`, `fixed_30` hanya jika diminta) | Pilihan tertutup | Tidak; nilai (pembilang dan penyebut hari) disalin ke `result_snapshot` | `settings.manage` | Setup Payroll grup "Payroll" | Mengisi `IsProrated`, `ActiveWorkingDays`, `WorkingDaysInMonth` dari kalender kerja yang sama dengan `workdayCalendar` | Sedang; gunakan `holidays` dan `payroll.work_week_days` | M |
| Komponen yang diprorata | Kolom `pay_components.is_prorated boolean NOT NULL DEFAULT true` untuk tunjangan tetap (`BASE` selalu); uang makan atau transport variabel mengikuti `is_fixed=false` bawaan false | Bool | Mengikuti tanggal efektif komponen | `compensation.manage` | Halaman komponen | Tunjangan tetap ikut prorata | Sedang: ubah nominal | S |
| BPJS bulan masuk dan keluar | Aturan hukum, bukan pilihan klien: `NILAI RESMI DARI RISET REGULASI`. Kode: dasar upah BPJS memakai upah yang dibayar atau kontraktual (FIN-19 sudah memutuskan kontraktual untuk cuti tak berbayar) | - | Rule set `bpjs_rules` | `tax.rules.manage` | - | - | - | S setelah aturan jelas |
| PPh 21 joiner/leaver | Aturan hukum: hardcode (alasan di bagian 8). Perubahan kode: set `IsDecemberOrLeaver=true` bila bulan terakhir kerja berada di periode; `previousMonths` sudah menjumlah bulan sebelumnya | - | - | - | - | Rekonsiliasi Pasal 17 untuk leaver; PTKP untuk masuk tengah tahun: `NILAI RESMI DARI RISET REGULASI` | Tinggi | M |
| Anomali | Tanpa pengaturan: tambah `AnomalyFlag` `JOINED_IN_PERIOD`, `LEFT_IN_PERIOD`, `CONTRACT_ENDS_IN_PERIOD` (info) agar peninjau melihat | - | - | - | Tabel review periode | Tidak mengubah angka | Rendah | S |
| Kontrak berakhir | Setting `contract.auto_end_pay` ditunda; cukup anomali di atas | - | - | - | - | - | - | - |

---

## 4. Persetujuan kedua (ambang nominal)

### A. Alur yang ada

| Objek | Siapa membuat | Siapa memutuskan | Ambang nominal | Bukti |
|---|---|---|---|---|
| Lembur (pengajuan) | Karyawan | `decide_all` atau `decide_team` (atasan), satu langkah | Tidak ada | `approval.go:28-41` |
| Reimbursement (pengajuan) | Karyawan | `decide_all`, `decide_team`, atau `decide_money` (Finance) | Tidak ada; maks 999.999.999.999 | `handlers_approvals.go:206,240` |
| Pinjaman | Karyawan atau HR | `loans.approve` (Finance), pembuat tidak boleh menyetujui sendiri (`created_by`) | Batas per produk (`max_amount`, kelipatan gaji) | `handlers_loan_book.go:232-251` |
| THR/Bonus (`bonus_runs`) | `bonus.manage` membuat, mengubah item (tanpa audit; FIN-22), dan **menerapkan sendiri** | Tidak ada langkah kedua | Tidak ada | `handlers_bonus.go:313-362`, rute `router.go:273-276` |
| Penyesuaian manual payroll | `payroll.inputs` | Tidak ada langkah kedua; hanya periode nanti direview | Tidak ada | `handlers_payroll_adjustments.go:36-80`, `adjustment.go:9` |
| Input manual (`OVERTIME`, `BONUS`, `THR`, `REIMBURSEMENT` ...) | `payroll.inputs` | Tidak ada | Maks `maxSalary` | `handlers_payroll_inputs.go:100-150` |
| Rekrutmen (requisition, penawaran) | Rekruter | `approval_workflows` bertingkat per `min_amount` dan departemen | **Ada** (satu-satunya) | `handlers_workflows.go:20-45` |
| Periode payroll | HR (`payroll.manage`, `review`, `lock`) | Finance (`payroll.approve`, `payroll.pay`) | Tidak ada per jumlah | `router.go:122-137` |

**Maker-checker periode**: setting `payroll.segregation_of_duties` (bawaan aktif, `settings.go:52`). `requireDifferentActor` (`handlers_period_flow.go:107-127`) menolak jika pengguna yang sama `review` lalu `approve` (kolom `reviewed_by`), atau `approve` lalu `paid` (kolom `approved_by`). **Kunci tidak diperiksa**: `lock` memakai izin `payroll.lock` tetapi tidak dibandingkan dengan pelaku lain. Peran bawaan: HR Payroll memegang review dan lock, Finance memegang approve dan pay (`rbac.go:138-141`). Perusahaan satu orang Finance harus mematikan setting. Persetujuan bertingkat berdasarkan nominal pada periode **tidak ada**.

### B. Letak ambang dan rancangan

Rekomendasi bertahap: **Tahap 1** ambang skalar per jenis di tabel kecil (pola M2, satu baris per jenis), orang kedua = pemegang izin tertentu yang bukan pembuat; **Tahap 2** bila klien meminta rantai bernama, perluas `approval_workflows.kind` (M4) memakai `startApproval` yang sudah ada (CHECK `migrations/028` diperluas dan `recordSubmitter` diberi tabel baru). Alasan tidak langsung Tahap 2: `recruitment_approvals` terikat nama tabel rekrutmen dan 8 langkah; ukuran besar.

| Elemen | Kunci / skema | Tipe, bawaan, min-maks | Versi efektif | Izin | UI | Dampak | Risiko | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Ambang per jenis | Tabel `approval_thresholds(id, company_id, kind text CHECK IN ('bonus_item','bonus_run_total','adjustment_earning','adjustment_deduction','manual_input','reimbursement','overtime_amount'), min_amount bigint CHECK (min_amount > 0), second_approver_permission text, is_active bool, updated_by, UNIQUE(company_id, kind))`. Tidak ada baris = tanpa langkah kedua (perilaku sekarang) | Bigint rupiah; nilai: **ditetapkan pemilik produk per klien** | Tidak; setiap rekaman menyalin `required_second_approval bool` dan `threshold_snapshot bigint` saat dibuat | Baru `approvals.policy.manage` (Super Admin dan Finance; bukan HR yang menciptakan data, agar pembuat tidak menurunkan ambang sendiri); perubahan diaudit (`UPDATE_APPROVAL_THRESHOLD`) | Setup Payroll > tab baru "Ambang persetujuan" (`UrlTabs` ditambah satu nilai) | Mengubah transisi status bonus run: `draft -> pending_approval -> approved/rejected -> applied`; menambah status pada `bonus_runs.status` CHECK | Sedang: `bonus_runs` punya CHECK status (`011`), tes `uq_bonus_runs_thr` perlu menyesuaikan | M |
| Persetujuan kedua penyesuaian | Kolom `payroll_adjustments.second_approved_by/second_approved_at` (nullable) + `required_second_approval`; `HandleCalculatePayroll` tidak memasukkan penyesuaian yang menunggu langkah kedua dan memberi anomali | Bool | Salinan | `payroll.approve` untuk orang kedua (ada); orang kedua != `created_by` | Panel penyesuaian periode | Penyesuaian di atas ambang tidak ikut hitung sampai disetujui | Sedang: `loadAdjustments` (`handlers_payroll_calc_data.go:59`) memfilter `cancelled_at IS NULL`; tambah filter | M |
| Ambang item bonus | Pemeriksaan di `HandleApplyBonusRun` (item di atas `bonus_item` atau total di atas `bonus_run_total` -> status `pending_approval`) | - | - | `bonus.approve` baru atau `payroll.approve` | Halaman THR dan bonus | Menahan penerapan | Rendah | M |
| Ambang lembur dan reimbursement | `HandleDecideRequest`: bila `amount >= ambang` (reimbursement) atau jam >= `overtime.second_approval_hours`, status baru `pending_second`; orang kedua = `decide_money`/`decide_all`, bukan orang yang sama | Jam: Decimal, 0 = mati | Salinan di baris | `approvals.decide_money` (ada) | Antrean approval | Satu kolom `first_decided_by` di `employee_requests` | Sedang (alur utama portal) | M |
| Ambang pada nominal periode | Opsional: `payroll.approval_total_net_threshold` (Money): periode dengan `total_net` di atas ambang wajib `approve` oleh pemegang izin yang berbeda dari peninjau dan dari `lock` | Money, 0 = mati | Tidak | `settings.manage` | Setup Payroll | Menambah pemeriksaan di `runPeriodTransition` | Rendah | S |
| Kunci | Perluas `requireDifferentActor` ke langkah `lock` (`locked_by` vs `approved_by`) di bawah setting yang sama | - | - | - | - | Perusahaan kecil sudah punya saklar | Rendah | S |

---

## 5. Saldo cuti negatif dan cuti sakit

### A. Cara kerja sekarang

- **Sumber 70 baris SICK -1,00 [TERBUKTI]**: SELECT `leave_balance_ledgers` menunjukkan SICK hanya punya 70 baris `usage` (-70,00 total, semua -1,00) dan nol `accrual`; 70 karyawan, tiap satu punya satu pengajuan sakit disetujui. Berasal dari seed: `backend/seeds/seed_2_years_massive.py:496-546` menulis `INSERT INTO leave_balance_ledgers ... 'usage'` langsung ke SQL (melewati handler) dan hanya menyuntikkan `accrual` untuk cuti tahunan (`:506-514`); tipe `req_idx % 4 == 0` memakai `sick_leave_id`. Bukan jalur kode aplikasi. Hasil di DB: 70 dari 144 saldo (karyawan x jenis) negatif.
- **Jalur kode**: pengajuan portal (`handlers.go:1354-1370`) memeriksa `leave.ValidateBalance(saldo, hari, isPaid)` bila `is_paid`, dan SICK memang `is_paid=true` (DB), sehingga **pengajuan sakit asli akan ditolak ("saldo cuti tidak mencukupi") karena SICK tidak pernah mendapat akrual** kecuali HR menjalankan `/leave/accrue` untuk SICK. Saat disetujui, `HandleDecideRequest` menulis `usage` **tanpa membaca ulang saldo** dan tanpa `FOR UPDATE` pada saldo (`handlers_approvals.go:409-418`): dua pengajuan paralel dapat membuat saldo negatif **[TERBUKTI dari kode; tidak dijalankan]**.
- **Jalur yang memang bisa membuat negatif**: `HandleLeaveJointLeave` memotong cuti tahunan seluruh karyawan aktif tanpa memeriksa saldo (`handlers_leave_adv.go:164-172`); `HandleLeaveCarryOverExpiry` hanya mengurangi di atas batas.
- **Heuristik rapuh**: akrual, cuti bersama, dan kedaluwarsa memakai "jenis cuti berbayar paling lama dibuat" sebagai cuti tahunan (`handlers_leave_adv.go:95,155,196`). Menambah jenis berbayar yang lebih awal membuat operasi mengenai jenis yang salah.
- **Tidak ada**: hak dasar per jenis, metode akrual otomatis, kebijakan negatif, batas, kenaikan pembulatan (hanya `half_day_allowed`). `leave_types` berisi: `is_paid, requires_attachment, max_consecutive_days, gender_specific, half_day_allowed, is_active` (DB). `CountWorkingDays` mengabaikan Sabtu dan Minggu secara hardcode (`domain/leave/leave.go:58`), berbeda dari kalender payroll yang mengikuti setting Sabtu.
- Cuti tidak berbayar mengurangi gaji lewat `unpaidDays` (`handlers_payroll_calc_data.go:123-148`); jenis yang `is_paid=false` tidak memeriksa saldo (`ValidateBalance`).

### B. Rancangan yang diusulkan (pola M2: kolom pada `leave_types`)

| Elemen | Kunci / skema | Tipe, bawaan, min-maks | Versi efektif | Izin | UI | Dampak | Risiko | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Mode saldo | `leave_types.balance_mode text NOT NULL DEFAULT 'tracked' CHECK IN ('tracked','unlimited')`; `unlimited` (mis. cuti sakit dengan surat dokter) tidak membuat ledger dan tidak memeriksa saldo; batas tahunan lewat `max_days_per_year` | Bawaan `tracked` agar tipe lama tidak berubah | Tidak (audit saat diubah) | `settings.manage` (ada, `router.go:204-205`) | `/admin/settings/leave-types/[id]` | `ValidateBalance` dan `HandleDecideRequest` melewati ledger untuk `unlimited` | Sedang: laporan saldo dan dasbor membaca ledger | M |
| Izinkan negatif | `leave_types.allow_negative boolean NOT NULL DEFAULT false` dan `max_negative_days numeric(5,2) NOT NULL DEFAULT 0 CHECK (max_negative_days >= 0)` | Bool; 0-30 | Tidak; keputusan tersalin di `leave_requests` (kolom `balance_after numeric(5,2)`) | `settings.manage` | idem | Pemeriksaan di `HandleDecideRequest`: saldo setelah >= -`max_negative_days` | Sedang: tulis tes konkurensi, ambil `FOR UPDATE` pada baris ledger karyawan-jenis atau advisory lock | M |
| Hak dasar per tahun | `leave_types.annual_entitlement_days numeric(5,2) NULL`, `accrual_method text CHECK IN ('manual','annual_upfront','monthly')` bawaan `manual` | 0-365; floor hukum cuti tahunan: `NILAI RESMI DARI RISET REGULASI` | Tidak | `settings.manage` | idem | Menggantikan tombol akrual manual; bawaan manual tidak mengubah apa pun | Rendah | M |
| Penanda cuti tahunan | `leave_types.is_annual boolean NOT NULL DEFAULT false` (satu per perusahaan, indeks parsial unik), dipakai akrual, cuti bersama, kedaluwarsa, dan uang cuti offboarding | Bool | Tidak | `settings.manage` | idem | Menghapus heuristik `ORDER BY created_at LIMIT 1` | Rendah (migrasi menandai jenis berkode `ANNUAL`) | S |
| Kenaikan pembulatan | `leave_types.min_increment numeric(3,2) NOT NULL DEFAULT 1 CHECK IN (0.5, 1)`; `half_day_allowed` menjadi turunannya | 0,5 atau 1 | Tidak | `settings.manage` | idem | Validasi pengajuan | Rendah | S |
| Hari kerja untuk hitung cuti | Pakai `payroll.work_week_days` dan `holidays` (bagian 1) pada `CountWorkingDays` | - | - | - | - | Konsisten dengan potongan | Sedang | S |
| Pengurangan upah saat sakit | Persentase upah per rentang durasi adalah aturan hukum: `NILAI RESMI DARI RISET REGULASI` (bukan pengaturan klien) | - | rule set M3 bila perlu | `tax.rules.manage` | - | Belum ada di kode | - | M |

**Data dev 70 baris SICK -1,00**: tiga cara aman, urut preferensi: (1) setelah `balance_mode='unlimited'` ada, tandai SICK dan perbaiki seed agar tidak menulis `usage` untuk jenis tak berledger; (2) sisipkan baris koreksi `adjustment +1,00` (INSERT, bukan UPDATE; ledger ini tidak punya trigger append-only) dengan catatan "Koreksi seed: SICK tanpa akrual"; (3) biarkan dan isi akrual SICK (`/leave/accrue`) bila bisnis menginginkan kuota sakit. Tidak ada yang saya jalankan.

---

## 6. Sisa potongan pinjaman yang tak terpakai saat lock

### A. Cara kerja sekarang

- `settleLoanInstallments` (`handlers_loan_book.go:272-349`) berjalan di transaksi lock. Untuk tiap karyawan ia membagi `payroll_items.loan_deduction` ke pinjaman aktif (terlama dulu) memakai `loan.AllocateAll(owedI, owedP, penalti, sisa)` hingga bunga, pokok, dan denda terutang habis. Bila masih ada sisa (`remaining > 0`), ia hanya menyisipkan baris `audit_logs` `LOAN_DEDUCTION_UNAPPLIED` dengan `{"employee","deducted","unapplied"}`, `user_id` NULL, `entity_id` = periode (`:339-346`). **Uang sudah dipotong dari gaji tetapi tidak tercatat di buku mana pun**.
- Kapan terjadi: dasar potongan `due = Arrears + Penalty` pada tarikan (`pullLoanInstallments`, `:221-267`), lalu `CapDeduction` bisa menurunkannya (`handlers.go:739-751`). Sisa muncul bila buku berubah antara perhitungan dan lock (pembayaran manual, penghapusan denda, pelunasan) atau pinjaman menjadi tidak aktif; `loanHeldByReviewedPeriod` dan `syncLoanInputs` (`:351-406`) berusaha mencegah itu pada periode yang belum kunci. Input `DED_LOAN` manual ditolak (`handlers_payroll_inputs.go:113`). Jadi sisa jarang tetapi nyata; DB dev: nol baris `LOAN_DEDUCTION_UNAPPLIED` (SELECT).
- `loan_ledger` tidak bisa menampung kredit: `loan_id NOT NULL`, `component IN (principal,interest,penalty)`, `amount > 0`, `kind IN (disbursement,payment,reversal,waiver,writeoff,prepayment)` (DB). Karena itu tidak ada tempat mencatat uang berlebih tanpa tabel baru.

### B. Opsi kebijakan

| Opsi | Cara kerja | Kelebihan | Kekurangan |
|---|---|---|---|
| `reject_lock` (tolak) | Pra-cek di `requireReadyToAdvance` (`handlers_period_guard.go:109`): simulasikan alokasi; bila ada sisa, lock ditolak 409 dengan daftar karyawan; HR menghitung ulang | Tidak ada uang menggantung; sumber masalah (data basi) diperbaiki | Menahan lock periode seluruh perusahaan oleh satu karyawan |
| `carry_forward` | Sisa dicatat sebagai kredit karyawan; periode berikut `due` dikurangi kredit sebelum menjadi potongan | Uang tidak hilang; tidak perlu transfer terpisah | Perlu tabel kredit baru dan penanganan karyawan keluar |
| `refund_next_period` | Sisa menjadi input non-pajak (komponen baru `REFUND_LOAN`) pada periode terbuka berikutnya | Karyawan menerima kembali tunai | Perlu komponen non-pajak (penyesuaian `earning` kini dianggap bonus kena pajak, `handlers.go:710-711`); perlu periode terbuka |

### C. Rancangan yang diusulkan

| Elemen | Kunci / skema | Tipe, bawaan | Versi efektif | Izin | UI | Dampak | Risiko | Ukuran |
|---|---|---|---|---|---|---|---|---|
| Kebijakan | Setting `loan.unapplied_deduction_policy` (Text pilihan `reject_lock` bawaan, `carry_forward`, `refund_next_period`). **Tingkat perusahaan, bukan per produk**, karena sisa muncul dari alokasi lintas beberapa pinjaman satu karyawan; produk (`loan_products`) tetap untuk kebijakan per pinjaman (bayar lebih awal sudah di `early_repayment`). Dokumen salin: nilai kebijakan ditulis pada baris kredit | Pilihan tertutup | Tidak (tersalin ke baris) | `settings.manage` | Setup Payroll grup "Pinjaman" | Menentukan cabang di `settleLoanInstallments` dan pra-cek lock | Sedang: ubah transaksi lock | M |
| Kredit karyawan | Tabel `employee_payroll_credits(id, company_id, employee_external_id, source_period_id, source_item_id, amount bigint CHECK (amount > 0), kind CHECK IN ('loan_unapplied'), status CHECK IN ('open','applied','refunded'), applied_period_id NULL, policy text, created_at)`; append-only seperti `loan_ledger` (trigger UPDATE/DELETE/TRUNCATE); penerapan lewat baris pembalik, bukan UPDATE status. Indeks FK dan `(company_id, employee_external_id, status)` | Bigint rupiah | Tanggal sumber | `loans.manage` (lihat), tidak ada pengubah manual | Detail pinjaman dan detail karyawan | `pullLoanInstallments` mengurangi `due` dengan kredit terbuka; offboarding membaca kredit | Sedang | M |
| Data tambahan di audit | Ganti `audit_logs` `LOAN_DEDUCTION_UNAPPLIED` agar memuat `loan_ids`, `item_id`, `period_id` dan pengguna pelaku lock | JSON | - | - | - | Dasar rekonsiliasi | Rendah | S |
| Pencegahan | Hapus penyebab: tolak pembayaran manual atau penghapusan denda pada pinjaman yang dipegang periode berstatus `calculated` (sudah ada `loanHeldByReviewedPeriod` untuk `reviewed+`; periksa `calculated` yang basi) | - | - | - | - | - | Rendah | S |

Rekomendasi: bawaan `reject_lock`, karena sama dengan prinsip "tolak, jangan hilang" dan tidak butuh tabel; bangun `carry_forward` bila klien benar-benar mengalaminya.

---

## 7. Data dev yang bermasalah

### 7a. 94 item bergaji bersih negatif di Desember

- **Fakta [TERBUKTI, SELECT]**: 47 item negatif di Desember 2025 dan 47 di Desember 2026 (total 94 dari 140 item Desember; bulan lain nol). Contoh: gross 70.551.156, `pph21_amount` 129.142.800, net -58 juta; rata-rata PPh Desember 59,5 juta versus rata-rata PPh 1,9 juta untuk Jan-Nov. `result_snapshot->tax_result` Desember hanya berisi `method, ter_rate, tax_amount, gross_income, ter_category`, **tanpa** `tax_annual_total` dan `tax_withheld_previous_months`.
- **Asal**: skrip seed versi lama. File `seed_2_years_massive.py` yang sekarang (`:343-380`) sudah menghitung `pph21_month = tax_owed - prior["pph"]` dan menulis kunci tambahan itu; berkas keluaran `backend/seeds/massive_2_years.sql` yang ikut tercatat (12 MB, 28 Nov 08:54) **tidak berisi** `tax_annual_total` (0 kecocokan) tetapi 140 `DECEMBER_RECONCILIATION`, jadi DB berasal dari keluaran lama dan skrip sudah diperbaiki setelahnya (audit FIN-03). Saya tidak menjalankan skrip karena ia langsung menimpa `massive_2_years.sql` dan menulis ke DB (baris 810-816).
- **Seed tidak bisa memperbaiki tempat**: periode `paid` dijaga `payroll_history_guard`; `ON CONFLICT (id) DO UPDATE SET net_income` (`seed:446`) hanya mengubah satu kolom dan tetap diblokir trigger (exception pada UPDATE di periode paid/locked); pengisian ulang `pph21_amount` tidak terjadi.
- **Bisa dihitung ulang lewat mesin?** Tidak tanpa melanggar aturan: `CanTransition(paid, calculated)` tidak ada (`domain/payroll/status.go:16-22`; `handlers.go:602-605` menolak 409) dan `DELETE FROM payroll_runs` pada periode paid diblokir trigger (`057`). Jalan pintas mengubah `payroll_periods.status` dengan UPDATE (tabel itu tanpa trigger) lalu menghitung ulang akan: (i) melanggar mesin status, (ii) **menghilangkan** lembur, THR, bonus, dan potongan pinjaman yang seed tulis langsung ke item karena mesin membangun semuanya dari `variable_inputs`, pengajuan, dan cuti (seed tidak mengisi `variable_inputs`; sinkron hanya menarik `employee_requests` approved dan pinjaman), (iii) mengambil `deductible_pension` bulan sebelumnya dari `result_snapshot->'bpjs_result'->>'deductible_pension'` yang **tidak ada di snapshot seed** (`handlers_payroll_calc_data.go:229`), jadi nilai 0 dan pajak Desember tidak sebanding, (iv) bergantung pada tabel TER yang hanya berlaku sejak perbaikan terakhir. Hasilnya angka mesin, bukan angka seed.
- **Periode pengganti?** `UNIQUE (company_id, year, month)` pada `payroll_periods` (DB) menghalangi periode koreksi untuk bulan yang sama. Untuk data nyata tidak ada jalur koreksi di luar siklus; ini kekurangan produk (lihat saran di bawah).

**Pilihan (urut preferensi, semuanya butuh izin pemilik; saya tidak menjalankan)**

| Pilihan | Langkah | Catatan |
|---|---|---|
| 1. Bangun ulang database dev dari seed yang sudah diperbaiki | Buat database kosong `payroll_dev_new`, jalankan migrasi, jalankan `seed_2_years_massive.py` (versi HEAD) terhadapnya, pindahkan `DATABASE_URL`; simpan `payroll_db` lama sebagai arsip | Paling bersih, tak menyentuh trigger; hapus keluaran SQL lama dari repo atau regenerasi agar tidak membingungkan |
| 2. Skrip pemeliharaan satu kali pada DB yang sama | Dalam satu transaksi dan dengan persetujuan tertulis: `SET LOCAL session_replication_role = replica` (superuser) lalu perbarui item dan total run Desember sesuai formula seed yang sudah benar, tulis baris audit manual `DEV_FIX_DECEMBER_SEED` | Menonaktifkan pengaman append-only; hanya untuk data dev |
| 3. Biarkan dan beri catatan | Tandai di `CLAUDE.md` bahwa Desember dev bukan referensi | Item negatif tetap memicu anomali `NEGATIVE_NET_INCOME` pada tampilan |

### 7b. 24 periode `paid` dengan `locked_at` NULL

- **Fakta [TERBUKTI]**: seluruh 24 periode (Jan 2025 sampai Des 2026) berstatus `paid`, `locked_at` NULL, `reviewed_by` dan `approved_by` NULL (`created_at` = tanggal 25, `updated_at` = tanggal 28 bulan itu).
- **Asal**: seed menyisipkan `payroll_periods` dengan kolom `(id, company_id, name, month, year, start_date, end_date, status, created_at, updated_at)` saja (`seed:280-287`), tanpa `locked_at/locked_by/reviewed_*/approved_*`, dan memberi `status` langsung `paid` (atau `locked` untuk 2026-12, yang di DB ternyata `paid`). Jalur aplikasi (`HandleLockPeriod`, `handlers_period_flow.go:206-212`) selalu mengisi `locked_at`. Jadi 24 baris ini tidak pernah melewati alur aplikasi.
- **Dampak nyata**: beberapa kode memakai `locked_at IS NULL` sebagai "masih terbuka" tanpa filter status (`handlers_loans.go:350`, `handlers_loan_book.go:360,402`); `backdatedIntoLockedPeriod` memakai `locked_at IS NOT NULL` (`handlers_loan_actions.go:78`), sehingga pembayaran pinjaman bertanggal mundur ke bulan terkunci seed **tidak ditolak** saat ini. CHECK `status IN ('locked','paid') = (locked_at IS NOT NULL)` belum bisa dipasang (DB-04/13).
- **Cara aman mengisi** (setelah izin): `payroll_periods` tidak punya trigger penjaga, jadi satu `UPDATE payroll_periods SET locked_at = updated_at WHERE status IN ('locked','paid') AND locked_at IS NULL` dalam transaksi, `locked_by` dibiarkan NULL (FK mengizinkan), ditambah satu baris `audit_logs` `BACKFILL_PERIOD_LOCKED_AT` (jumlah baris dan aturan nilai); jalankan sebagai migrasi bernomor (mis. `067_backfill_locked_at.sql`), bukan UPDATE langsung, dan tambahkan CHECK pada migrasi yang sama. Verifikasi: `SELECT count(*) ... WHERE status IN ('locked','paid') AND locked_at IS NULL` = 0, lalu uji ulang tes pinjaman. Nilai `updated_at` dipilih karena sudah tanggal 28; alternatif `end_date + 1 hari`.
- **Saran produk** (tanpa dikerjakan): izinkan dokumen koreksi di luar siklus, mis. periode `kind='correction'` dengan `UNIQUE(company_id, year, month, kind)` atau penyesuaian bertanda `source_period_id`, sehingga kesalahan pada periode terkunci tidak memaksa penyuntingan data bersejarah.

---

## 8. Yang HARUS tetap hardcode (hukum atau integritas, bukan kebijakan)

Prinsip: mengubahnya tidak memberi klien pilihan sah, hanya risiko; atau mengubahnya merusak bukti. Nilai angka regulasi: `NILAI RESMI DARI RISET REGULASI`.

| Butir | Alasan tetap kode | Catatan implementasi |
|---|---|---|
| Algoritma PPh 21: TER bulanan Jan-Nov, rekonsiliasi Pasal 17 di bulan terakhir (Desember atau bulan keluar), pembulatan PKP ke seribu, tahun pajak = tahun kalender, pemetaan PTKP ke kategori TER | Bentuk perhitungan ditetapkan peraturan pajak; perusahaan tidak punya diskresi | Tarif dan tabel sudah data berversi (M3); algoritma tidak |
| Struktur BPJS (komponen JHT, JP, JKK, JKM, Kes dan aturan topi); tarif dan batas upah | Ditetapkan peraturan; perusahaan hanya memilih kelas risiko JKK | Sudah M3 (`bpjs_rules`); pilihan `bpjs.jkk_risk_class` tetap setting |
| Pengali lembur, pembagi 173, batas jam hukum, kelayakan menurut jabatan | Ditetapkan peraturan ketenagakerjaan; perusahaan boleh memberi lebih, bukan kurang | Batas bawah di rule set M3; setting perusahaan hanya "lebih ketat" atau "tambahan" |
| Tabel pesangon, UPMK, uang penggantian, kompensasi PKWT dan pengali per alasan PHK | Peraturan; kesalahan override dapat merugikan pekerja atau perusahaan | Tabel di Go dengan `RuleVersion`; hanya basis upah dan pembagi cuti yang setting |
| Lantai THR (satu bulan upah untuk masa kerja penuh dan proporsional), masa kerja minimal THR | Peraturan; setting sekarang memperbolehkan nilai di bawah lantai | **Perbaiki batas registri**: `thr.multiplier` Min 0 (`settings.go:57`) dan `thr.min_service_months` Max 24 (`:59`) boleh menurunkan hak; batasi Min/Maks sesuai riset |
| Batas hukum lain di registri yang terlalu longgar: `payroll.non_npwp_surcharge` Min 0 (`:54`), `loan.max_deduction_percent` Maks 100 (`:55`), `contract.pkwt_max_months` Maks 120 (`:63`), `contract.probation_max_months` Maks 12 (`:64`) | Bawaan sudah sesuai hukum tetapi admin dapat menyetel melanggar aturan | Ubah Min/Maks agar tidak melewati batas hukum (nilai: riset regulasi) |
| Lantai cuti tahunan, cuti melahirkan, dan upah selama sakit | Hak minimum menurut peraturan | Kebijakan per jenis hanya boleh menaikkan; lantai di validasi `leave.LeaveTypeInput` |
| Mesin status periode (`draft -> calculated -> reviewed -> approved -> locked -> paid`) dan trigger append-only (`payroll_history_guard`, `loan_ledger`, `audit_logs`, `rule_tables_append_only`) | Integritas bukti keuangan; Ruling sesi flow-rework | Tidak ada saklar; `payroll.segregation_of_duties` tetap satu-satunya longgar yang disengaja |
| Uang `bigint` rupiah bulat, pembulatan, zona waktu `Asia/Jakarta`, plafon kewajaran 999.999.999.999 | Standar proyek (4, 3); beragamnya mengundang selisih | Satu konstanta bersama |
| Urutan alokasi pembayaran pinjaman (bunga, pokok, denda) | Ruling 4 pada spesifikasi pinjaman; dipakai buku besar | `loan.AllocateAll` |
| Enum status dan izin RBAC (kode `payroll.*`, `loans.*`) | Proyek-standar: enum dan izin di kode, peran dan himpunan izin di DB | Tidak dibuat tabel izin per klien |
| Idempotensi, kunci baris `FOR UPDATE`, urutan kunci | Keamanan konkurensi; bukan kebijakan | - |
| Kunci enkripsi PII, hash pencarian, topeng UI | Keamanan | - |
| Kalender libur nasional | **Bukan hardcode**: sudah data (`holidays`, `company_id IS NULL` = nasional) | Dipertahankan |

---

## 9. Ringkasan ukuran kerja dan urutan saran

| Urutan | Pekerjaan | Ukuran | Prasyarat keputusan |
|---|---|---|---|
| 1 | Perbaiki pengali lembur di hari libur nasional (`DayTypeFor` + `holidays`) dan satukan pembacaan pola pekan | S | Konfirmasi pemilik (nominal naik) |
| 2 | Batas registri hukum (THR, NPWP, tenor, probation) | S | Nilai dari riset regulasi |
| 3 | Seleksi karyawan masuk/keluar + prorata + `is_prorated` + anomali | M-L | Metode prorata dan tunjangan |
| 4 | Penanda `is_annual`, `allow_negative`, `balance_mode` pada `leave_types`; perbaiki seed SICK | M | - |
| 5 | `approval_thresholds` + status kedua untuk bonus, penyesuaian, reimbursement | M-L | Nilai ambang per klien |
| 6 | Dokumen penyelesaian offboarding, masuk payroll | L | Dasar upah, pajak pesangon, alasan PHK |
| 7 | Kebijakan `loan.unapplied_deduction_policy` (+ `employee_payroll_credits` bila `carry_forward`) | S (`reject_lock`) / M | - |
| 8 | Dev data: DB baru dari seed benar; isi `locked_at` lewat migrasi + CHECK | S-M | Izin pemilik |
| 9 | Rule set lembur berversi `overtime_rule_*` | L | Tabel dari riset regulasi |

Risiko lintas topik: setting baru yang mengubah nominal (dasar lembur, prorata, hari libur) harus tersalin ke baris dokumen (`variable_inputs.calc_basis`, `result_snapshot`) agar riwayat tidak berubah diam-diam; semua perubahan nominal perlu tes yang membekukan hasil lama lebih dulu (TDD, standar proyek bagian 9).


---

# Lampiran C: Praktik absensi terbaik (multi-tenant, Indonesia)

# Modul Absensi HRIS Multi-Tenant (Indonesia): Praktik Terbaik dan Rekomendasi

Dibuat 2026-11-29. Riset read-only; tidak ada berkas proyek diubah. Salinan unduhan (PP 35/2021, UU PDP) ada di `pp35/` dan `pdp/` pada folder ini.

Legenda keyakinan: **[T]** TERKONFIRMASI (teks resmi atau dua sumber); **[B]** BELUM PASTI (satu sumber, klaim vendor, atau dari pengetahuan umum yang tidak saya verifikasi); **[X]** TIDAK DITEMUKAN. Label **FAKTA / PRAKTIK INDUSTRI / OPINI** membedakan jenis klaim.
Catatan: sebagian besar fitur vendor berasal dari halaman pemasaran vendor itu sendiri (klaim vendor, bukan uji independen).

## 1. Ringkasan eksekutif

1. **Pola arsitektur yang konsisten di seluruh pasar:** simpan *kejadian absen mentah* (clock in/out, append-only), lalu *turunkan* rekap harian (terlambat, pulang cepat, alpa, lembur) dari kejadian + jadwal + kebijakan. Rekap yang disimpan hanyalah cache yang dapat dihitung ulang. (PRAKTIK INDUSTRI + OPINI; lihat bagian 7.)
2. **Web tidak bisa mengimbangi aplikasi native untuk anti-kecurangan.** Browser tidak punya sinyal "mock location", tidak ada device attestation, dan Geolocation API secara spesifik tidak menjamin posisi asli ([W3C Geolocation](https://www.w3.org/TR/geolocation-api/)). Mitigasi realistis web: validasi sisi server, geofence + `accuracy` maksimum, selfie sebagai bukti (bukan bukti identitas), pengikatan perangkat berbasis token, tanda anomali untuk ditinjau HR. [T untuk keterbatasan; OPINI untuk daftar mitigasi]
3. **Aturan lembur punya dasar hukum yang jelas dan dapat dikodekan:** perintah pengusaha + persetujuan pekerja (tertulis/digital), daftar pelaksanaan lembur (nama + lama), batas 4 jam/hari dan 18 jam/minggu di luar istirahat mingguan/hari libur resmi (PP 35/2021 Pasal 26 dan 28). [T, teks resmi]
4. **Angka batas lembur 3 jam/14 jam yang masih beredar adalah aturan lama.** Teks resmi PP 35/2021 Pasal 26(1) menyebut 4 jam/18 jam. Sebagian sumber sekunder (hukumonline, makalah) masih menyebut 3/14. Jadikan konfigurasi, bawaan 4/18. [T]
5. **Selfie wajah yang dipakai untuk pencocokan = data biometrik = data pribadi spesifik** (UU 27/2022 Pasal 4 ayat 2 huruf b). Konsekuensi: dasar pemrosesan sah (Pasal 20), penilaian dampak (Pasal 34 ayat 2 huruf b dan d), retensi/penghapusan (Pasal 42-44). Data lokasi **tidak** disebut eksplisit sebagai data spesifik di Pasal 4, tetapi "lokasi atau pergerakan" disebut sebagai bahan pemrofilan di penjelasan Pasal 10. [T teks resmi; penafsiran tingkat risiko = OPINI]
6. **Integritas data:** waktu otoritatif dari server (simpan UTC + zona tenant), jejak koreksi tidak menimpa (append-only), kunci/penutupan absensi saat periode payroll dikunci, idempotensi klik ganda. Ini praktik industri; tidak ada sumber vendor yang mendokumentasikan detail internalnya secara terbuka. [B, OPINI berbasis praktik umum]
7. **Pembanding utama Indonesia** (Talenta, Gadjian/GadjianKu-Hadirr, HashMicro) sama-sama menawarkan GPS+geofence+selfie/face recognition, shift, lembur dengan persetujuan, cuti terintegrasi payroll. Fitur offline-sync, live tracking, dan deteksi mock location adalah fitur *aplikasi mobile native* mereka. [B, klaim vendor]
8. **Rekomendasi produk kecil-menengah:** wajib: jam server, geofence+akurasi minimum, jadwal/shift dengan lintas tengah malam, kalender libur per tenant, koreksi dengan persetujuan, lembur dengan persetujuan, kunci periode. Disarankan: selfie sebagai bukti (tanpa pencocokan wajah di fase awal), pengikatan perangkat ringan, rekap anomali. Opsional: face recognition, QR/kiosk, sinkronisasi mesin fingerprint, offline.

## 2. Tabel pembanding fitur

Kolom ketiga menilai untuk produk kecil-menengah. "Ada" = diklaim di sumber vendor yang saya baca; "tidak ditemukan" berarti tidak muncul pada halaman yang saya baca, bukan berarti fiturnya tidak ada.

| Fitur | Pembanding yang memilikinya (sumber) | Untuk produk kecil-menengah |
|---|---|---|
| GPS + geofence (radius per lokasi, banyak lokasi per karyawan) | Talenta [T-vendor], GadjianKu (tolak otomatis di luar koordinat terdaftar), BambooHR (geofencing, matriks integrasi) | **Wajib** |
| Selfie saat absen (wajib/opsional per tim) | Talenta | **Disarankan** |
| Face recognition + liveness | Talenta, Hadirr/Gadjian (komplementer GPS), greytHR (live selfie), Personio (kamera tablet pada Entrance App) | Opsional (risiko PDP tinggi) |
| Deteksi mock/fake GPS + peringatan ke HR | HashMicro (klaim), Talenta (validasi) | Opsional untuk web; butuh native |
| QR / kiosk / tablet bersama | Personio (tablet/laptop berkamera, terminal Halion), lainnya tidak ditemukan | Opsional |
| Sinkron mesin fingerprint | Personio (konektor terminal); Indonesia: tidak ditemukan pada halaman yang dibaca | Opsional |
| Pembatasan IP/jaringan | BambooHR (Network/IP restrictions) | Disarankan (untuk absen kantor) |
| Aturan jam (tidak boleh absen terlalu dini), pembulatan | BambooHR (Clock rules, Hours rounding) | **Wajib** (dapat dikonfigurasi) |
| Shift reguler/malam/ganda/bergilir, multi-lokasi | Talenta | **Wajib** |
| Dinas luar / hybrid / WFH | Talenta (absensi dinas), GadjianKu | **Wajib** (tipe lokasi kerja) |
| Lembur: pengajuan, persetujuan mulai/selesai, hitung otomatis ke payroll | Talenta, GadjianKu | **Wajib** (dasar hukum PP 35/2021 Pasal 28) |
| Koreksi absen: pengajuan + persetujuan | Talenta (disebut di hasil pencarian, tidak pada halaman fitur); BambooHR (manager approval) | **Wajib** |
| Cuti/izin terintegrasi (saldo, persetujuan) | Talenta | **Wajib** |
| Offline clock-in lalu sinkron (GPS tetap butuh online) | Talenta (aplikasi mobile) | Opsional; terbatas di web |
| Live tracking lokasi selama jam kerja | Talenta | **Tidak disarankan** (minimisasi, PDP) |
| Notifikasi/push alert | BambooHR | Disarankan |
| Integrasi payroll (potongan terlambat/alpa, uang makan/transport per hadir) | Talenta (lembur otomatis ke payroll), Rippling (sinkron payroll) | **Wajib** |
| Laporan/rekap/ekspor | Semua | **Wajib** |

Sumber utama: [Talenta absensi](https://www.talenta.co/fitur/attendance-management/aplikasi-absensi-kehadiran-karyawan-online/), [Talenta cara absen](https://www.talenta.co/blog/cara-absensi-online-mudah-dengan-talenta/), [Panduan GadjianKu (intercom, tidak dapat saya buka penuh: 401; isinya hanya dari ringkasan hasil pencarian)](https://intercom.help/GadjianHQ/id/articles/12673145-absensi-gadjianku-cara-aktifkan-fitur-mengelola-pengaturan-kebijakan-absen), [Gadjian absensi selfie](https://www.gadjian.com/blog/2023/10/24/absensi-selfie/), [HashMicro fake GPS](https://www.hashmicro.com/id/blog/fake-gps/), [BambooHR matriks time tracking](https://www.bamboohr.com/integrations/time-tracking-comparison-matrix-elite-partners), [Personio time tracking](https://personio.com/product/attendance-tracking/).

Tidak ditemukan / tidak terverifikasi: KaryaOne, Kredibel, Jurnal HR, Factorial (geolocation), Deel, Rippling (geofence/koreksi), UKG/Kronos (pembulatan, grace period). [X] Jangan jadikan klaim untuk produk-produk tersebut.

## 3. Cakupan 1: Pembanding produk (rincian)

- **Talenta** [B, klaim vendor]: Live Attendance, GPS, geofencing (titik + radius, satu karyawan boleh banyak lokasi), selfie wajib/opsional per tim, face recognition + liveness, live tracking, offline clock-in dengan sinkron nanti ("validasi GPS memerlukan koneksi internet"), shift reguler/malam/ganda/istirahat, absensi dinas, lembur terintegrasi payroll, sebagian fitur butuh paket Plus/360. Sumber: [Talenta](https://www.talenta.co/fitur/attendance-management/aplikasi-absensi-kehadiran-karyawan-online/). Ulasan pesaing ([Jibble](https://www.jibble.io/id/review/mekari-talenta)) mengeluhkan error live attendance; itu sumber bias pesaing, tanpa uji independen.
- **Gadjian/GadjianKu/Hadirr** [B]: penolakan otomatis absen di luar koordinat GPS (termasuk absen lembur), persetujuan mulai/selesai lembur, kewajiban absen keluar untuk tanggal lampau; face recognition sebagai pelengkap GPS pada Hadirr. Koreksi absen dan deteksi fake GPS: [X] tidak ditemukan pada sumber Gadjian.
- **HashMicro** [B]: mengklaim deteksi aplikasi lokasi palsu dengan peringatan ke HR, geotagging, kombinasi dengan biometrik. Artikel sendiri mengakui mekanisme teknis tidak dijelaskan dan GPS "sering tampak valid". [Sumber](https://www.hashmicro.com/id/blog/fake-gps/)
- **BambooHR** [B]: pembatasan jaringan/IP, verifikasi identitas karyawan, clock rules (tidak boleh absen terlalu awal), pembulatan jam, geofencing, persetujuan manajer, notifikasi.
- **Personio** [B]: jam masuk via desktop, aplikasi, tablet/laptop berkamera (Entrance App), terminal fisik Datafox/Halion, pengaturan istirahat lanjutan.
- **Rippling:** hanya "time tracking sinkron payroll" [B]; sisanya [X].

## 4. Cakupan 2: Anti-kecurangan dan verifikasi

### 4.1 Ancaman dan mitigasi

| Ancaman | Mitigasi server/web | Realistis di web? |
|---|---|---|
| Lokasi palsu (mock location) | Geofence + `accuracy` maksimum; tanda anomali: lompatan lokasi, koordinat identik berulang, lokasi tidak sesuai IP kantor; tinjauan HR | Hanya heuristik. Tidak ada flag mock-location di browser. (PRAKTIK INDUSTRI: [HashMicro](https://www.hashmicro.com/id/blog/fake-gps/) merekomendasikan analisis riwayat lokasi) |
| Buddy punching (titip absen) | Selfie sebagai bukti + tinjauan; opsional pencocokan wajah; pengikatan perangkat; satu sesi login aktif per karyawan | Sebagian. Face match di browser/serverside bisa, tapi liveness dan serangan injeksi sulit |
| Jam perangkat dimanipulasi | Abaikan waktu klien; stempel waktu server. Simpan waktu klien hanya sebagai metadata untuk deteksi selisih | Ya |
| Berbagi akun/kredensial | Pengikatan perangkat (cookie/token terdaftar + persetujuan HR untuk perangkat baru), notifikasi saat login perangkat baru | Ya (ringan) |
| Absen jarak jauh via foto lama | Selfie harus lewat `getUserMedia` (kamera langsung), bukan unggah berkas; metadata waktu server | Sebagian; tetap bisa diakali lewat kamera virtual |
| Klik ganda/replay | Kunci idempotensi per aksi | Ya |

### 4.2 Geolocation API (fakta)
- Hanya tersedia di secure context (HTTPS) dan butuh izin pengguna eksplisit. [T: [MDN](https://developer.mozilla.org/en-US/docs/Web/API/GeolocationCoordinates/accuracy), [W3C](https://www.w3.org/TR/geolocation-api/)]
- Spesifikasi W3C tidak menjamin posisi yang dikembalikan adalah posisi perangkat sebenarnya (API netral terhadap sumber lokasi). [T: W3C]
- `coords.accuracy` dalam meter dengan tingkat kepercayaan 68% (bukan 95%). Karena itu aturan "tolak jika accuracy > N meter" dan "geofence + accuracy" wajib dipertimbangkan bersama, mis. diterima bila jarak ke pusat - accuracy <= radius atau, lebih ketat, jarak + accuracy <= radius. [T: MDN; pilihan rumus = OPINI]
- Browser dapat mengembalikan posisi tersimpan (cache) kecuali `maximumAge: 0`. `enableHighAccuracy` meminta GPS, lebih lambat dan boros baterai. [T: W3C untuk caching; MDN halaman terkait tidak membahas enableHighAccuracy, rincian dari pengetahuan umum = B]
- iOS: semua browser memakai WebKit; ada laporan tunggal PWA iOS 26 menolak lokasi padahal Safari biasa berhasil ([forum Apple](https://developer.apple.com/forums/thread/804381)). [B]
- Tidak ada geolokasi latar belakang untuk web; hanya saat halaman terbuka. (pengetahuan umum; tidak ada sumber terverifikasi dari pencarian) [B]
- Kamera: `getUserMedia` memerlukan HTTPS dan izin; resolusi hanya "permintaan", browser menegosiasikan ([Veridas](https://docs.veridas.com/sap-sdk/html/v6.8/integration/specifications/)). Vendor liveness (AWS Rekognition, Idemia, VIDA) menyediakan SDK web, artinya liveness di web mungkin dengan layanan pihak ketiga (biaya + transfer data biometrik ke luar negeri, perhatikan UU PDP Pasal 56). [B]

## 5. Cakupan 3: Aturan bisnis yang dapat diatur per perusahaan

Kunci pengaturan usulan ada pada bagian 9. Poin desain:

- **Zona waktu:** simpan instan sebagai `timestamptz` (UTC); tenant punya zona bawaan (`Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`); lokasi dapat menimpa zona. "Hari kerja" ditentukan oleh `work_date` yang dihitung dari zona lokasi/tenant, bukan UTC. Indonesia memiliki 3 zona (WIB/WITA/WIT) [B, pengetahuan umum].
- **Kalender libur:** libur nasional + cuti bersama (SKB 3 Menteri, berubah tiap tahun) + libur perusahaan; seed per tahun, bisa diedit per tenant. Sumber resmi SKB tahunan tidak saya verifikasi [B]. PP 35/2021 Pasal 26(2) membedakan lembur pada hari libur resmi/istirahat mingguan dari batas 4/18 jam. [T]
- **Jam kerja:** hukum: 7 jam/hari 40 jam/minggu (6 hari kerja) atau 8 jam/hari 40 jam/minggu (5 hari kerja); sektor tertentu boleh kurang/lebih (Pasal 23); pelaksanaan diatur dalam PK/PP/PKB (Pasal 21 ayat 4). [T, [PP 35/2021](https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf) Pasal 21-25]. Istirahat mingguan 1 hari (6 hari kerja) atau 2 hari (5 hari kerja) (Pasal 22). [T]
- **Istirahat antar jam kerja** (30 menit setelah 4 jam terus-menerus, UU 13/2003 Pasal 79): dari pengetahuan umum, tidak saya verifikasi pada teks resmi. [B]
- **Jadwal shift:** tetap, bergilir (pola rotasi), fleksibel (jam inti + total jam), lintas tengah malam (shift milik hari mulai; `work_date` = tanggal mulai shift).
- **Jendela absen sah:** boleh masuk mulai X menit sebelum shift, batas akhir absen masuk, batas absen pulang setelah shift; di luar jendela = perlu koreksi/ditandai. (BambooHR "Can't clock in early" sebagai contoh clock rules.) [B]
- **Definisi status harian (opini desain; bawaan harus diatur tenant):** terlambat = masuk > mulai shift + toleransi; pulang cepat = pulang < akhir shift - toleransi; setengah hari = jam kerja efektif < ambang; alpa = tidak ada absen dan tidak ada cuti/izin/libur; durasi minimum agar sesi dianggap sah.
- **Absen di hari libur:** pilihan tenant: tolak / catat sebagai lembur menunggu persetujuan / catat sebagai kehadiran hari libur.
- **Lembur:** hanya dari perintah + persetujuan; tanpa persetujuan jam ekstra tidak dihitung (opini desain berdasarkan Pasal 28). Batas 4 jam/hari, 18 jam/minggu sebagai peringatan (tidak berlaku pada istirahat mingguan/libur resmi). Pengecualian upah lembur untuk golongan jabatan tertentu bila diatur PK/PP/PKB; bila tidak diatur, tetap wajib bayar (Pasal 27 ayat 4-5). [T]
- **Kebijakan koreksi:** batas hari ke belakang, alasan wajib, lampiran opsional, siapa menyetujui (atasan langsung, lalu HR untuk > N hari), tidak bisa menyetujui koreksi diri sendiri, tidak bisa pada periode terkunci.
- **Retensi:** UU PDP mewajibkan data dimusnahkan/dihapus setelah masa retensi berakhir kecuali ditentukan lain (prinsip Pasal 16 ayat 2: data dimusnahkan/dihapus setelah masa retensi berakhir atau atas permintaan subjek, kecuali ditentukan lain peraturan; lihat juga Pasal 42-44; nomor huruf butir dari OCR, verifikasi ulang). Lama retensi data absensi/ketenagakerjaan di Indonesia: [X] tidak saya temukan angka resmi. Bawaan usulan: rekap absensi disimpan selama relasi kerja + periode retensi dokumen ketenagakerjaan/pajak yang ditentukan penasihat hukum; foto selfie dan koordinat mentah retensi pendek (mis. 90 hari) = OPINI.

## 6. Cakupan 4: Integritas data dan audit

PRAKTIK INDUSTRI + OPINI (tidak ada dokumentasi vendor publik yang memerinci internal; [B]):

1. **Sumber waktu:** `server_received_at timestamptz` default `now()` dari DB; `client_time` dan `client_tz` hanya metadata. Tolak/tandai bila |client - server| > ambang.
2. **Kejadian mentah append-only:** tabel `attendance_events` tanpa UPDATE/DELETE (trigger, selaras dengan standar proyek: append-only termasuk TRUNCATE). Koreksi = kejadian baru bertipe `correction` yang merujuk kejadian asli, atau status `voided` melalui tabel pendamping; jangan menimpa.
3. **Jejak koreksi:** siapa (pemohon, penyetuju), kapan, nilai sebelum/sesudah, alasan, IP. Tabel `attendance_correction_requests` (immutable setelah diputuskan) + audit log.
4. **Penguncian periode:** saat periode payroll dikunci, absensi tanggal dalam periode itu tidak boleh dikoreksi; perubahan setelahnya berupa penyesuaian di periode berjalan (pola sama dengan prinsip proyek: dokumen menyalin nilai saat dibuat, riwayat tidak berubah).
5. **Idempotensi:** klien membuat `idempotency_key` (UUID) per ketukan; `UNIQUE(tenant_id, idempotency_key)`; balasan ulang mengembalikan hasil yang sama. Tambah pagar bisnis: tolak "masuk" bila sesi terbuka sudah ada.
6. **Kunci unik / banyak sesi:** `attendance_sessions(employee_id, work_date, seq)` dengan `UNIQUE`; maksimal satu sesi terbuka per karyawan (indeks unik parsial `WHERE clock_out_at IS NULL`). Banyak sesi sehari didukung (mis. shift terpisah). Lintas tengah malam: sesi tetap milik `work_date` mulai.
7. **Offline di web:** tidak disarankan sebagai bawaan. Antrean lokal (IndexedDB) menyimpan waktu klien yang tidak dapat dipercaya, dan GPS tetap perlu online (Talenta sendiri menyatakan itu). Bila diberikan: tandai `offline=true`, waktu klien sebagai klaim, tinjauan manual, batas usia antrean. [B]

## 7. Cakupan 5: Kepatuhan dan privasi Indonesia

Sumber teks resmi: [UU 27/2022 (JDIH Kemenkeu)](https://jdih.kemenkeu.go.id/download/46c17b53-4a45-411c-9b76-c6799e5769fc/UU_Nomor_27_Tahun_2022%20Perlindungan%20Data%20Pribadi.pdf) (diekstrak, OCR agak berantakan; nomor pasal saya cocokkan dengan ringkasan [Wikisource](https://id.wikisource.org/wiki/Undang-Undang_Republik_Indonesia_Nomor_27_Tahun_2022)); [PP 35/2021](https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf).

### 7.1 UU PDP (UU 27/2022) [T, teks resmi]
- **Pasal 4(2):** data spesifik = kesehatan, **biometrik**, genetika, catatan kejahatan, anak, keuangan pribadi, dll. Data lokasi tidak disebut; masuk data umum/"dikombinasikan" bila mengidentifikasi seseorang (Pasal 4(3) huruf f). Penjelasan Pasal 10 menyebut "lokasi atau pergerakan" sebagai unsur pemrofilan. Kesimpulan saya (OPINI): lokasi absensi = data pribadi biasa, tetapi live tracking mendekati pemantauan sistematis (Pasal 34(2) huruf d).
- **Pasal 20(1-2):** wajib punya dasar pemrosesan: persetujuan eksplisit; pemenuhan perjanjian; kewajiban hukum; kepentingan vital; tugas publik; kepentingan yang sah. Untuk absensi biasa dasar paling tepat = pemenuhan perjanjian kerja/kewajiban hukum (kehadiran, lembur Pasal 28(3) PP 35). Untuk biometrik, persetujuan eksplisit lebih aman karena sensitif; sulit "bebas" dalam relasi kerja (OPINI; perlu nasihat hukum).
- **Pasal 16(2):** pemrosesan terbatas dan spesifik, sesuai tujuan, akurat, dapat dipertanggungjawabkan (minimisasi). **Pasal 28:** sesuai tujuan. **Pasal 29:** akurasi dan kelengkapan.
- **Pasal 34:** wajib penilaian dampak (DPIA) untuk risiko tinggi: data spesifik, skala besar, pemantauan sistematis, teknologi baru, keputusan otomatis berdampak signifikan.
- **Pasal 39:** keamanan sistem elektronik andal. **Pasal 42-44:** akhiri pemrosesan saat retensi/tujuan tercapai/permintaan subjek; hapus dan musnahkan. **Pasal 46:** pemberitahuan kegagalan pelindungan paling lambat 3x24 jam ke subjek dan lembaga. **Pasal 53:** wajib menunjuk pejabat PDP bila pemantauan teratur skala besar atau data spesifik skala besar.
- **Pasal 5-15:** hak subjek (informasi, koreksi, akses, hapus, tarik persetujuan, keberatan atas keputusan otomatis, dll).
- **Kewajiban ganda multi-tenant (OPINI):** perusahaan klien = pengendali; penyedia SaaS = prosesor (diatur perjanjian). Peraturan pelaksana UU PDP dan lembaga PDP: status terkini [X] tidak diverifikasi.
- **Implikasi desain:** sakelar selfie/face per tenant; persetujuan tercatat dengan versi teks + waktu; ekspor/hapus data subjek; retensi selfie pendek; foto disimpan di penyimpanan privat dan dilayani lewat controller berotorisasi; koordinat disimpan seperlunya (bisa dibulatkan setelah N hari); tanpa live tracking bawaan.

### 7.2 Ketenagakerjaan [T, PP 35/2021]
- **Pasal 21:** 7 jam/hari + 40 jam/minggu (6 hari) atau 8 jam/hari + 40 jam/minggu (5 hari); pelaksanaan diatur PK/PP/PKB.
- **Pasal 22:** istirahat mingguan 1 hari (6 hari kerja) atau 2 hari (5 hari kerja).
- **Pasal 23-25:** sektor/pekerjaan tertentu boleh waktu kerja kurang (fleksibel, di luar lokasi) atau lebih (ditetapkan Menteri).
- **Pasal 26:** lembur maks 4 jam/hari dan 18 jam/minggu, tidak termasuk lembur pada istirahat mingguan/hari libur resmi.
- **Pasal 27:** wajib bayar upah lembur bila melebihi waktu kerja; pengecualian golongan jabatan tertentu (pemikir, perencana, pelaksana, pengendali; waktu tidak terbatas; upah lebih tinggi) bila diatur; bila tidak diatur, wajib bayar.
- **Pasal 28:** harus ada perintah pengusaha dan persetujuan pekerja **tertulis dan/atau melalui media digital** (dapat berupa daftar bersedia lembur yang ditandatangani); pengusaha **harus membuat daftar pelaksanaan lembur** (nama + lamanya). Ini satu-satunya kewajiban pencatatan yang eksplisit yang saya temukan.
- **Pasal 29:** upah lembur, istirahat secukupnya, makanan/minuman >= 1.400 kkal bila lembur >= 4 jam (tidak boleh diganti uang).
- Pasal 31-33 (rumus upah lembur) ada di PP yang sama, tidak saya uraikan; disarankan modul payroll memakai rumus sumber resmi.
- **Kewajiban umum mencatat kehadiran/jam kerja:** [X] tidak ditemukan pasal eksplisit dalam sumber yang saya baca (hasil pencarian hanya menemukan Pasal 28(3) untuk lembur). Jangan menyatakan "diwajibkan hukum" tanpa pengecekan lanjutan. Pemotongan upah diatur PP 36/2021 Pasal 63 (denda, ganti rugi, uang muka; harus sesuai PK/PP/PKB) per [hukumonline](https://www.hukumonline.com/klinik/a/bolehkah-gaji-dan-tunjangan-dipotong-karena-lupa-absen-lt5e05731b38bd2/) [B: hanya dari ringkasan pencarian]. Potongan terlambat/alpa harus berdasar aturan perusahaan yang tertulis (OPINI).
- PP 36/2021 mungkin sudah diubah (PP 51/2023) atau diganti (PP 49/2025 disebut di WageIndicator, teks kacau) [B]; verifikasi sebelum mengunci aturan potongan.
- UU 13/2003 Pasal 77-78 (persetujuan lembur, 40 jam) sebagaimana diubah UU 6/2023: konsisten dengan PP 35 [B, lewat pencarian sekunder].

## 8. Cakupan 6: Praktik UX

Semua bagian ini OPINI/PRAKTIK INDUSTRI kecuali disebut.

**Layar absen karyawan (mobile-first):**
- Satu layar, satu tombol utama yang berubah menurut keadaan: "Absen masuk" -> "Absen pulang" -> (di luar jendela) tombol dinonaktifkan dengan alasan ("Absen masuk dibuka 07:00").
- Tampilkan jam **server** (sinkron saat dimuat, ditampilkan dengan offset) dan tanggal dalam zona lokasi; nama shift dan jam; status hari ini (belum absen/sudah masuk 08:02/terlambat 2 menit).
- Lokasi: status terverifikasi ("Di dalam area Kantor Pusat, akurasi 12 m") atau alasan gagal dengan tindakan ("Dekatkan ke jendela, aktifkan GPS"). Bila izin lokasi ditolak, tunjukkan cara mengaktifkan.
- Umpan balik jelas setelah ketuk: indikator proses, tombol nonaktif saat memproses (cegah klik ganda), hasil (berhasil + jam server) atau galat spesifik; jangan hilang ketika jaringan lambat.
- Riwayat sendiri: daftar bulan berjalan, status per hari, tombol "Ajukan koreksi" pada hari bermasalah.
- Selfie: pratinjau kamera langsung, ulangi, tanpa unggah berkas; teks persetujuan singkat saat pertama.
- Aksesibilitas: label terikat, target sentuh >= 40px, status tidak hanya warna, kontras tema gelap/terang, teks Indonesia.

**Manajer:** tim hari ini (hadir/terlambat/belum/cuti/dinas), antrean persetujuan koreksi dan lembur dengan konteks (jadwal, kejadian mentah, alasan), tindakan massal, tidak dapat menyetujui milik sendiri.

**HR/Admin:** rekap periodik per karyawan/departemen, daftar anomali (lokasi mencurigakan, perangkat baru, selisih jam klien-server, absen di luar jendela, lembur tanpa persetujuan, jam > batas), ekspor (diaudit), kunci periode, manajemen jadwal/kalender/lokasi.

**Pengingat:** notifikasi 10-15 menit sebelum shift bila belum absen; ingatkan lupa absen pulang di akhir hari; web push terbatas di iOS PWA (OPINI, [B]); alternatif: email/WhatsApp (biaya, privasi nomor).

## 9. Dapat dikonfigurasi per perusahaan (usulan kunci + bawaan wajar)

Semua nilai bawaan = OPINI desain, kecuali hukum disebut. Simpan sebagai tabel pengaturan per tenant (satu baris, versioned `effective_from` untuk yang memengaruhi gaji).

| Kunci | Bawaan | Catatan |
|---|---|---|
| `timezone` | `Asia/Jakarta` | dapat ditimpa per lokasi |
| `work_week_days` / `weekly_hours` | 5 hari, 40 jam | hukum: 40 jam/minggu (PP 35 Pasal 21) |
| `holiday_calendar_mode` | nasional + cuti bersama + perusahaan | diedit per tenant per tahun |
| `schedule_type` (per karyawan/grup) | `fixed` | `fixed`, `rotating`, `flexible` |
| `clock_in_early_window_min` | 60 | boleh absen masuk sebelum shift |
| `clock_in_late_cutoff_min` | 240 setelah mulai shift | lewat itu = harus koreksi |
| `clock_out_late_window_min` | 240 | |
| `late_grace_min` | 0 atau 5 | |
| `early_leave_grace_min` | 0 | |
| `half_day_threshold_hours` | 4 | |
| `min_session_minutes` | 5 | cegah masuk-pulang beruntun |
| `max_open_session_hours` | 16 | tutup/tandai sesi lupa pulang |
| `multiple_sessions_per_day` | true | |
| `break_mode` / `break_minutes` | `fixed_deduction`, 60 | atau absen istirahat |
| `rounding_mode` / `rounding_minutes` | `none` | pembulatan hanya untuk hitung, kejadian mentah tidak berubah |
| `location_required` | true | per tipe kerja (WFO/WFH/dinas) |
| `geofence_radius_m` (per lokasi) | 100 | |
| `max_gps_accuracy_m` | 50 | tolak/tandai bila lebih buruk |
| `outside_geofence_action` | `reject` | atau `flag` (butuh persetujuan) |
| `wfh_mode` | `allowed_with_selfie` | |
| `field_work_requires_approval` | true | dinas luar |
| `selfie_mode` | `optional` | `off`, `optional`, `required` |
| `face_match_enabled` | false | risiko PDP, butuh persetujuan + DPIA |
| `device_binding` | `soft` | `off`, `soft` (peringatan), `strict` (persetujuan HR) |
| `ip_allowlist` | kosong | |
| `holiday_attendance_action` | `overtime_pending` | `reject`, `overtime_pending`, `count_present` |
| `overtime_requires_approval` | true | mengikuti PP 35 Pasal 28 |
| `overtime_daily_cap_h` / `weekly_cap_h` | 4 / 18 | PP 35 Pasal 26; peringatan |
| `overtime_min_minutes` | 30 | |
| `correction_max_days_back` | 7 | |
| `correction_reason_required` | true | |
| `correction_approver` | `direct_manager` | tambah `hr` bila > N hari |
| `correction_blocked_when_period_locked` | true | tidak dapat dimatikan |
| `late_deduction_rule`, `absent_deduction_rule` | nonaktif | tertulis, `effective_from` |
| `meal_transport_allowance_basis` | `per_present_day` | |
| `raw_location_retention_days` | 90 | OPINI |
| `selfie_retention_days` | 90 | OPINI |
| `attendance_record_retention_months` | 60 | OPINI; verifikasi hukum |
| `notifications` | masuk/pulang/persetujuan | |

## 10. Yang realistis untuk web vs butuh aplikasi native

| Kemampuan | Web (Next.js, PWA) | Perlu native |
|---|---|---|
| Geofence saat absen (posisi satu kali) | Ya (HTTPS, izin) | |
| Akurasi minimum, jarak ke titik | Ya | |
| Deteksi mock location | Tidak ada flag; hanya heuristik server | Ya (API Android `isMock`; pengetahuan umum [B]) |
| Device attestation/integritas | Tidak | Ya (Play Integrity/App Attest; [B]) |
| Pengikatan perangkat kuat | Lemah (cookie/token dapat dipindah) | Ya |
| Selfie dari kamera langsung | Ya (`getUserMedia`) | |
| Pencocokan wajah | Mungkin (server atau SDK) | Lebih baik di native |
| Liveness kuat | Via SDK web pihak ketiga, terbatas | Lebih kuat di native |
| Lokasi latar belakang / live tracking | Tidak | Ya |
| Notifikasi push | Terbatas (iOS PWA) | Andal |
| Offline queue | Bisa (IndexedDB) tapi waktu tidak tepercaya | Lebih baik |
| QR/kiosk tablet bersama | Ya (halaman kiosk, token perangkat) | |
| Mesin fingerprint | Lewat server/konektor agen | Perangkat keras |

## 11. Cakupan 7: Rekomendasi arsitektur (Go + PostgreSQL + Next.js)

Semua = OPINI/PRAKTIK; kolom `tenant_id` di setiap tabel dengan RLS atau filter wajib.

**Tabel inti**
- `work_locations(id, tenant_id, name, lat, lng, radius_m, timezone, is_active)` + `employee_locations(employee_id, location_id)`.
- `shifts(id, tenant_id, name, start_time, end_time, crosses_midnight, break_minutes, grace_late, grace_early, effective_from)`.
- `schedule_assignments(id, tenant_id, employee_id, work_date, shift_id | null, source, locked)` untuk jadwal tetap/bergilir; template pola terpisah (`shift_patterns`).
- `holiday_calendar(id, tenant_id | null, date, name, type)`.
- `attendance_events` (mentah, append-only): `id, tenant_id, employee_id, event_type (in|out|break_start|break_end|correction_in|correction_out|void), server_at timestamptz, client_at, work_date, location_id, lat, lng, accuracy_m, distance_m, geofence_ok, device_id, ip, selfie_path, source (web|kiosk|import|correction), idempotency_key, request_id, created_by`.
- `attendance_days` (rekap turunan, cache): `employee_id, work_date, shift_id, first_in, last_out, worked_min, late_min, early_leave_min, status, overtime_min_approved, computed_at, policy_version`. Dapat dihitung ulang.
- `attendance_correction_requests`: `id, employee_id, work_date, requested_in, requested_out, reason, status, requested_by, decided_by, decided_at, decision_note, applied_event_ids`.
- `overtime_requests`: `employee_id, work_date, planned_start/end, ordered_by, employee_consent_at, status, actual_minutes`; daftar pelaksanaan lembur (PP 35 Pasal 28(3)) = view atas tabel ini.
- `employee_devices`: `id, employee_id, fingerprint_hash, label, first_seen, approved_by, revoked_at`.
- `attendance_settings` (satu baris per tenant, singleton + seed) dan `attendance_period_locks(tenant_id, period, locked_at, locked_by)`.
- `audit_log` append-only (sudah menjadi standar proyek).

**Aturan unik dan indeks**
- `UNIQUE(tenant_id, idempotency_key)` pada `attendance_events`.
- Indeks unik parsial: satu sesi terbuka per karyawan.
- `UNIQUE(employee_id, work_date)` pada `attendance_days`; `UNIQUE(employee_id, work_date)` pada `schedule_assignments` bila satu shift/hari (longgarkan bila split shift).
- Indeks: `(tenant_id, employee_id, work_date)`, `(tenant_id, work_date)` untuk tim hari ini, `(tenant_id, status, created_at)` untuk antrean persetujuan.
- `CHECK` untuk lat/lng, `accuracy_m >= 0`; FK `restrictOnDelete`; trigger blok UPDATE/DELETE/TRUNCATE pada `attendance_events` dan `audit_log`.

**Diturunkan, bukan disimpan sebagai kebenaran:** terlambat/pulang cepat/alpa/setengah hari, menit lembur yang layak, hitungan potongan, uang makan/transport. Payroll membaca `attendance_days` hanya untuk periode terkunci, dan salinan nilai yang dipakai disimpan pada dokumen payroll (selaras prinsip "dokumen menyalin nilai saat dibuat").

**Alur**: `POST /attendance/clock` (idempotency key, selfie opsional) -> Go memeriksa jadwal, jendela, geofence, akurasi, sesi terbuka -> menulis event (transaksi + audit) -> menghitung ulang `attendance_days` untuk hari itu. Pekerjaan terjadwal: tutup sesi lupa pulang, tandai alpa, kirim pengingat, hapus selfie sesuai retensi.

## 12. Pertanyaan keputusan untuk pemilik produk

1. Apakah face recognition/pencocokan wajah masuk lingkup? Bila ya, apakah siap dengan DPIA, persetujuan eksplisit, dan opsi non-biometrik untuk karyawan yang menolak? (Bila tidak: selfie sebagai bukti saja.)
2. Apakah absen hanya via web/PWA, atau akan ada aplikasi native kelak? Ini menentukan apakah janji "deteksi fake GPS" boleh dipasarkan.
3. Pemrosesan di mana: apakah penyedia layanan liveness/face pihak ketiga (luar negeri) dapat diterima (UU PDP Pasal 56)?
4. Tingkat risiko dibiarkan terbuka: absen di luar geofence = tolak, atau tandai untuk persetujuan?
5. Siapa yang menjadi penyetuju koreksi, dan batas hari mundur bawaan? Boleh koreksi periode yang sudah terhitung payroll (dengan penyesuaian periode berikutnya)?
6. Absen pada hari libur: bawaan tolak, lembur menunggu persetujuan, atau hadir biasa?
7. Apakah potongan terlambat/alpa dan uang makan/transport per hari hadir akan dihitung otomatis di payroll? Siapa pemilik aturan (tenant) dan bagaimana versi `effective_from`?
8. Apakah perlu dukungan offline di web (dengan konsekuensi waktu tidak tepercaya) atau cukup "wajib online"?
9. Retensi default selfie, koordinat mentah, dan rekap absensi? (Perlu nasihat hukum; saya tidak menemukan angka resmi.)
10. Peran penyedia: apakah produk diposisikan sebagai prosesor data bagi tenant (perlu perjanjian pemrosesan data, SOP breach 3x24 jam)?
11. Jenis jadwal yang wajib di rilis awal: tetap saja, atau juga bergilir/fleksibel dan shift lintas tengah malam?
12. Apakah perlu kiosk/tablet bersama dan impor mesin fingerprint di fase awal?

## 13. Lampiran: peta keyakinan klaim penting

| Klaim | Keyakinan | Sumber |
|---|---|---|
| Lembur maks 4 jam/hari, 18 jam/minggu | T | PP 35/2021 Pasal 26 |
| Lembur butuh perintah + persetujuan tertulis/digital; daftar pelaksanaan lembur | T | PP 35/2021 Pasal 28 |
| 40 jam/minggu (7/6 atau 8/5) | T | PP 35/2021 Pasal 21 |
| Biometrik = data pribadi spesifik; dasar pemrosesan Pasal 20; DPIA Pasal 34 | T | UU 27/2022 (JDIH Kemenkeu) |
| Lokasi bukan data spesifik di Pasal 4 | T (teks), penafsiran OPINI | UU 27/2022 |
| Geolocation hanya HTTPS, izin pengguna, tidak menjamin posisi asli | T | MDN, W3C |
| `accuracy` = meter, kepercayaan 68% | T | MDN |
| Fitur Talenta/GadjianKu/HashMicro | B (klaim vendor) | halaman vendor |
| Kewajiban umum mencatat absensi | X | tidak ditemukan |
| Angka retensi data absensi | X | tidak ditemukan |
| KaryaOne, Kredibel, Jurnal HR, Factorial, Deel, Kronos | X | tidak ditemukan |
| Mock-location tidak dapat dideteksi di browser | B (kesimpulan dari spesifikasi W3C + pengetahuan umum) | W3C |


---

# Lampiran D: Analisis celah absensi saat ini

# Analisis Celah Modul Absensi (read-only)

Sumber: kode di `backend/` dan `frontend/src/`, serta SELECT pada `payroll_db` (tanggal data: 2026-11-29). Tidak ada file proyek atau data yang diubah.
Singkatan: `HA` = `backend/internal/delivery/http/handlers_attendance.go`, `AT` = `backend/internal/domain/attendance/attendance.go`, `CD` = `.../handlers_payroll_calc_data.go`.

## 1. Skema dan data

Migrasi tunggal: `backend/migrations/019_attendance.sql`. Tidak ada migrasi absensi lain.

| Tabel | Kolom penting | Constraint / indeks |
|---|---|---|
| `attendance_records` | company_id, employee_external_id (varchar100, tanpa FK ke karyawan), work_date DATE, clock_in/clock_out TIMESTAMPTZ, late_minutes, early_leave_minutes, source (`self`/`correction`), note, corrected_by (FK users), created_at, updated_at | UNIQUE (company_id, employee_external_id, work_date); CHECK clock_out >= clock_in; indeks (company_id, work_date) |
| `shifts` | name, start_min, end_min (0..1439, `end > start`), grace_min (0..120, bawaan 10), is_default, is_active | UNIQUE (company_id,name); unique parsial satu shift bawaan per perusahaan |
| `shift_assignments` | employee_external_id, shift_id (RESTRICT), effective_from | UNIQUE (company_id, employee_external_id, effective_from) |
| `holidays` | company_id (NULL = nasional), date, name, is_joint_leave, year | hanya indeks `idx_holidays_date`; TIDAK ada UNIQUE (date, company) |

Yang TIDAK ada: kolom zona waktu (di `companies` maupun `shifts`), lokasi kantor/geofence, koordinat, foto/selfie, ID perangkat, IP, tabel jadwal bulanan/rotasi, riwayat koreksi (nilai lama), tabel penguncian absensi per periode, hak `source` selain `self`/`correction`.

Data nyata (SELECT):
- 33.901 baris, 74 karyawan, 2025-01-01 s.d. 2026-11-29, satu perusahaan (`companies` = 1). Semua `source='self'`; tidak ada satu pun koreksi HR. Semua baris punya clock_in dan clock_out.
- Per hari ISO: Sen 6.743, Sel 6.740, Rab 6.808, Kam 6.806, Jum 6.803, Sab 0, **Min 1**. Baris Minggu itu adalah 2026-11-29 (hari ini), `EMP-ADM-01`, masuk 18:44:42 pulang 18:44:44 (durasi 2 detik), `late_minutes = 644` (sisa uji manual). Ini bukti langsung bahwa sistem menerima absen di hari non-kerja, di luar jendela shift, dan pulang 2 detik setelah masuk.
- Durasi nol (clock_out = clock_in): 0. Durasi < 1 jam: 1 (baris di atas). Tanpa clock_out: 0. Pulang > 3 jam setelah akhir shift: 0.
- Keterlambatan: 33.900 baris di bucket 0-100 menit (maks 41), 1 baris 644. `late_minutes` 1..10 ada 345 baris, padahal rumus `LateMinutes` (AT:19-24) tidak pernah menghasilkan 1..grace (bernilai 0 bila <= grace, lalu langsung >= grace+1). Artinya data seed memakai semantik lain daripada kode saat ini.
- `holidays`: hanya 22 baris nasional tahun 2024. Tidak ada libur 2025/2026 (baris absensi di hari libur = 0 hanya karena kalender kosong). Tidak ada endpoint/UI kelola libur (router tidak memuat rute `holidays`; satu-satunya INSERT ada di `002_seed_data.sql:179`).
- 777 baris absensi jatuh pada rentang cuti berstatus `approved`; 528 baris sebelum `join_date` karyawan (data seed, tetapi menunjukkan tidak ada penjaga integritas).
- `shifts`: 3 (Reguler 08:00-17:00 grace 10, Pagi 07:00-16:00 grace 10, Siang 13:00-22:00 grace 5). `shift_assignments`: hanya 2 baris (2 karyawan, sejak 2026-07-30); 72 karyawan lain jatuh ke shift bawaan.
- `company_settings`: 0 baris berkunci `attendance.%`; pengaturan memakai nilai bawaan registri.
- `payroll_periods`: 24 periode, semua `paid`.

## 2. Backend

### 2.1 Absen masuk/pulang: `HandlePortalClock` (HA:97-144), rute `POST /api/portal/attendance/clock-{action}` (router.go:336)
Ada:
- Identitas dari klaim (`claims.EmployeeExternalID`), tolak jika kosong (HA:99-102).
- Jam dari server `time.Now()` (HA:103), bukan klien. Tanggal kerja = `localDate(now)` di Asia/Jakarta (HA:25-28).
- Absen ganda dicegah oleh UNIQUE + `ON CONFLICT DO NOTHING` (HA:118-128); respons 409. Pulang hanya jika sudah masuk dan belum pulang (HA:132-142). Jadi pada praktiknya idempoten terhadap klik ganda/ulang, tetapi hanya karena kunci hari (bukan kunci idempotensi per permintaan).
- Terlambat = `LateMinutes` (AT:19-24): 0 bila masuk <= mulai+grace; selain itu `masuk - mulai` (dihitung dari awal shift, bukan dari batas toleransi). Pulang cepat = `EarlyLeaveMinutes` (AT:26-31). Toleransi = `shifts.grace_min` (per shift, bukan `company_settings`).
- Shift: `shiftFor` (HA:47-59) = penugasan terakhir `effective_from <= tanggal`, jika tidak ada pakai shift bawaan. Tidak memfilter `is_active`.

Tidak ada (semua terverifikasi dari kode HA:97-144):
- Cek hari kerja/hari libur/kalender: fungsi `isWorkday` (HA:61-70) ada tetapi hanya dipakai laporan harian/tren, TIDAK dipanggil di clock.
- Cek cuti disetujui: tidak ada (777 baris tumpang-tindih cuti).
- Jendela waktu: bisa absen masuk jam berapa pun (termasuk setelah shift berakhir, 18:44 pada shift 08-17); tidak ada batas awal/akhir, tidak ada durasi minimum antara masuk dan pulang.
- Shift lintas tengah malam: dilarang skema (`end_min > start_min`, `shifts` CHECK) dan `work_date` = tanggal masuk; shift malam tidak bisa dimodelkan.
- Zona waktu per perusahaan: `jakarta()` dikodekan (HA:17-23); ditambah `dbconn/dsn.go:9`, `058_fk_indexes_checks_timezone.sql:41-43`, dan literal `AT TIME ZONE 'Asia/Jakarta'` di banyak SQL (mis. handlers_analytics.go:260-261).
- Lokasi, foto, perangkat, IP, jejak audit untuk absen mandiri (tidak ada `RecordAuditLog` di clock; hanya 3 pemanggilan di HA: koreksi, simpan shift, tugaskan shift), pembatasan laju.
- Satu karyawan satu baris per hari: tidak bisa dua sesi masuk/pulang (shift terpisah, istirahat); pulang kedua ditolak.

### 2.2 Perubahan data
- Koreksi HR: `HandleCorrectAttendance` (HA:309-378), `PUT /api/admin/attendance/records` dengan `attendance.manage` (router.go:212). Alasan wajib, tanggal tidak boleh di masa depan, karyawan harus aktif, jam HH:MM waktu Jakarta. Upsert menimpa clock_in/out, late, early, set `source='correction'`, `corrected_by` (HA:366-372). Audit `CORRECT_ATTENDANCE` memuat hanya tanggal dan alasan (HA:376), tanpa nilai sebelum/sesudah.
- Tidak ada: persetujuan (satu langkah, langsung berlaku), pengajuan koreksi oleh karyawan/atasan (`employee_requests.type` dibatasi `leave/overtime/reimbursement/loan`, 058:26), larangan HR mengoreksi dirinya sendiri, batas mundur tanggal koreksi, cek `join_date`/hari libur/cuti, cek status periode payroll, riwayat versi (nilai asli hilang tertimpa).
- Shift dapat diubah (`saveShift`, HA:399-464) tanpa versi: mengubah jam shift mengubah makna seluruh sejarah; `late_minutes` tersimpan saat itu, tetapi koreksi berikutnya menghitung ulang dengan shift saat ini.

### 2.3 Integrasi payroll, cuti, lembur
- Potongan tidak hadir: kunci `attendance.absence_deduction_enabled` (bool, bawaan false) di settings.go:68-69, dibaca di handlers.go:629. `loadPeriodInputs` (CD:260-292) memanggil `loadAbsentDays` (CD:165-222) hanya bila aktif. Hari tidak hadir = hari kerja (kalender `workdayCalendar`, CD:78-99, + Sabtu dari `overtime.saturday_is_rest_day`) sejak `join_date`, tanpa `clock_in`, tanpa cuti disetujui (`CountAbsent`, AT:70-80). Rentang dibatasi s.d. kemarin (`periodWorkdays`, CD:151-163). Hasil dijumlahkan ke `UnpaidLeaveDays` (handlers.go:711), jadi memakai pembagi cuti tidak berbayar.
- Hanya `clock_in IS NOT NULL` yang dihitung (CD:188). Terlambat, pulang cepat, durasi kerja TIDAK memengaruhi payroll sama sekali. Lembur diambil dari `employee_requests` (jam yang diketik sendiri, handlers_payroll_inputs.go:219-258), tidak dicocokkan dengan jam pulang absensi.
- Potensi (belum diuji dengan data): `loadAbsentDays` memakai `employee_snapshots` pool tanpa filter `is_active` atau tanggal keluar (CD:168), sehingga karyawan yang keluar dapat dihitung absen. Tandai "perlu uji".
- Penguncian: tidak ada. `periodChangesSince` (handlers_period_guard.go:32-42) memeriksa input variabel, gaji, tunjangan, pinjaman, tetapi TIDAK `attendance_records`; jadi koreksi absen setelah hitung tidak membuat hasil berstatus basi. `HandleCorrectAttendance` tidak memeriksa `payroll_periods.status` sehingga baris di periode `locked/paid` tetap bisa diubah dan angka historis tidak lagi dapat direkonstruksi dari absensi.
- Cuti: `leave_requests` disetujui hanya dipakai di tampilan harian/tren dan `CountAbsent`; tidak dilarang absen saat cuti, tidak ada penandaan konflik.

### 2.4 Pengaturan dan RBAC
- Registri `settings.go` hanya punya SATU kunci `attendance.*` (di atas). Terkait: `overtime.saturday_is_rest_day` (settings.go:39). Tidak ada kunci toleransi, jendela, lokasi, foto, zona waktu.
- Izin (`rbac.go:49-50,109-110,139,142`): `attendance.view` (Super Admin, HR Payroll, Auditor) dan `attendance.manage` (Super Admin, HR Payroll). Rute admin router.go:209-216. Portal (router.go:335-336) hanya butuh login + `EmployeeExternalID`, tanpa izin khusus.
- Laporan: `attendance` di reports (handlers_analytics.go:122-131: hari hadir, hari terlambat, total menit terlambat) dan dasbor 14 hari (handlers_analytics.go:342-367).
- Uji yang ada: `backend/tests/attendance_test.go` (TestSelfServiceClocking, TestAttendanceAdminRules), `absence_deduction_test.go`, unit `attendance_test.go`. Tidak ada uji untuk absen di hari libur/cuti, zona waktu, atau penguncian periode (karena perilakunya belum ada).

## 3. Frontend

Portal `frontend/src/app/(portal)/portal/attendance/page.tsx`:
- Menampilkan 3 StatTile (shift+toleransi, masuk hari ini, pulang hari ini, label "Terlambat N menit") dan tabel bulan berjalan (tanggal, masuk, pulang, terlambat, pulang cepat, durasi; label "dikoreksi HR") (baris 55-92).
- Dua tombol: "Absen masuk" nonaktif bila `busy` atau sudah masuk; "Absen pulang" nonaktif bila belum masuk, sudah pulang, atau `busy` (baris 60-63). Tidak mengenal hari libur/Minggu/cuti/di luar jam (tombol tetap aktif), tidak ada permintaan lokasi atau kamera, tidak ada pemilih bulan (API mendukung `?month=`, UI tidak), tidak ada pengajuan koreksi, tidak ada penjelasan kegagalan selain toast.
- Halaman `portal/team/page.tsx` tidak memuat absensi (tidak ada rujukan `attendance`); tidak ada tampilan tim/manajer. Beranda portal tidak menampilkan status absen.

Admin `frontend/src/app/(admin)/admin/attendance/page.tsx`: tab "Harian" (tabel per tanggal dengan status Hadir/Terlambat/Cuti/Tidak hadir/Libur/Belum absen, klik baris ke detail) dan tab "Shift" (daftar, tombol "Shift baru", form `shift-form.tsx`). Detail karyawan `[ext]/page.tsx` menampilkan riwayat bulanan dan tombol "Koreksi kehadiran" (hanya jika `attendance.manage`). Form koreksi `[ext]/correct/page.tsx`: input jam teks HH:MM bebas, jam pulang default 17:00, alasan wajib. Tidak ada: rekap bulanan HR di halaman ini (hanya lewat Laporan), antrean persetujuan, kelola kalender libur, kelola lokasi, penugasan shift massal (API `POST /shifts/assign` ada, tampilannya di luar yang diperiksa), ekspor.

## 4. Celah (urut keparahan)

| # | Sev | Celah | Skenario kegagalan | Bukti |
|---|---|---|---|---|
| G1 | KRITIS | Tidak ada pembuktian kehadiran (lokasi/foto/perangkat/IP) | Karyawan atau rekan absen dari rumah, atau memberikan kata sandi ke orang lain; sistem mencatat hadir penuh. Tidak ada jejak untuk investigasi | HA:97-144, skema 019 |
| G2 | KRITIS | Absen diterima di hari libur, Minggu, saat cuti disetujui, dan di luar jam shift | Absen Minggu 18:44 shift 08-17 tercatat late 644; 777 baris saat cuti; absen setelah shift menutup "tidak hadir" dengan satu klik sehingga potongan tidak berlaku | HA:97-144, data (1 baris Minggu, 777 cuti) |
| G3 | KRITIS | Koreksi tanpa persetujuan, tanpa riwayat, tanpa kunci periode | HR mengubah/menambah absen (termasuk miliknya sendiri) dan menghapus potongan; nilai asli hilang; periode `paid` tidak lagi cocok dengan absensinya; hasil hitung tidak ditandai basi | HA:309-378, handlers_period_guard.go:32-42 |
| G4 | TINGGI | Kalender libur kosong dan tak bisa dikelola | Untuk 2025-2026 tidak ada libur; dengan potongan aktif, seluruh libur nasional dihitung "tidak hadir" dan dipotong; kalender tidak per-tenant dengan UNIQUE | `holidays` 22 baris 2024; tidak ada rute; CD:78-99 |
| G5 | TINGGI | Zona waktu tetap Asia/Jakarta, bukan per perusahaan | Tenant di WITA/WIT: tanggal kerja dan keterlambatan salah (mis. masuk 07:00 WITA = 06:00 WIB dicatat tanggal/menit keliru); shift melintasi tengah malam tak terwakili | HA:17-28, dsn.go:9, 058:41 |
| G6 | TINGGI | Shift tak bisa lintas hari dan tidak ada jendela masuk/pulang | Satpam/produksi malam tidak bisa memakai sistem; durasi 2 detik diterima | 019 CHECK `end_min > start_min` |
| G7 | SEDANG | Payroll hanya memakai ada/tidaknya clock_in | Terlambat, pulang cepat, kerja sebentar tidak berdampak; lembur diketik sendiri tanpa cek absensi | CD:188, handlers_payroll_inputs.go:219-258 |
| G8 | SEDANG | Satu baris per hari, tanpa sesi ganda, tanpa status ketidakhadiran eksplisit | Tidak bisa merekam istirahat/sesi split; "alpa" tidak disimpan, hanya diturunkan sehingga berubah bila kalender/cuti berubah | UNIQUE di 019, `Status` AT:33-47 |
| G9 | SEDANG | Shift tidak berversi; `shiftFor` mengabaikan `is_active`; toleransi di shift, bukan pengaturan | Mengedit shift mengubah makna sejarah dan hasil koreksi; shift nonaktif tetap dipakai | HA:47-59, 399-464 |
| G10 | SEDANG | Absen mandiri tanpa audit dan tanpa pembatasan laju | Tidak ada pelacakan percobaan/anomali | tidak ada `RecordAuditLog` di HA:97-144 |
| G11 | RENDAH | Potensi: karyawan keluar masih dihitung absen | `loadAbsentDays` tanpa filter aktif/tanggal keluar | CD:168 (perlu uji) |
| G12 | RENDAH | UI: tombol tidak sadar konteks, tidak ada tampilan tim/manajer, pemilih bulan | Pengguna menekan di hari libur dan baru ditolak/direkam salah | portal/attendance/page.tsx:60-63 |

Fondasi yang dapat dipakai ulang:
- `shifts`/`shift_assignments` (efektif per tanggal) dan `shiftFor`; `attendance.MinutesOfDay/Status/CountAbsent` murni dan sudah diuji.
- `isWorkday` (HA:61-70) dan `workdayCalendar` (CD:78-99) untuk guard hari kerja; tinggal dipanggil di clock.
- Registri `settings.go` + `company_settings (company_id, key, jsonb)`: tipe Bool/Int/Decimal/Enum dengan Min/Max/Default, pola kunci `domain.nama`.
- RBAC enum (`rbac.go`) dan migrasi pola `role_permissions` (019:46-51).
- `RecordAuditLog`; audit append-only (056); pola `employee_requests` + alur persetujuan `approval_workflows` (001:446, seed 002:207) untuk koreksi.
- Penjaga basi `periodChangesSince` dan `payroll_periods.inputs_changed_at` (054) sebagai tempat memasang probe absensi.
- Pola penyimpanan berkas privat (lampiran cuti: `HandleUploadLeaveAttachment`, router.go:326-327) untuk foto.

## 5. Usulan perubahan (bertahap, mengikuti `project-standards.md`)

Prinsip: migrasi baru bernomor 067+ (tidak mengubah 019), validasi di handler + CHECK DB, semua teks Indonesia, tes Pest-setara (Go) dahulu (TDD), nilai yang bergantung praktik terbaik ditandai SESUAI RISET PRAKTIK TERBAIK (SRPT).

### Tahap 1 (S-M): penjaga aturan di clock (tanpa skema besar)
- Pengaturan baru (registri `settings.go`, grup "Kehadiran"):
  - `attendance.block_non_workday` Bool, bawaan false lalu aktif setelah kalender terisi (SRPT: bawaan).
  - `attendance.block_on_approved_leave` Bool, bawaan true? (SRPT).
  - `attendance.clock_in_early_minutes` Int (menit sebelum shift boleh absen), nilai SRPT.
  - `attendance.clock_in_late_cutoff_minutes` Int (batas setelah mulai shift), nilai SRPT.
  - `attendance.min_session_minutes` Int (jarak masuk-pulang minimum), nilai SRPT.
  - `attendance.late_basis` Enum (`from_shift_start` | `after_grace`), bawaan `from_shift_start` (perilaku sekarang) agar payroll tidak berubah; nilai tepat SRPT.
- `HandlePortalClock`: panggil `isWorkday`, cek cuti, jendela, durasi minimum; kode 422 dengan pesan Indonesia; tambahkan `RecordAuditLog` untuk penolakan dan keberhasilan; pembatasan laju per akun.
- `shiftFor` hormati `is_active`.
- Izin: tidak ada yang baru. Regresi: karyawan shift malam/akhir pekan harus diberi jalur (lihat Tahap 4); uji bahwa `absentDaysInPeriod`/`loadAbsentDays` tidak berubah.

### Tahap 2 (M): zona waktu dan kalender per tenant
- Migrasi: `ALTER TABLE companies ADD COLUMN timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta'` + validasi di aplikasi terhadap daftar IANA; `holidays` tambahkan `UNIQUE NULLS NOT DISTINCT (company_id, date)`.
- Helper tunggal `Clock(companyID)` (pola `App\Support\Clock` di standar) menggantikan `jakarta()`; semua SQL `AT TIME ZONE 'Asia/Jakarta'` di laporan absensi memakai zona perusahaan.
- Endpoint: `GET/POST/PUT /api/admin/holidays` (izin baru `holidays.manage`, atau reuse `settings.manage`), impor libur nasional + libur perusahaan, mengisi 2025-2027.
- Pengaturan: `company.timezone` (atau kolom di atas, bukan jsonb). UI: halaman "Kalender libur" di Pengaturan.
- Risiko: `localDate` dipakai payroll (`periodWorkdays`, CD:151-163) dan lainnya; ubah serentak dan uji batas tengah malam. Ukuran: M.

### Tahap 3 (M-L): bukti kehadiran
- Migrasi:
  - `work_locations(id uuid PK, company_id FK, name, latitude numeric(9,6), longitude numeric(9,6), radius_m int CHECK (radius_m BETWEEN 10 AND 5000), is_active, UNIQUE(company_id,name))`.
  - `attendance_records` tambah: `clock_in_lat/lng numeric(9,6)`, `clock_in_accuracy_m int`, `clock_in_location_id uuid REFERENCES work_locations`, `clock_in_ip inet`, `clock_in_device_id varchar(100)`, `clock_in_photo_path text`, dan kembaran `clock_out_*`; `source` diperluas dengan `'remote'` bila perlu.
- Pengaturan: `attendance.location_mode` Enum (`off`/`warn`/`block`), `attendance.photo_required` Bool, `attendance.max_gps_accuracy_m` Int, `attendance.device_binding` Bool (nilai SRPT).
- Endpoint: body clock menerima lokasi + foto (multipart ke disk privat via pola lampiran cuti, `private disk`, validasi mime/ukuran); `GET/POST/PUT /api/admin/work-locations`; foto disajikan lewat controller berotorisasi.
- Izin baru: `attendance.locations.manage` (atau reuse `attendance.manage`), `attendance.evidence.view`. Data pribadi (foto, koordinat) dibatasi dan diaudit akses ekspornya.
- UI: portal meminta geolokasi/kamera; keadaan tombol (di luar radius, di luar jendela, hari libur, sedang cuti). Admin: kelola lokasi, kolom bukti di detail.
- Catatan: GPS dan selfie adalah sinyal, bukan bukti kuat; nilai default dan kebijakan privasi (UU PDP) SRPT. Ukuran: L.

### Tahap 4 (M): koreksi berpersetujuan dan riwayat
- Migrasi: `attendance_correction_requests(id, company_id, employee_external_id, work_date, proposed_clock_in, proposed_clock_out, reason, status CHECK IN ('pending','approved','rejected','cancelled'), requested_by, decided_by, decided_at, decision_note, created_at)` dengan unik parsial satu `pending` per karyawan-hari; `attendance_record_history(id, record_id, company_id, employee_external_id, work_date, old_clock_in, old_clock_out, old_late, old_early, new_*, changed_by, reason, changed_at)` append-only (trigger UPDATE/DELETE/TRUNCATE, pola 056). Alternatif: tambah `attendance_correction` ke CHECK `employee_requests.type` dan reuse alur persetujuan; ini yang paling sesuai pola.
- Endpoint: `POST /api/portal/attendance/corrections` (karyawan/atasan mengajukan), `POST .../{id}/approve|reject`; `PUT /attendance/records` hanya menulis lewat jalur yang sama, tulis riwayat dalam satu `DB::transaction`-setara (`tx`), `lockForUpdate` pada baris.
- Aturan: pemohon tidak boleh menyetujui dirinya sendiri; HR tidak boleh mengoreksi akunnya sendiri; batas mundur hari (`attendance.correction_max_days_back`, SRPT); tolak bila periode payroll berstatus `locked/paid`.
- Izin baru: `attendance.correct.request` (portal), `attendance.correct.approve` (Atasan, HR). UI: antrean persetujuan, tombol "Ajukan koreksi" di portal, tampilan perbandingan nilai lama/baru. Ukuran: M.

### Tahap 5 (M): integrasi payroll dan penguncian
- `periodChangesSince`: tambah probe `SELECT COUNT(*) FROM attendance_records WHERE company_id=$1 AND work_date BETWEEN start AND end AND updated_at > $2` agar run basi terdeteksi.
- Tolak tulis absensi untuk `work_date` di periode `locked/paid` (cek di clock-admin dan persetujuan koreksi); koreksi di periode terkunci harus lewat penyesuaian periode berikutnya (pola `payroll_adjustments`).
- Snapshot ringkasan per run: `payroll_attendance_summary(period_id, employee_external_id, workdays, absent_days, late_count, late_minutes, early_leave_minutes)` disalin saat hitung agar riwayat tidak berubah (aturan "documents copy value").
- Pengaturan: `attendance.late_deduction_mode` Enum (`none`/`per_minute`/`per_day_threshold`), `attendance.late_deduction_threshold_minutes`, `attendance.require_clock_for_overtime` Bool (cocokkan jam lembur dengan absensi); semua SRPT dan default `none`/false agar payroll tak berubah.
- Perbaiki G11 (filter `is_active`/tanggal keluar) dengan uji. Risiko regresi tertinggi di tahap ini: `attendance.absence_deduction_enabled` dan potongan cuti tak berbayar yang saling menjumlah (handlers.go:711); wajib tes pembanding sebelum/sesudah di `absence_deduction_test.go` dan `payroll_correctness_test.go`. Ukuran: M.

### Tahap 6 (S-M): UI dan pelaporan
- Portal: keadaan tombol berdasarkan respons `GET /api/portal/attendance` yang diperluas (`is_workday`, `on_leave`, `window_open`, `location_required`); pemilih bulan; halaman `portal/team` untuk atasan (hadir/terlambat/cuti hari ini, antrean koreksi).
- Admin: tab "Rekap bulanan" (reuse query `reports/attendance`), tab "Libur", tab "Lokasi", ekspor yang diaudit. Ukuran: S-M.

### Ringkasan ukuran
T1 S-M, T2 M, T3 L, T4 M, T5 M, T6 S-M. Urutan disarankan T1 -> T2 (agar guard memakai kalender dan zona yang benar) -> T4 -> T5 -> T3 -> T6; T3 dapat paralel setelah T2 karena bergantung pada kebijakan privasi/riset.

### Item SRPT (dikonfirmasi riset)
Nilai bawaan jendela masuk/pulang, basis hitung terlambat (dari awal shift vs setelah toleransi), pembulatan menit, durasi minimum, mode geofence dan akurasi GPS, kewajiban foto dan retensinya (privasi), batas mundur koreksi, aturan potongan keterlambatan, perlakuan absen di hari libur/lembur, penanganan shift malam, serta apakah absen di hari libur dihitung lembur.
