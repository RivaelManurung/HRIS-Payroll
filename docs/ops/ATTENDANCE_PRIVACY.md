# Privasi bukti kehadiran

Berlaku untuk fitur Absensi Tahap 3 (lokasi, selfie, perangkat). Dokumen ini menjelaskan apa yang dicatat, bukan nasihat hukum. Bagian bertanda **PEMILIK** harus diputuskan pemilik/penasihat hukum sebelum fitur dinyalakan di perusahaan sungguhan.

## Data yang dikumpulkan

Setiap percobaan absen (diterima maupun ditolak) menulis satu baris `attendance_events` (append-only, tidak dapat diubah atau dihapus lewat aplikasi).

| Data | Kapan | Catatan |
|---|---|---|
| Waktu server, hasil, kode penolakan | selalu | waktu perangkat tidak dipercaya |
| Alamat IP, jenis peramban (user agent) | selalu | dikosongkan saat retensi |
| Koordinat GPS, akurasi, jarak ke lokasi kerja | bila kebijakan area absen aktif dan ada lokasi kerja aktif | hanya disimpan bila karyawan sudah setuju |
| Selfie (JPEG/PNG, maks 500 KB) | bila kebijakan selfie `optional` atau `required` | disk privat `ATTENDANCE_STORAGE_DIR` (bawaan `storage/attendance`), tidak pernah di folder publik; tidak ada pengenalan atau pencocokan wajah, tidak dikirim ke pihak ketiga |
| Pengenal perangkat | bila kebijakan perangkat `flag` | hanya digest sha256 berkunci dari id acak di peramban, bukan sidik jari perangkat keras |

Persetujuan karyawan disimpan di `employee_consents` bersama versi teks pemberitahuan (digest teks). Mengubah teks pemberitahuan mewajibkan persetujuan ulang. Selama kebijakan bukti aktif, absen tanpa persetujuan ditolak (`CONSENT_REQUIRED`).

## Dasar pemrosesan (PEMILIK)

UU 27/2022 Pasal 20 mensyaratkan dasar pemrosesan. Tempat pengisian: `[DASAR PEMROSESAN: ... diputuskan pemilik/hukum]`. Catatan riset (`docs/RISET_KEPUTUSAN.md` bagian 7): untuk absensi biasa dasar yang lazim adalah pelaksanaan perjanjian kerja atau kewajiban hukum, sedangkan persetujuan dalam relasi kerja sulit dianggap bebas. Aplikasi mencatat persetujuan sebagai bukti pemberitahuan, bukan sebagai pengganti keputusan dasar hukum. Tentukan juga perlunya penilaian dampak (Pasal 34) dan pejabat PDP (Pasal 53).

## Retensi

- Bawaan 90 hari (`attendance.evidence_retention_days`, 7 sampai 730), per perusahaan.
- Alat: `cd backend && DATABASE_URL=... ATTENDANCE_STORAGE_DIR=... go run ./cmd/migrate purge-attendance-evidence` (dry-run), tambahkan `--apply` untuk menjalankan. Satu transaksi, idempoten. Menghapus berkas selfie dan mengosongkan koordinat, akurasi, IP, dan user agent pada event yang lebih tua dari masa simpan; baris event, hasil, bendera, dan jarak tetap. Selfie yang diunggah tetapi tidak pernah dipakai dihapus setelah 24 jam.
- Jadwalkan alat ini (misalnya harian lewat cron). Aplikasi tidak menjalankannya sendiri. Cadangkan database sebelum `--apply` pertama.
- Cadangan database lama masih memuat data yang sudah dihapus; atur umur cadangan sesuai retensi.

## Siapa melihat data kehadiran

- Halaman "Tim hari ini" (`GET /api/admin/attendance/team-today`): pemegang `attendance.view` melihat seluruh karyawan perusahaan, atasan hanya anggota yang terdaftar padanya di `supervisor_mappings`. Isinya jam masuk, jam pulang, menit terlambat, dan tanda tinjauan; tidak ada koordinat, selfie, atau alamat IP.
- Rekap bulanan dan ekspornya (`/api/admin/attendance/recap`, `/recap/export`): `attendance.view`; ekspor juga memerlukan `reports.export` dan tercatat di audit (`EXPORT_REPORT`). Berkas ekspor memuat nama dan ID karyawan; perlakukan sebagai data pribadi.
- Karyawan melihat ringkasan bulannya sendiri di portal.

## Hak subjek data

Karyawan berhak mengetahui, meminta salinan, memperbaiki, meminta penghapusan, dan menarik persetujuan (UU 27/2022 Pasal 5-15). Saat ini belum ada layar swadaya: permintaan ditangani HR/admin. Penarikan persetujuan belum otomatis; bila ada karyawan menarik persetujuan, perusahaan harus menyediakan cara absen lain dan mematikan kebijakan bukti atau menerima koreksi manual (PEMILIK: tetapkan prosedur). Akses selfie hanya lewat `GET /api/admin/attendance/evidence/{id}/selfie` dengan izin `attendance.view`, dibatasi per perusahaan, dan setiap akses tercatat di audit (`VIEW_ATTENDANCE_SELFIE`).

## Insiden kebocoran (SOP 3x24 jam)

UU 27/2022 Pasal 46 mewajibkan pemberitahuan tertulis kepada subjek data dan lembaga paling lambat 3x24 jam sejak kegagalan pelindungan diketahui.

1. Catat waktu diketahui; hentikan penyebab (cabut kredensial, matikan akses, ganti `DATA_ENCRYPTION_KEY` bila perlu, lihat RUNBOOK).
2. Tetapkan cakupan dari `audit_logs` dan `attendance_events`: siapa, data apa, rentang waktu.
3. Beritahu pemilik/pejabat PDP dalam hitungan jam; siapkan pemberitahuan ke subjek dan lembaga sebelum 72 jam.
4. Pulihkan, dokumentasikan akar masalah, dan jalankan purge bila retensi terlewat.

PEMILIK: tetapkan penanggung jawab dan kontak lembaga.

## Keterbatasan (jujur)

- Web tidak dapat mendeteksi lokasi palsu (tidak ada flag mock location di peramban) dan tidak dapat membuktikan perangkat asli. Fitur ini menandai absen yang janggal (di luar area, lokasi tidak ada atau tidak akurat, perangkat baru atau dicabut) untuk ditinjau manusia; ia tidak membuktikan kecurangan dan tidak boleh dipakai sebagai satu-satunya dasar sanksi.
- Selfie hanya bukti untuk ditinjau; tidak ada pencocokan wajah. Kamera virtual dapat mengakalinya.
- Pengikatan perangkat bersifat ringan: id acak di penyimpanan peramban bisa dihapus atau disalin.
- Pembatas laju absen (10 percobaan per menit per karyawan) disimpan di memori per instance dan hilang saat restart.
- Percobaan yang ditolak oleh pembatas laju tidak ditulis ke `attendance_events`.
