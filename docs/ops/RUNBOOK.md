# Runbook operasional

Hanya prosedur yang sudah dicoba pada database sementara. Jangan menjalankan perintah bertanda (DB BERISI DATA) tanpa cadangan terbaru.

## Variabel lingkungan

| Variabel | Wajib di production | Keterangan |
| :--- | :--- | :--- |
| `APP_ENV` | ya (`production`) | Mengaktifkan pemeriksaan startup di bawah. |
| `DATABASE_URL` | ya | Tanpa nilai bawaan di production dan di `cmd/migrate`. |
| `APP_URL` | ya | URL publik aplikasi. |
| `CORS_ALLOWED_ORIGINS` | ya | Daftar origin dipisah koma. |
| `ATTENDANCE_STORAGE_DIR` | tidak | Folder privat selfie absen (bawaan `storage/attendance`); wajib volume persisten bila memakai selfie. |
| `JWT_SECRET` | ya | Minimal 32 karakter, bukan nilai bawaan pengembangan. |
| `DATA_ENCRYPTION_KEY` | ya | Tepat 32 karakter, bukan nilai bawaan. Mengganti nilainya membuat data terenkripsi (NPWP, rekening, NIK) tidak terbaca. |
| `DEMO_PASSWORD_LOGIN` | tidak boleh `true` | API menolak start jika menyala di production. |
| `TRUSTED_PROXIES` | opsional | IP/CIDR proxy yang `X-Forwarded-For`-nya dipercaya. |
| `PORT` | opsional | Bawaan 8080. |
| `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`, `DB_CONN_MAX_LIFETIME` | opsional | Bawaan 25, 5, `30m`. |

`.env.example` memuat semuanya tanpa nilai rahasia. Di production API menolak start dan mencetak semua masalah konfigurasi sekaligus. Ia juga menolak start jika masih ada pengguna aktif dengan kata sandi `password` atau `password123`. Di luar production nilai bawaan dipakai dengan peringatan.

## Sesi browser (cookie httpOnly)

- Login mengatur cookie `payroll_session` (HttpOnly, SameSite=Lax, Path=/, umur = `JWT_TTL`, Secure bila `APP_ENV=production`). Token JSON hanya dikembalikan bila klien mengirim `X-Client: api`; klien API tetap memakai `Authorization: Bearer`, dan Bearer diutamakan atas cookie.
- Permintaan berbasis cookie dengan metode POST/PUT/PATCH/DELETE wajib memuat `X-Requested-With: XMLHttpRequest`, dan bila ada header `Origin` harus termasuk `CORS_ALLOWED_ORIGINS`; selain itu 403.
- SameSite=Lax mensyaratkan frontend dan API berada pada situs yang sama (mis. `app.contoh.id` dan `api.contoh.id`). Domain terpisah (mis. dua domain induk berbeda) tidak akan membawa cookie; letakkan keduanya di bawah satu domain induk atau di balik satu proxy.
- Akun dengan kata sandi sementara (`users.must_change_password`, dinyalakan oleh reset admin) hanya dapat memanggil ganti kata sandi, logout, dan `/api/auth/me` (403 `PASSWORD_CHANGE_REQUIRED` untuk yang lain).

## Enkripsi PII lama (SEC-16)

Baris lama (`employee_snapshots.bank_account_no`, `employee_snapshots.npwp`, `employee_profiles.nik_enc`, `employee_profiles.kk_enc`) yang masih plaintext dienkripsi satu kali dengan alat berikut. Jalankan dari folder `backend`:

1. Cadangkan database (`pg_dump -Fc`, lihat bagian Pencadangan) dan simpan `DATA_ENCRYPTION_KEY` yang sama dengan yang dipakai API.
2. Dry-run (bawaan, tidak menulis): `DATABASE_URL=... DATA_ENCRYPTION_KEY=... go run ./cmd/migrate encrypt-legacy-pii`. Keluarannya menghitung per tabel/kolom: plaintext, sudah terenkripsi, dan terenkripsi yang tidak terbaca oleh kunci ini (angka terakhir harus 0; bila tidak, kunci salah, hentikan).
3. Terapkan: tambahkan `-apply`. Seluruh perubahan berjalan dalam satu transaksi (gagal berarti tidak ada yang berubah) dan idempoten: nilai yang sudah berformat ciphertext dilewati, jadi aman diulang.
4. Dengan `APP_ENV=production`, `-apply` menolak jalan bila kunci masih nilai cadangan pengembangan.
5. Rotasi kunci belum didukung alat ini. Mengganti `DATA_ENCRYPTION_KEY` membuat seluruh nilai terenkripsi tak terbaca (dan `nik_hash` tidak cocok). Rotasi memerlukan dekripsi dengan kunci lama lalu enkripsi ulang dengan kunci baru, dan hash NIK dihitung ulang; rencanakan sebagai pekerjaan terpisah dengan cadangan.

## Bukti kehadiran (privasi dan retensi)

Lokasi, selfie, dan perangkat saat absen memiliki masa simpan dan prosedur sendiri; lihat [ATTENDANCE_PRIVACY.md](ATTENDANCE_PRIVACY.md). Selfie disimpan di `ATTENDANCE_STORAGE_DIR` (bawaan `storage/attendance`, folder privat, jangan disajikan statis dan masukkan ke cadangan berkas). Jadwalkan `go run ./cmd/migrate purge-attendance-evidence --apply` (dry-run tanpa `--apply`).

## Instal bersih

```bash
cp .env.example .env        # isi semua nilai; jangan commit
docker compose up --build   # postgres -> migrate (sekali jalan) -> backend -> frontend
```

Tanpa Docker: buat database kosong, atur `DATABASE_URL`, lalu `cd backend && go run ./cmd/migrate up` dan jalankan `go run ./cmd/api`. Buat akun admin sungguhan, lalu lakukan langkah go-live.

## Migrasi

Runner mencatat tiap berkas di tabel `schema_migrations` (versi, checksum, waktu), satu transaksi per berkas, dan memakai advisory lock agar dua runner tidak berjalan bersamaan.

```bash
cd backend
go run ./cmd/migrate status     # applied / pending / changed / missing; exit 1 bila ada changed atau missing
go run ./cmd/migrate up         # terapkan yang pending
go run ./cmd/migrate baseline   # SEKALI, untuk database yang dibangun manual (DB BERISI DATA)
```

- Berkas yang sudah diterapkan lalu diubah membuat `up` gagal sebelum menjalankan apa pun. Perbaikan skema = migrasi baru.
- Migrasi yang gagal dibatalkan seluruhnya; migrasi sebelumnya tetap tercatat.
- `baseline` dipakai satu kali pada database lama (mis. `payroll_db`) yang skemanya sudah sama dengan semua berkas: ia mencatat berkas tanpa menjalankannya. Cadangkan dulu dan pastikan skemanya memang mutakhir. Jangan jalankan `up` pada database lama sebelum `baseline`: `003_payroll_flow.sql` tidak dapat dijalankan ulang (constraint `payroll_periods_status_check` sudah ada).
- Instal bersih 001 sampai 051 menghasilkan skema yang sama dengan `payroll_test` (dibandingkan per kolom; selisihnya hanya tabel `schema_migrations`).

## Pencadangan dan pemulihan

```bash
pg_dump -Fc -f payroll_$(date +%Y%m%d_%H%M).dump "$DATABASE_URL"            # cadangan
createdb payroll_restore                                                     # database tujuan, kosong
pg_restore --no-owner -d payroll_restore payroll_YYYYMMDD_HHMM.dump          # pemulihan
```

Cadangkan sebelum setiap migrasi di server berisi data, dan simpan salinan di luar server. Simpan juga `DATA_ENCRYPTION_KEY`: tanpanya cadangan terenkripsi tidak berguna. Uji pemulihan secara berkala pada database sementara.

## Go-live

1. Cadangkan database.
2. Pastikan variabel production terisi (tabel di atas) dan `DEMO_PASSWORD_LOGIN` tidak menyala.
3. `go run ./cmd/migrate up` (atau `baseline` sekali untuk database lama).
4. Buat akun admin sungguhan dengan kata sandi kuat.
5. `go run ./cmd/migrate harden-production`: menonaktifkan akun demo (`admin@`, `hr@`, `finance@`, `supervisor@`, `employee@`, `joko@payroll.com`) yang kata sandinya masih lemah, mencabut sesinya, dan mencatat audit. Perintah menolak jalan bila tidak ada pengguna aktif lain (opsi `-force` untuk menimpa). Akun lain dengan kata sandi lemah hanya dilaporkan (exit 1); reset sendiri.
6. Jalankan API; `GET /health` dan `GET /ready` harus 200.

## Rollback

Tidak ada migrasi turun. Rollback = pulihkan dump yang diambil sebelum migrasi (`pg_restore` ke database baru atau `dropdb` lalu `createdb` dan restore) dan jalankan kembali biner/image versi sebelumnya. Data yang masuk setelah dump hilang; putuskan itu bersama pemilik produk sebelum rollback.

## Pemantauan dasar

- `GET /health`: proses hidup. `GET /ready`: database dapat di-ping (batas 2 detik), 503 bila tidak. Isi respons tidak memuat detail galat; penyebabnya ada di log API (`readiness check failed`).
- docker-compose memakai `pg_isready` untuk postgres dan `/ready` untuk backend.
- Server HTTP memakai batas waktu (header 10 dtk, baca 60 dtk, tulis 5 mnt untuk ekspor, idle 2 mnt) dan diprogram berhenti mulus pada SIGTERM/SIGINT (maksimal 30 dtk; belum diuji dengan proses sungguhan).
- Pantau log API untuk 5xx, kegagalan login berulang, dan `readiness check failed`.
