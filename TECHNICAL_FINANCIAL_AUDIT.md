# Audit Teknis & Keuangan — Sistem Payroll & HRIS Indonesia

Tanggal: 2026-11-29 · Metode: audit read-only berbasis bukti (kode, skema, SELECT pada `payroll_db`, probe HTTP lokal), mengikuti prosedur *Financial System & Software Engineering Audit* dan skill `production-audit`. Tidak ada kode, data, atau migrasi yang diubah selama audit.

Struktur dokumen: **(1)** ringkasan dan skor, **(2)** temuan yang sama dari beberapa sudut, **(3)** peta jalan perbaikan, **(4)** apa yang sebaiknya dibuat dinamis, **(5)** batasan audit, **Lampiran A–D** laporan rinci (bahasa Inggris, tiap temuan memuat lokasi, bukti, skenario gagal, dampak, perbaikan, dan tes yang mengunci).

---

## 1. Ringkasan

**Production audit: 35/100 — BLOCKED.** Aplikasi berjalan dan fiturnya luas, tetapi belum layak dipakai dengan data gaji sungguhan. Skor dibatasi karena empat syarat batas dari skill terpenuhi sekaligus:

1. Otorisasi lintas perusahaan hilang pada data sensitif (SEC-02 / FIN-04: item gaji, ekspor bank yang mendekripsi nomor rekening, dan ekspor jurnal tidak memeriksa `company_id`).
2. Rahasia bawaan hardcode: kunci JWT dan kunci enkripsi punya nilai cadangan di kode (SEC-04), dan akun seed termasuk Super Admin memakai hash dari kata sandi umum (SEC-01).
3. Migrasi tidak bisa dijalankan dengan aman: tidak ada migration runner, `start.sh` dan `Makefile` hanya menerapkan 001–002 dari 050 (OPS-01 / DB-06).
4. Tidak ada jalur pemulihan: tidak ada `.gitignore`, hampir tidak ada yang di bawah version control, tidak ada dokumen backup/restore atau rollback (OPS-02, OPS-10).

**Jumlah temuan** (per laporan): keuangan 25 (3 kritis, 11 tinggi), database 27 (2 kritis, 9 tinggi), keamanan 17 + operasional 13 (2 kritis, 7 tinggi), konfigurasi dinamis 38 butir (6 P0, 9 P1).

**Yang harus Anda ketahui terus terang:** beberapa temuan terpenting ada di **modul pinjaman yang saya bangun di sesi ini**:
- **FIN-01** pembayaran manual di hari yang sama dibuang diam-diam (efek indeks unik dari migrasi 047 + `ON CONFLICT DO NOTHING`); pelunasan bisa menutup pinjaman dengan pokok yang tidak tercatat.
- **FIN-07** `Tutup pinjaman` menghapus sisa pokok tanpa catatan ledger dan tanpa izin waive.
- **FIN-05 / FIN-06** pelunasan lewat payroll membuang kelebihan potongan dan tidak mengunci pinjaman terhadap pembayaran manual yang bersamaan.
- **SEC-06** persetujuan, hapus denda, hapuskan sisa, dan pelunasan tidak memeriksa apakah pelaku adalah peminjam sendiri.
- **FIN-17 / FIN-18 / FIN-25** tunggakan dihitung tiga cara berbeda, `DED_LOAN` manual bisa dobel dengan hasil sinkron, dan ada kasus tepi tanggal/idempotensi.
Ini perlu diperbaiki lebih dulu karena saya yang menulisnya, dan tes yang ada tidak menangkapnya.

**Temuan terbesar yang bukan dari modul pinjaman:**
- **FIN-02** baris tabel TER kategori A rusak (8.900.001–103.000.000 pada 24%) menutupi tier 9,65–103 juta: PPh 21 dipotong berlebih sampai sekitar 4× untuk TK/0, TK/1, K/0. Ini risiko regulasi langsung.
- **DB-01 / FIN-12** `payroll_runs.total_*` bernilai 0 di seluruh 24 run, padahal item menjumlah miliaran; ekspor jurnal membacanya sehingga tidak bisa seimbang.
- **FIN-03 / DB-02** gaji bersih negatif untuk 47 karyawan di Desember (terendah −60.223.090). Auditor keuangan membuktikan ini **data seed**, bukan mesin hitung; hitungan Desember dari mesin belum diukur langsung (angka sekitar 13 juta adalah perhitungan tangan).
- **FIN-08 / DYN-10** karyawan tanpa struktur gaji dibayar Rp 7.500.000 (nilai cadangan) lengkap dengan pajak dan BPJS di atas angka karangan itu.
- **DB-04 / DB-13** riwayat payroll bisa dihapus dan ikut terhapus berantai dari periode atau perusahaan; status kunci periode tidak ditegakkan di database.
- **SEC-05** login tanpa pembatasan percobaan (10 gagal beruntun semua 401, tidak ada 429); **SEC-03** pemegang `admin.access` bisa berpindah ke perusahaan mana pun dengan peran yang dibawa.

**Yang kokoh** (daftar lengkap ada di bagian "What is solid" tiap lampiran): uang selalu `bigint`, ledger pinjaman append-only dengan trigger, rasio ledger dan jadwal pinjaman konsisten pada data dev (187.833.333 = 187.833.333), tidak ada SQL injection / XSS / SSRF terkonfirmasi (SEC-18), RBAC berbasis izin di sisi server, dan tes domain murni yang rapi.

---

## 2. Temuan yang sama ditemukan beberapa auditor (jangan diperbaiki dua kali)

| Masalah | ID terkait |
|---|---|
| Total run payroll nol, ekspor jurnal tidak seimbang | DB-01, FIN-12 |
| Gaji bersih negatif Desember | FIN-03, DB-02, FIN-14 |
| Data lintas perusahaan terbaca (item, ekspor bank, jurnal) | SEC-02, FIN-04, SEC-11 |
| Akun seed dan kata sandi master demo | SEC-01, SEC-08, DYN-36 |
| Rahasia cadangan di kode | SEC-04, OPS-04, DYN-37 |
| Tidak ada migration runner / instalasi bersih tidak reproduktif | DB-06, OPS-01, DB-22 |
| Audit log bisa diubah dan di luar transaksi bisnis | DB-03, DB-12, SEC-10 |
| Kalkulasi payroll N+1 di luar transaksinya sendiri | DB-07, FIN-21, DB-08 |
| Pemisahan tugas payroll dan persetujuan pinjaman | FIN-16, SEC-12, SEC-06 |
| Aturan pajak/BPJS tidak berversi tanggal | FIN-15, DYN-01, DYN-02 |
| Gaji pokok mengabaikan tanggal efektif, cadangan Rp 7,5 juta | FIN-08, DB-10, DYN-10 |

---

## 3. Peta jalan perbaikan (urutan kerja)

Prinsip dari prosedur audit: integritas keuangan dan keamanan kritis dulu, lalu konsistensi transaksi, lalu performa, lalu arsitektur. Tidak ada perubahan aturan bisnis keuangan tanpa persetujuan Anda; butir bertanda ◆ menyentuh aturan atau data dan **butuh keputusan Anda**.

### P0 — blokir rilis (kerjakan sebelum ada data sungguhan)
1. **Isolasi perusahaan**: `company_id` pada item periode, ekspor bank, ekspor jurnal, PDF slip (SEC-02, FIN-04, SEC-15); status periode sebagai syarat ekspor dan ekspor diaudit (SEC-11); batasi perpindahan perusahaan (SEC-03).
2. **Rahasia dan akun**: hapus akun seed dan hash umum dari jalur produksi, `DEMO_PASSWORD_LOGIN` mati di semua skrip (SEC-01, SEC-08); kunci JWT dan enkripsi wajib dari env dan gagal-cepat saat start (SEC-04, OPS-04); pembatasan percobaan login dan penguncian akun (SEC-05).
3. **Migration runner**: tabel `schema_migrations`, `start.sh`/`Makefile`/compose menjalankan semua migrasi berurutan dan idempoten, dokumen pemulihan (OPS-01, DB-06); `.gitignore` dan baseline version control (OPS-02).
4. **Pinjaman (kode saya)**: perbaiki FIN-01, FIN-07, FIN-05, FIN-06, SEC-06, FIN-17/18/25, dengan tes regresi tiap satu.
5. ◆ **Pajak**: perbaiki baris TER kategori A yang rusak dan validasi kelengkapan tier B dan C (FIN-02, FIN-15). Perlu Anda konfirmasi tabel resmi yang berlaku; tidak boleh ditebak.
6. ◆ **Gaji tanpa struktur**: ganti cadangan Rp 7.500.000 dengan penolakan tegas ("struktur gaji belum ada") (FIN-08, DYN-10).
7. ◆ **Data dev**: isi ulang `payroll_runs.total_*` dari item, perbaiki seed Desember, dan buat indeks unik 040 yang hilang di `payroll_db` (DB-01, FIN-03, DB-05). Menyentuh data, jadi butuh izin dan cadangan.

### P1 — konsistensi transaksi dan kontrol keuangan
8. Maker-checker alur payroll dan pinjaman (FIN-16, SEC-12); perhitungan basi tidak boleh direview/disetujui/dikunci (FIN-11); gaji bersih negatif atau anomali kritis memblokir (FIN-14).
9. Riwayat tak bisa dihapus: `ON DELETE RESTRICT`, trigger append-only untuk audit dan hasil payroll, penegakan kunci periode di DB (DB-03, DB-04, DB-13, FIN-23); audit ditulis dalam transaksi yang sama (DB-12, SEC-10).
10. Kalkulasi payroll dalam satu transaksi, tanpa N+1 (DB-07, FIN-21); insert snapshot di dalam transaksi (DB-05).
11. Karyawan masuk/keluar: prorata, true-up leaver, cuti tak berbayar dan absensi mengurangi gross pajak (FIN-09, FIN-10, FIN-19). ◆ Aturan prorata dan pesangon perlu keputusan Anda (FIN-24).
12. Server: timeout HTTP, graceful shutdown, pool koneksi dan context (OPS-03, DB-08); galat internal tidak bocor ke klien (SEC-09); token tidak di localStorage atau kedaluwarsa lebih singkat dengan logout/pencabutan, header keamanan (SEC-07).
13. Aturan pajak dan BPJS berversi tanggal efektif dan tersalin ke tiap item (DYN-01, DYN-02, DYN-03).

### P2 — performa, operasional, tes
14. Indeks FK yang hilang, cast `::text` pada kolom ber-indeks, query tanpa batas, subquery berkorelasi pada daftar (DB-14, DB-15, DB-16, DB-18, DB-17); agregat dashboard dihitung per request (DB-26).
15. Health check yang memeriksa dependensi, healthcheck compose, log terstruktur dengan request id (OPS-05, OPS-06, OPS-08); CI dan strategi tes termasuk tes otorisasi lintas perusahaan dan konkurensi (OPS-07); dokumen backup, deploy, dan runbook (OPS-10).
16. Laporan terjadwal masih stub (OPS-09); ekspor Mandiri memakai rekening debit hardcode (OPS-12, DYN-11).

### P3–P4 — arsitektur dan perapian
Butir sisa pada lampiran: constraint CHECK status (DB-23), saldo cuti negatif (DB-24), pembagian nol dashboard (DB-25), kosakata soft-delete (DB-27), dan item P2–P3 konfigurasi dinamis di bawah.

---

## 4. Apa yang sebaiknya dibuat dinamis (ringkasan; rinci di Lampiran D)

Prinsipnya: aturan yang **berubah karena regulasi atau kebijakan perusahaan** harus berada di data dan berversi tanggal, sedangkan yang stabil tetap di kode. Lampiran D memetakan 38 butir; yang terpenting:

| Prioritas | Butir | Kenapa |
|---|---|---|
| P0 | Tabel PPh 21 (TER, Pasal 17, PTKP) dibekukan: `loadRulesBundle` mengabaikan tanggal efektif, `ptkp_values` punya `UNIQUE(status_code)`, tidak ada API untuk mengubahnya, dan item tidak mencatat versi aturan yang dipakai (DYN-01) | PMK berubah; riwayat tidak boleh berubah diam-diam |
| P0 | BPJS punya dua sumber kebenaran (`company_settings` vs tabel `bpjs_rules` yang tidak pernah dibaca) plus salinan ketiga di kode; batas upah berubah tiap tahun (DYN-02) | Risiko potongan salah |
| P0 | Status PTKP tak dikenal diam-diam menjadi TK/0 (DYN-03); cadangan gaji Rp 7,5 juta (DYN-10) | Gagal diam-diam pada uang |
| P0 | Akun demo, kata sandi master demo, kunci enkripsi cadangan (DYN-36, DYN-37) | Bocor ke produksi |
| P1 | Tujuh kunci pengaturan bisa diedit tetapi tidak dibaca kode mana pun (hari gajian, `obligations.*`, batas tenor dan kelipatan gaji pinjaman lama) (DYN-07); tab tarif mencetak angka statis (DYN-33) | Pengaturan yang menipu |
| P1 | Data buatan pada keluaran regulasi: nomor urut bukti potong konstan, tanggal lahir dan KPJ/NIK palsu di ekspor BPJS (DYN-12) | Berkas resmi tidak valid |
| P1 | Rekening debit bank hardcode di file Mandiri (DYN-11) | Dana salah rekening |

Arsitektur yang diusulkan (Lampiran D, bagian akhir): sedikit mekanisme saja, yaitu **rule set berversi tanggal efektif** untuk pajak/BPJS/lembur, **pengaturan perusahaan dengan skema dan validasi** untuk kebijakan, dan **tabel referensi** untuk enum dan label, daripada tabel baru per kasus. Untuk pinjaman, `loan_products` sudah menjadi contoh baik: kebijakan bunga, denda, tunda, diskon pelunasan, dan bayar lebih awal sudah per jenis dan tersalin ke pinjaman. Dokumen itu juga memuat butir yang **sengaja dibiarkan hardcode** (jangan semua dikonfigurasi).

---

## 5. Batasan audit dan keputusan yang menunggu Anda

**Dikerjakan oleh empat pemeriksa paralel**, hasilnya tidak saya verifikasi ulang satu per satu. Temuan berlabel *CONFIRMED* dibuktikan dengan kode atau SELECT/probe lokal; *POTENTIAL* dan *ARCHITECTURAL RISK* memang belum terbukti.
- SEC-02, SEC-03, SEC-15 terkonfirmasi **hanya dari kode**: database dev hanya punya satu perusahaan, jadi kebocoran lintas-perusahaan belum direproduksi langsung.
- Angka Desember "sekitar 13 juta" (FIN-03) adalah perhitungan tangan, bukan keluaran mesin.
- Tidak ada CI untuk dijalankan (OPS-07). `TestTemplatePreview` gagal sejak sebelum audit dan tidak terkait modul pinjaman.
- Yang tidak ada dan karena itu tidak diaudit: buku besar akuntansi (GL), pajak penjualan, piutang pelanggan, integrasi pembayaran/webhook. Ini sistem payroll internal, jadi bagian prosedur tentang faktur, langganan, dan pengembalian dana tidak berlaku.
- Bukan sertifikasi kepatuhan hukum atau pajak. Pertanyaan regulasi (tabel TER resmi, perlakuan pajak pemutihan pinjaman, batas potongan utang 50%) perlu dikonfirmasi ke konsultan pajak atau ketenagakerjaan.

**Keputusan Anda yang menentukan arah perbaikan:**
1. Tabel TER kategori A/B/C yang resmi dipakai (FIN-02, FIN-15), dan apakah hasil lama perlu dihitung ulang.
2. Aturan karyawan masuk/keluar: prorata, true-up leaver, dasar pesangon (FIN-09, FIN-24).
3. Boleh atau tidak data dev disentuh (isi ulang total run, perbaiki seed Desember, indeks 040).
4. Apakah pinjaman buatan HR melalui halaman admin tetap langsung aktif tanpa persetujuan orang kedua (FIN-16): saya memilih ini di sesi sebelumnya dan audit menandainya sebagai pelanggaran pemisahan tugas.

**Langkah berikutnya yang disarankan:** kerjakan P0 butir 1–4 (isolasi perusahaan, rahasia dan akun, migration runner, perbaikan pinjaman), masing-masing dengan tes regresi lebih dulu (TDD), lalu minta keputusan Anda untuk butir ◆.



---

## 6. Status remediasi (2026-11-29)

Perbaikan dikerjakan dalam tujuh paket berurutan, masing-masing dengan tes yang ditulis lebih dulu. **Verifikasi akhir:** `go vet` dan `gofmt` bersih; `go test ./... -p 1` dan `go test -race` seluruh paket hijau (termasuk `TestTemplatePreview` yang sebelumnya gagal); frontend `tsc`, ESLint, vitest (37 tes), dan `npm run build` (87 halaman) hijau. Migrasi 051–062 sudah diterapkan ke `payroll_db` dengan cadangan (`~/backups/payroll_db-before-hardening-2026-11-29-1226.dump`), dan runner migrasi kini mencatatnya (`schema_migrations`).

| Paket | ID yang diperbaiki | Sebagian / dilewati |
|---|---|---|
| W2 Isolasi & API | SEC-02, FIN-04, SEC-11, SEC-03, SEC-15, SEC-05, SEC-09, SEC-13, SEC-14 | Batas login hanya di memori (hilang saat restart, per instance) |
| W3 Rahasia & ops | OPS-01, DB-06, DB-22, SEC-01, SEC-08, DYN-36, OPS-13, SEC-04, OPS-04, DYN-37, OPS-03, DB-08, OPS-05, OPS-06, OPS-02, OPS-10 | Image Docker belum dibangun; shutdown belum diuji dengan proses nyata |
| W1 Pinjaman | FIN-01, FIN-05, FIN-06, FIN-07, SEC-06, FIN-16 (pinjaman), FIN-17, FIN-18, FIN-25 | Sisa potongan tak terpakai hanya dicatat di audit (belum ada refund) |
| W5 Payroll | FIN-02, FIN-08, DB-10, FIN-10, FIN-19, FIN-11, FIN-14, FIN-12, DB-01, FIN-13, FIN-20 | FIN-22 sebagian (audit + batas atas, belum persetujuan kedua); FIN-03 mesin sehat, seed Desember diperbaiki tapi data lama belum diregenerasi; FIN-09, FIN-24, FIN-15 butuh keputusan |
| W4 Database | DB-03, DB-05, DB-12, DB-14, DB-15, DB-07, FIN-21, DB-20, DB-23 | DB-04/13/23 sebagian (CHECK locked_at belum bisa: 24 periode paid punya `locked_at` NULL), DB-09/16/17/19/26 sebagian, DB-24 butuh keputusan, DB-25 temuan keliru |
| W6 Dinamis | DYN-01, DYN-02, DYN-03 (sebagian), DYN-07, DYN-11, OPS-12, DYN-12, DYN-33, DYN-38 | DYN-04, 05, 21, 26 dilewati (besar atau butuh keputusan) |
| W7 Sesi & hygiene | SEC-07 (sebagian), SEC-12, SEC-17 (sebagian), OPS-07, OPS-08, OPS-09, OPS-11 | SEC-16 temuan sebagian keliru (jalur tulis sudah terenkripsi, hanya baris seed lama yang plaintext); cookie httpOnly dilewati |

### Yang masih menunggu keputusan Anda
1. **Tabel TER kategori B dan C** yang sah (FIN-15): tabel sekarang kasar dan tidak bisa dicocokkan dengan PMK 168/2023. Tidak diisi karena tidak boleh menebak data regulasi. Angka PTKP resmi status K/I/* juga belum ada (DYN-03).
2. **Prorata karyawan masuk/keluar dan dasar pesangon** (FIN-09, FIN-24). Efek samping saat ini: karyawan aktif tanpa struktur gaji yang berlaku menghentikan perhitungan seluruh periode (422), tidak lagi dibayar Rp 7,5 juta.
3. **Data Desember dev**: 94 item bergaji bersih negatif adalah data seed lama. Belum diregenerasi; bila periode itu diproses ulang, review/approve/lock akan 409.
4. **Pemisahan tugas payroll** menyala secara bawaan (`payroll.segregation_of_duties`): satu orang tidak bisa review lalu approve, atau approve lalu pay. Organisasi dengan satu orang Finance harus mematikan pengaturan itu.
5. **Cookie httpOnly vs localStorage** untuk token (SEC-07) dan rencana enkripsi baris lama (SEC-16).
6. **Peran Super Admin lintas perusahaan** dan siapa yang boleh menambah versi aturan pajak/BPJS global (dampaknya ke semua perusahaan).
7. Saldo cuti SICK negatif (DB-24), `locked_at` untuk 24 periode paid, tipe `timestamptz` untuk kolom review/approve, dan role database aplikasi tanpa hak ubah audit (DB-04/13).
8. **Tindakan atas override `bpjs.*`** yang tersimpan: kini tidak lagi dibaca (satu sumber kebenaran di `bpjs_rules`).

### Sebelum go-live
Isi NPWP perusahaan, rekening debit (Pengaturan > Payroll), kelas risiko JKK, serta NIK, jenis kelamin, tanggal lahir, nomor KPJ dan BPJS tiap karyawan; verifikasi angka TER/PTKP/BPJS seed terhadap regulasi berlaku; set `JWT_SECRET`, `DATA_ENCRYPTION_KEY` (tepat 32 karakter), `APP_URL`, `CORS_ALLOWED_ORIGINS` (dan `TRUSTED_PROXIES` bila di belakang proxy); buat admin sungguhan lalu jalankan `go run ./cmd/migrate harden-production`. Rotasi `DATA_ENCRYPTION_KEY` dari nilai cadangan akan membuat data terenkripsi lama tidak terbaca, jadi perlu rencana rotasi. Langkah rinci ada di `docs/ops/RUNBOOK.md`.


### 6b. Tambahan setelah push pertama (W8–W9, migrasi 063–065)

| Paket | ID | Hasil |
|---|---|---|
| W8 | DB-09 | ±110 galat tertelan di handler kini dikembalikan (500), bukan nol/kosong diam-diam. Efek samping yang terungkap dan diperbaiki: dasbor selalu 0 untuk lowongan dan wawancara, pengunci skala KPI saat kalibrasi tidak pernah berlaku, ekspor bank gagal untuk baris dengan bank NULL |
| W8 | DB-16, DB-17, DB-19, DB-26 | Pagination `?page=&limit=` (maks 200, header `X-Total-Count`) pada karyawan, KPI, kehadiran, kontrak, mutasi, disiplin, offboarding, pinjaman. Finalisasi KPI dan akrual cuti tidak lagi N+1 (jumlah query tetap). Indeks audit log (migrasi 063). Agregat dasbor satu query. Belum: kandidat, lamaran, wawancara, requisisi, penawaran, bonus (masih LIMIT keras) |
| W8 | DYN-04 | Biaya jabatan berversi (`occupational_cost_rules`, migrasi 064), satu fungsi dipakai mesin dan bukti potong; BPA1 per tahun pajak parameter |
| W8 | DB-21 | Pemeriksaan karyawan satu perusahaan pada jalur tulis uang yang tersisa |
| W9 | SEC-07 | Token tidak lagi di localStorage: cookie `payroll_session` (HttpOnly, SameSite=Lax, Secure di production), perlindungan CSRF (header `X-Requested-With` + pemeriksaan Origin untuk mutasi berbasis cookie), Bearer tetap didukung untuk klien API (`X-Client: api`) |
| W9 | SEC-17 | `must_change_password` (migrasi 065): reset admin mewajibkan ganti kata sandi saat login; rute lain 403 sampai diganti |
| W9 | SEC-16 | Alat `go run ./cmd/migrate encrypt-legacy-pii` (dry-run bawaan, `--apply` transaksional dan idempoten). Dry-run pada database uji menemukan 12 nilai plaintext; belum dijalankan pada data mana pun |
| W9 | Frontend | Parameter tombol BPA1, e-Bupot, SIPP/e-Dabu diselaraskan dengan API; tombol massal yang selalu 400 dihapus |
| Lanjutan | FIN-15 | **Tabel TER kategori B (40 lapisan) dan C (41 lapisan) diperbaiki** (migrasi 066; sebelumnya 13 dan 9 lapisan kasar, hanya 6 dan 4 yang cocok dengan tabel resmi). Data diambil dari salinan terbitan tabel PP 58/2023 yang dipakai PMK 168/2023, dicocokkan dengan publikasi kedua yang independen (semua batas dan tarif cocok), dan kategori A di database cocok baris demi baris (44/44). Koreksi satu kali atas data seed dengan penjaga dimatikan hanya di dalam transaksi migrasi. Periode yang sudah dihitung dengan tabel lama tetap bernilai lama; periode terbuka harus dihitung ulang. Di data dev: 35 karyawan kategori B, 8 kategori C, semua periode berstatus paid |

**Verifikasi akhir (setelah W9):** `go vet`, `gofmt` bersih; `go test -race ./... -p 1` 32 paket hijau; frontend `tsc`, ESLint, vitest (40), dan `npm run build` (87 halaman) hijau. Migrasi 063–065 diterapkan ke `payroll_db` lewat runner dengan cadangan `~/backups/payroll_db-before-063-065-2026-11-29-1316.dump`.

**Masih terbuka dan butuh keputusan (tidak dikerjakan karena tidak boleh ditebak):** angka PTKP resmi untuk status K/I/* (DYN-03); prorata karyawan masuk/keluar dan pesangon (FIN-09, FIN-24); tabel batas jam lembur pekan kerja 6 hari (DYN-05); ambang persetujuan kedua bonus/penyesuaian (FIN-22); `locked_at` untuk 24 periode paid dan konversi `timestamptz` (DB-04/13); saldo cuti SICK negatif (DB-24); regenerasi data Desember dev (FIN-03); alur refund sisa potongan pinjaman; hitungan Super Admin terakhir lintas perusahaan; pembulatan A1 setengah-naik (selisih maksimum Rp 1); default pagination 25 versus batas lama. Lampiran DYN-21 dan DYN-26 (endpoint publik dan pemetaan host-perusahaan) dilewati karena besar dan butuh keputusan bisnis.


---

# Lampiran A — Keuangan dan transaksi payroll

# Financial Correctness, Transaction Integrity and Lifecycle Audit

Project: Sistem Payroll (Go + chi + database/sql + PostgreSQL; Next.js). READ-ONLY audit.
Method: static reading of backend/internal/{domain,delivery/http}, migrations 001-050, seeds, tests inventory, plus SELECT-only queries against payroll_db.
Nothing was written to the DB, no migration was run, no code was changed. "Not executed" means the defect is established from code plus live schema/data but was not triggered, because triggering needs writes.

Line references: `handlers.go:NNN` are real file lines. `domain/*` cites function names where files were concatenated during reading.

## Summary

| Severity | Count |
|---|---|
| CRITICAL | 3 (FIN-01, 02, 04) |
| HIGH | 11 (FIN-03, 05-14) |
| MEDIUM | 9 (FIN-15-23) |
| LOW | 2 (FIN-24, 25) |

Total 25 findings. Classes are stated per finding (most are CONFIRMED BUG from code plus live schema/data; a few are POTENTIAL VULNERABILITY, ARCHITECTURAL RISK or BUSINESS-RULE AMBIGUITY).

Answer to the known open issue (December negative net_income): it is seed data, not an engine bug. See FIN-03. The engine has a different, real defect on the TER path (FIN-02).

---

## CRITICAL

### FIN-01 Same-day manual loan payments are silently discarded (ledger loses money)
- Severity: CRITICAL. Class: CONFIRMED BUG (index definition read live from the DB and code path traced; not executed because reproduction needs INSERTs).
- Files: backend/migrations/047_loan_legacy_payments.sql, backend/internal/delivery/http/handlers_loan_book.go:150-158 (`writeLedger`), handlers_loan_actions.go:353-362 (payment), :450-466 (payoff).
- Evidence:
  - Live index: `uq_loan_ledger_legacy_payment ON loan_ledger (loan_id, component, value_date) WHERE payroll_period_id IS NULL AND kind='payment'`
  - `INSERT INTO loan_ledger (...) VALUES (...) ON CONFLICT DO NOTHING`, with no conflict target, so it swallows every unique violation.
- Root cause: migration 047 added a uniqueness rule meant for back-filled legacy rows. Manual payments are also `kind='payment'` with `payroll_period_id NULL`, so they fall under it. The idempotency key lives on a different index (`uq_loan_ledger_idempotency`), so a second payment with a new key on the same date and component hits the legacy index and is dropped without error.
- Failure scenario:
  1. HR records Rp 500,000 cash at 10:00 and another Rp 300,000 at 14:00 on the same day.
  2. The second request returns 200 "Pembayaran dicatat" and writes an audit row claiming amount 300000.
  3. The ledger holds only the first payment, so the borrower's balance is overstated.
  4. Worse: a payoff on the same date as an earlier manual payment drops the principal/interest/penalty rows, yet `HandleLoanPayoff` still sets `status='paid_off'` and cancels remaining installments (handlers_loan_actions.go:469-475). The loan closes with unrecorded principal.
- Business impact: the ledger is the declared source of truth (loan.go comments, loanSelect). Receivables are wrong and a loan can be closed while money is missing. Audit log and ledger disagree.
- Fix: scope `ON CONFLICT` explicitly to the idempotency index. Check `RowsAffected` and fail the transaction when an expected row was not inserted. Drop or narrow the legacy index, for example to rows with `idempotency_key IS NULL AND channel IS NULL`.
- Pinning test: Pest/Go integration test. Record two payments on the same date with different keys. Assert two ledger rows per component and `sum(payments)` equals the amount sent. A second test: payoff after a same-day payment must record the full quote.

### FIN-02 TER category A table has a corrupt row that shadows 9.65M-103M tiers (PPh21 overstated up to about 4x)
- Severity: CRITICAL. Class: CONFIRMED BUG (data verified live; lookup logic read; not run through the HTTP calc because that writes).
- Files: backend/migrations/002_seed_data.sql:102, backend/internal/domain/tax/tax.go `CalculateTER` (first-match loop), handlers.go:1219-1230 (`ORDER BY min_gross ASC`).
- Evidence: live `ter_rates` for A contains `8900001 | 103000000 | 0.2400` between `8550001-9650000 (0.0175)` and `9650001-10050000 (0.02)`. Migration line 102: `'A', 8900001, 103000000, 0.2400`. The intent was almost certainly `89000001-103000000` (tier after 77.5M-89M at 23%). A self-join found 26 overlapping pairs, all involving this row.
- Root cause: typo of one digit. `CalculateTER` takes the first matching tier in min_gross order. For any gross from 9,650,001 to 103,000,000 the row sorts before the correct tier and matches, so the rate is 24%.
- Failure scenario: a TK/0, TK/1 or K/0 employee with gross 15,000,000 should pay 6% (900,000). The engine computes 24% (3,600,000). Live check: for gross 15M the SQL range test returns both 0.24 and 0.06, and the first by min_gross is 0.24. 24 of 26 category-A payroll items in Nov 2025 fall in the affected range (their stored values come from the seed, which uses its own correct table, so history looks fine until recalculated).
- Business impact: any real calculation or recalculation of an open period over-withholds PPh21 for about 26 of 74 employees by up to Rp 2.7M each per month. Net pay is understated and the tax report overstated.
- Fix: migration that corrects the row to `89000001`. Add a boundary guard in `loadRulesBundle` or a migration check that tiers per category are contiguous and non-overlapping. Fail loudly if not.
- Pinning test: DB invariant test over every category (`min_gross(n+1) = max_gross(n)+1`, first min = 0, last max = -1). Engine test: gross 15M, category A, expects 6%.

### FIN-03 (known issue; ranked HIGH, listed here because it answers the open question) December negative net income is seed data, not the engine
- Severity: HIGH (see note). Class: CONFIRMED BUG in seed script; engine NOT at fault.
- Files: backend/seeds/seed_2_years_massive.py:309-363 (December branch), seeds/massive_2_years.sql.
- Evidence (live):
  - Dec 2025 and Dec 2026: 70 items each, 47 negative, min net -60,223,090, total net -1,186,326,067 per December.
  - Worst row: base 30.5M, bonus 36.6M, gross 70.55M, `pph21_amount` 129,142,800 (183% of gross).
  - Its `result_snapshot.tax_result` holds only `{method, ter_rate, tax_amount, gross_income, ter_category}`. The engine's December result always includes `tax_annual_total`, `biaya_jabatan` and `taxable_income_annual`. These keys are absent, so this row never went through `payroll.Calculate`.
  - Seed code: `annual_gross = gross * 12 + bonus` (December gross already contains the bonus, so the bonus counts 13 times and a one-off 70M month is annualised ×12). `already_paid = int(base * ter_rate) * 11` uses December's own inflated TER rate instead of the real prior withholdings.
- Hand check of what the engine does (approximate, not a measured output): the same employee has 11 prior months of 32.1M gross and 3.852M tax withheld (≈42.4M). Annual gross ≈ 423.6M. Less biaya jabatan 6M, pension ≈8.8M and PTKP 63M gives PKP ≈ 345.9M. Pasal 17 tax ≈ 55.5M. December tax ≈ 13.1M, net ≈ +55M, positive.
- Root cause: wrong December formula in the seed generator.
- Business impact: the dashboard (latest period / Nov-Dec charts, frontend admin/page.tsx:113-207) shows negative total net and any December export or tax report built from this data is wrong. Severity is HIGH because it is demo/seed data. If a client imports similar logic it would be CRITICAL.
- Engine note: the engine path itself would behave correctly, but only after FIN-02 is fixed (December uses Pasal 17 brackets, not TER), and FIN-13 applies.
- Fix: regenerate the seed by calling the real engine (or at least `annual_gross = sum(prior gross) + december gross`, `already_paid = sum(prior pph21)`). Also fix the seed's BPJS base: it uses full gross, while the engine uses base + BPJS-flagged allowances, so recalculating any seeded period changes its numbers.
- Pinning test: invariant `min(net_income) >= 0` over seeded data, and `sum(pph21 Jan..Dec) == annual Pasal 17 tax` per employee.

### FIN-04 Cross-tenant read of payroll items, bank accounts and journal (no company scope)
- Severity: CRITICAL. Class: POTENTIAL VULNERABILITY (code-verified; only one company exists in this DB, so not exercised across tenants).
- Files: handlers.go:710-721 (`HandleGetPeriodItems`), :760-770 (`HandleExportBankCSV`), :814-830 (`HandleExportJournalCSV`).
- Evidence: `WHERE pr.period_id = $1` and `... FROM payroll_runs pr JOIN payroll_periods pp ... WHERE pr.period_id = $1`; none join `pp.company_id = claims.CompanyID`. Compare `HandleGetPeriodItem` and `HandleListPeriodInputs` which do filter by company.
- Failure scenario: a user of company B with `payroll.view` or `payroll.export` passes company A's period UUID and receives names, salaries, tax, decrypted bank account numbers (`security.Decrypt`, handlers.go:~455) and the journal.
- Business impact: leak of salary and banking data across tenants (UUIDs are not guessable, so exploitation needs an id leak, but the check is simply missing). The export is also unaudited: no `RecordAuditLog` in handlers.go:760-860 (checked by line scan), contradicting the rule that every sensitive export is audited.
- Fix: join `payroll_periods` and filter `company_id`. Add an audit row for bank and journal exports. Require status `approved` or later for bank export (see FIN-14).
- Pinning test: cross-tenant 404 for each of the three endpoints (per project-standards section 5).

---

## HIGH

### FIN-05 Payroll loan settlement discards excess deductions; stale DED_LOAN inputs over-deduct the employee
- Severity: HIGH. Class: CONFIRMED BUG (code path; not executed).
- Files: handlers_loan_book.go:187-230 (`pullLoanInstallments`), :261-296 (`settleLoanInstallments`, line 284 `i, p, pen, _ := loan.AllocateAll(...)`).
- Evidence: `due := b.Summary(periodEnd).Arrears + b.Penalty(periodEnd)` is written once at sync time. At lock, `AllocateAll(owedI, owedP, penalty, remaining)` is capped at what is owed and the fourth return (`excess`) is thrown away. `remaining` is never checked after the loop.
- Failure scenario: sync pulls 1,000,000. Before locking, HR records a manual 600,000 payment (FIN-01 aside) or postpones the loan (`HandlePostponeLoan`). Payroll was already calculated with the 1,000,000 deduction (bank file includes it). At lock only 400,000 (or 0) is credited. The employee paid 1,000,000 but the ledger shows 400,000; 600,000 vanishes. The same happens for a manual `DED_LOAN` input with no loan, or for a loan paid off between sync and lock.
- Business impact: employee over-deducted and no liability recorded, no refund path.
- Fix: in settle, if `remaining > 0` after allocation, either fail the lock with a clear message or record an explicit "unapplied loan deduction" entry. In `HandleRecordLoanPayment`/`HandlePayoff`/`HandlePostpone`, refuse (or re-pull) while a non-locked period holds a `source='loan'` input for that loan (as `HandleCloseLoan` already does).
- Pinning test: sync, then record a payment, then lock. Assert lock is blocked or the excess is booked; sum(payroll loan_deduction) equals sum(ledger payment rows for the period).

### FIN-06 Settlement and manual payments race (settle does not lock loans)
- Severity: HIGH. Class: POTENTIAL VULNERABILITY (concurrency; not reproduced).
- Files: handlers_period_flow.go:146-169 (lock transaction holds only the `payroll_periods` row), handlers_loan_book.go:234-296 (reads loans via `loadLoanBook` without `FOR UPDATE`), handlers_loan_actions.go:30 (manual actions lock the `loans` row).
- Failure scenario: a manual payment (holding `FOR UPDATE` on the loan) and the lock transaction both read the same book at READ COMMITTED, each compute owed from the same state and each insert payments. Principal paid can exceed principal; nothing at DB level caps `sum(payment principal) <= disbursement` (loan_ledger has only per-row checks).
- Fix: in `settleLoanInstallments` `SELECT ... FROM loans WHERE id = ANY(...) ORDER BY id FOR UPDATE` before `loadLoanBook`. Add a deferred constraint trigger or a periodic invariant query.
- Pinning test: concurrent goroutines: lock vs payment; assert ledger principal never exceeds principal. Add to the invariants file.

### FIN-07 `HandleCloseLoan` forgives outstanding principal with no ledger entry and without the waive permission
- Severity: HIGH. Class: CONFIRMED BUG / authorization gap (code-verified).
- Files: handlers_loans.go:337-387, router.go:270 (`LoansManage`), compare handlers_loan_actions.go:540-575 (`HandleWriteOffLoan`, `LoansWaive`, writes a `writeoff` ledger row).
- Evidence: close only runs `UPDATE loan_installments SET status='cancelled' ...` and `UPDATE loans SET status='closed'`. Seeded `HR Payroll` holds `loans.manage` but not `loans.waive` (live role_permissions query).
- Failure scenario: HR Payroll closes an active loan for an employee who still owes 20M. The balance disappears, no ledger row, no waive-permission check. Offboarding (`CanComplete`) even steers users to this: it blocks completion until loans are "closed".
- Business impact: unrecorded write-off of receivables; bypasses the Finance-only write-off control.
- Fix: require `loans.waive` for close when outstanding > 0, or make close write the same `writeoff` ledger entry. Better: close only when outstanding principal is zero.
- Pinning test: closing a loan with outstanding principal as HR Payroll returns 403 (or yields a writeoff ledger row).

### FIN-08 Base salary lookup ignores effective date; silent 7,500,000 default
- Severity: HIGH. Class: CONFIRMED BUG (code; not executed).
- File: handlers.go:536-543.
- Evidence: `SELECT base_salary FROM salary_structures WHERE company_id=$1 AND employee_external_id=$2 ORDER BY effective_start_date DESC LIMIT 1` with no `effective_start_date <= period end`; `if baseSalary == 0 { baseSalary = 7500000 // default fallback }`. Overtime sync (handlers_payroll_inputs.go:243) and bonus runs do bound the date; loan planning (handlers_loans.go:234) and offboarding (:96) do not.
- Failure scenarios:
  1. A raise effective next month is entered. Recalculating this month's period (still draft/calculated) pays the new salary.
  2. A new employee without a `salary_structures` row is paid Rp 7.5M, with no anomaly flag.
- Business impact: wrong payroll, silent overpayment. Historical immutability for open periods is not guaranteed.
- Fix: add `AND effective_start_date <= period_end`. Replace the fallback with an anomaly and exclude (or fail) the employee. Share one `salaryAt(company, ext, date)` helper.
- Pinning test: future-dated salary row must not affect the current period. Employee without salary yields an anomaly, not 7.5M.

### FIN-09 Joiners/leavers: no proration, no join-date filter, leaver true-up never triggered, severance not in payroll
- Severity: HIGH. Class: CONFIRMED BUG (code reading; grep shows the engine's proration fields are never populated).
- Files: handlers.go:459-475 (snapshot select scans `join_date` but only into an unused struct field), :599 (`isDec := periodMonth == 12`), domain/payroll/engine.go:15-25 (proration branch), :81 (`IsDecemberOrLeaver`).
- Evidence: `grep -rn "IsProrated\|ActiveWorkingDays\|WorkingDaysInMonth" internal` finds uses only in the engine and models. The handler never sets them. Employee set = all `is_active` master snapshots copied at first calculation (handlers.go:439-452).
- Failure scenarios:
  - Employee who joins 20 Dec gets a full month of salary (and, if the period is calculated late, employees who joined after period end are included).
  - A leaver deactivated by `HandleCompleteOffboarding` (`is_active=FALSE`) before the final period is calculated is not paid for days worked, and a leaver's mid-year PPh21 true-up (promised by the engine) never runs.
  - Severance, UPMK and leave payout are computed for display (`HandleGetOffboarding`) but never flow into payroll or the settlement; loan outstanding is only displayed.
- Business impact: over/underpayment at every join/leave; leaver tax not reconciled.
- Fix: filter by join date and last working date; compute `ActiveWorkingDays`; set `IsDecemberOrLeaver` when the employee's last working date falls in the period; add an explicit offboarding settlement input. This is a business-rule decision (calendar days vs working days), so confirm with the owner before building.
- Pinning test: joiner on day 20 gets prorated gross; employee with `join_date > period end` is excluded; leaver in June gets a Pasal 17 reconciliation.

### FIN-10 `DED_UNPAID_LEAVE` input is dropped; approved unpaid leave never reduces pay
- Severity: HIGH. Class: CONFIRMED BUG (grep and code).
- File: handlers.go:546, 569-570 (`unpaidDed += amt`); `unpaidDed` is never read afterwards. `EmployeeInput` has no field for it (models.go) and the manual input form offers "Potongan cuti tidak berbayar" (handlers_payroll_inputs.go:24).
- Evidence: unpaid-leave deduction in the engine comes only from `UnpaidLeaveDays`, which the handler fills from `absentDaysInPeriod` and only when `attendance.absence_deduction_enabled` is true (default false). `absentDaysInPeriod` treats approved leave as "not absent" (domain/attendance `CountAbsent`: `onLeave(d)` → skip), and `is_paid` leave types are not consulted for payroll (`grep is_paid` finds no payroll use).
- Failure scenario: HR enters a 500,000 unpaid-leave deduction; payroll silently ignores it. An employee on approved unpaid leave is paid in full.
- Business impact: payroll overpayment; the UI offers a control that does nothing.
- Fix: either map the input into `OtherDeductions` (or a dedicated field) or remove it from `inputComponents`. Feed approved unpaid-leave days into `UnpaidLeaveDays`.
- Pinning test: a `DED_UNPAID_LEAVE` input of N reduces net by N; approved unpaid leave of 2 days reduces by 2 × base/divisor.

### FIN-11 Stale calculations are not blocked from review, approval and lock
- Severity: HIGH. Class: CONFIRMED BUG (code reading).
- Files: handlers_period_flow.go:88-105 (`HandleReviewPeriod` checks only that items exist), :107-120, :146-169; handlers_payroll_adjustments.go:101-140 (`HandlePeriodChanges`, advisory only); handlers_payroll_inputs.go:53 (inputs editable while `calculated`).
- Evidence: after a calculation, inputs, adjustments, salary, allowances or loans can still change while status stays `calculated`. Nothing compares `payroll_runs.run_at` with later changes before review/approve/lock. Further, `HandlePeriodChanges` counts only `created_at > run_at`, so a deleted input, a changed loan payment, a new or changed bonus run application, or a modified settings rule is not detected as stale.
- Failure scenario: HR deletes a 5M overtime input after calculating, then marks the period reviewed. Payslips and bank file still show 5M overtime. Locking publishes payslips from the old run and `settleLoanInstallments` uses the old `loan_deduction`.
- Business impact: published payslips and bank transfers differ from the current input state.
- Fix: stamp `inputs_changed_at` on the period (trigger or in each mutator) and require `run_at >= inputs_changed_at` for review, approve, lock. Include deletes.
- Pinning test: add input, calculate, delete input, review returns 409.

### FIN-12 Journal export reads zeroed `payroll_runs.total_*` and cannot balance with the cash actually paid
- Severity: HIGH. Class: CONFIRMED BUG (code + live data).
- Files: handlers.go:814-860 (`HandleExportJournalCSV`), infrastructure/exporter/bank_and_journal.go `GenerateCondensedJournalCSV`.
- Evidence:
  - All 24 seeded runs have `total_gross = total_net = 0` (live query). `payroll_runs.total_*` is read only by this export (grep), so every seeded period exports an all-zero journal.
  - The handler passes gross into `TotalBaseSalary` and fills none of `TotalLoanDeductions`, `TotalUnpaidLeave`, `TotalReimbursement`, `TotalFixedAllowances` and similar.
  - Cash credit is computed as `debit − credits` (a plug), then printed as `TOTAL ... BALANCED` with debit equal to debit, so the "balanced" line is always true.
  - Real cash paid is `sum(net_income) = gross − BPJS_emp − PPh − loan − unpaid − other + reimbursement + non-taxable allowances`. The journal's bank credit omits loan, other deductions and reimbursement, so the bank amount differs from the bank CSV total.
- Business impact: accounting export is not reconcilable with the transfer file; employee loan receivable never credited.
- Fix: compute journal lines from `payroll_items` aggregates in one query, include every deduction and non-taxable amount, and assert `sum(credit) = sum(debit)` and bank credit equals `sum(net_income)` before returning. Backfill (or stop reading) `total_*`.
- Pinning test: invariant `sum(payroll_items.net_income) = journal bank credit` for a period with loans and reimbursements.

### FIN-13 December reconciliation silently under-counts when prior months are not locked/paid
- Severity: HIGH. Class: CONFIRMED BUG (code reading).
- File: handlers_simulation.go:15-30 (`previousMonths`), handlers.go:619-621.
- Evidence: `pp.status IN ('locked','paid')` with `pp.month < $3` and no check that eleven (or all expected) prior periods exist and are final. Result `(0,0,0)` is indistinguishable from "no history".
- Failure scenario: a prior month is still `approved`, or a period was never created for a joiner's earlier months of employment: December annual gross and withheld tax are computed over fewer months. Under-withholding is silent and no anomaly is raised. Also the employee's prior months at other employers are not captured (no input), which is a business-rule gap.
- Fix: return the count of months included; add an anomaly when a company period with month < 12 for that year is missing or not final for an employee who was active then; block December calculation until prior periods are locked/paid.
- Pinning test: December with month 10 in `approved` status yields an anomaly or 409.

### FIN-14 Negative or critical-anomaly net pay is not blocking anywhere in the flow
- Severity: HIGH. Class: CONFIRMED BUG (code reading).
- Files: domain/payroll/engine.go:129-135 (flag only), handlers_period_flow.go (no checks), handlers.go:760-810 (bank CSV).
- Evidence: `NEGATIVE_NET_INCOME` is stored in `result_snapshot.anomalies`, but `HandleReviewPeriod`, `HandleApprovePeriod`, `HandleLockPeriod`, and `HandleExportBankCSV` ignore it. Export runs in any status (no status check), including `draft`/`calculated`. The live data already contains 94 negative items (FIN-03) whose `anomalies` array is empty.
- Failure scenario: a negative-net employee is approved and the bank CSV contains a negative amount. A bank portal may reject the whole file or invert the transfer.
- Fix: refuse approve/lock when any item has `net_income < 0` or a critical anomaly unless explicitly acknowledged with a reason; export bank file only at `approved/locked/paid`; skip or reject `amount <= 0` rows; store a `CHECK (net_income >= 0)` or an acknowledged-exception flag.
- Pinning test: period with a negative-net item cannot be approved without acknowledgement; bank export in `draft` returns 409.

---

## MEDIUM

### FIN-15 Tax and BPJS rules are not versioned by date; TER tables for B and C look truncated
- Severity: MEDIUM. Class: BUSINESS-RULE AMBIGUITY (partly verified).
- Files: handlers.go:1219-1260 (`loadRulesBundle`), domain/settings (jp ceiling default).
- Evidence: `SELECT ... FROM ter_rates ORDER BY min_gross`, `pph21_brackets`, `ptkp_values` are loaded without `effective_start/effective_end` filters or company scope. Recalculating a past open period uses today's rules. Live TER tops: A ends at 34% over 1.4B, B at 25% above 100M, C at 20% above 50M, which does not look like the regulation (all three categories rise to the same top rate) but the figures are flagged `TODO-VERIFY` in code, so I could not confirm. `bpjs.jp_wage_ceiling` default 10,042,300 is a 2024-era figure (flagged `TODO-VERIFY`).
- Business impact: possible under-withholding for high earners in B/C; rule changes alter history.
- Fix: load rules by period end date; store the rule set used in `result_snapshot`; have a tax specialist confirm B/C tables and the JP ceiling.
- Pinning test: rule row with future `effective_start` is ignored for the current period.

### FIN-16 No segregation of duties in the payroll lifecycle; direct loan creation bypasses approval
- Severity: MEDIUM. Class: ARCHITECTURAL RISK.
- Files: handlers_period_flow.go (no actor comparison), router.go:103-118; handlers_loans.go:253-307 (`HandleCreateLoan` inserts with default `status='active'`, writes disbursement).
- Evidence: live roles: Super Admin holds manage, review, approve, lock, pay, inputs. Nothing in `runPeriodTransition` checks `approved_by != reviewed_by != calculated_by`. `loans.manage` (HR Payroll) can create an active loan directly, while the request path enforces `requester != approver` (handlers_loan_actions.go:180).
- Business impact: one person can create loan, calculate, approve, lock, pay. Insider-fraud risk and weak control evidence.
- Fix: enforce reviewer ≠ approver ≠ locker when more than one eligible user exists, or document the control as a configurable setting. Route direct loan creation through the same approval rule.
- Pinning test: approver equals reviewer returns 403 (when the setting is on).

### FIN-17 Loan arrears are computed three different ways
- Severity: MEDIUM. Class: CONFIRMED BUG (code reading).
- Files: handlers_loans.go:43-47 (list SQL), :123-137 (detail via `loanLedger`), handlers_loan_book.go:126-132 (`Summarize`, book).
- Evidence: the list subtracts `SUM(amount) WHERE kind='payment'` of all components, so penalty payments reduce arrears. The detail counts only principal/interest payments. The book also counts interest waivers as paid. The same loan can show different arrears in list, detail and payroll pull.
- Business impact: users see inconsistent balances; list understates arrears after penalty payments.
- Fix: one function (the book) for all reads, or one SQL view.
- Pinning test: after paying penalty through payroll, list arrears equals detail arrears equals pulled amount.

### FIN-18 Manual `DED_LOAN` input is additive with synced loan input; no link to a loan
- Severity: MEDIUM. Class: CONFIRMED BUG (code reading).
- Files: handlers_payroll_inputs.go:17-25, :96-153 (`DED_LOAN` is allowed as manual input), handlers.go:557-568 (sums all inputs of that code).
- Failure scenario: HR syncs inputs (source `loan`) then adds a manual `DED_LOAN` for the same cuts; both are summed. There is no uniqueness on manual inputs, so double-clicks also duplicate (inputs table has no idempotency for manual entries). Settlement caps at owed (FIN-05) so the excess is lost.
- Fix: forbid manual loan-code inputs (only the sync may create them) and add an idempotency key to manual inputs.
- Pinning test: manual `DED_LOAN` returns 400; duplicate manual input returns the existing row.

### FIN-19 Unpaid-leave and absence deductions do not reduce taxable gross
- Severity: MEDIUM. Class: BUSINESS-RULE AMBIGUITY.
- File: domain/payroll/engine.go:58, :75-77, :123.
- Evidence: gross for TER/Pasal 17 and for the BPJS base uses the full base salary; `unpaidLeaveDeduction` only lowers net. Under an unpaid day, the employee was not paid that income, so tax is generally due on income actually received.
- Impact: over-withholding tax and over-computed BPJS on absence months. The correct treatment depends on company policy (BPJS wage base is usually contractual), so it needs an owner decision. I did not change or assume anything.

### FIN-20 `HandleCreatePeriod` has no validation and no DB check on month/dates
- Severity: MEDIUM. Class: CONFIRMED BUG (code + schema).
- File: handlers.go:371-393; `\d payroll_periods` shows only a status CHECK and `UNIQUE(company_id, year, month)`.
- Evidence: year, month, start/end, name come straight from the body. Any insert error (not only the unique violation) is reported as "Periode ... sudah ada". Month 13, end before start, or overlapping dates can be stored; `previousMonths` and the `isDec` flag key off `month`.
- Related: live data has Dec 2026 periods in `paid` status while the system date is 2026-11-29, and no guard prevents locking or paying a period that has not ended.
- Fix: validate 1-12, `start <= end`, dates inside the named month, non-future lock/pay; add DB CHECKs.
- Pinning test: month 13 returns 400; lock before end date returns 409 (if that rule is chosen).

### FIN-21 Payroll calculation does N+1 reads outside the transaction
- Severity: MEDIUM. Class: ARCHITECTURAL RISK.
- File: handlers.go:536-640.
- Evidence: inside the employee loop it runs on `s.DB` (not `tx`): salary query, variable inputs query, adjustments query, plus `absentDaysInPeriod` (3 queries each). That is roughly 6 round trips per employee, so 70 employees give about 420 queries, growing linearly. Reads happen outside the transaction that holds the period lock, so inputs changed by another transaction between reads are mixed in (inputs mutators lock the period row, but the calc reads without the lock snapshot). The snapshot-copy `INSERT` (line 439) is also outside the transaction.
- Impact: perf at scale and subtle non-repeatable reads; a run can mix pre- and post-change data.
- Fix: read through `tx` (use REPEATABLE READ for the calculate transaction) and batch queries with `WHERE employee_external_id = ANY($..)`, group in Go.
- Pinning test: query-count assertion for 70 employees (project standard 8).

### FIN-22 Bonus item amounts and manual adjustments are editable without audit, ceiling or second approval
- Severity: MEDIUM. Class: ARCHITECTURAL RISK.
- Files: handlers_bonus.go:232-280 (`HandleUpdateBonusItem`; no `RecordAuditLog`, no reason, amount up to `maxSalary`), domain/payroll/adjustment.go (`MaxAdjustment` ≈ 1e12), handlers_bonus.go:282-333 (apply, no actor control).
- Evidence: a draft bonus item amount can be overwritten with no log of old/new value. Adjustment earnings are added to taxable `bonusAmt` and appear as bonus.
- Impact: untraceable manual pay changes; the audit trail is incomplete for money-affecting edits.
- Fix: audit old/new, require a reason when changing a calculated amount, and add an approval threshold.
- Pinning test: updating a bonus item writes an audit row with before/after.

---

## MEDIUM (data integrity)

### FIN-23 Missing DB constraints on payroll runs/items; no immutability guard on locked periods
- Severity: MEDIUM. Class: ARCHITECTURAL RISK.
- Evidence (live): `payroll_runs` has no `UNIQUE(period_id)`; `payroll_items` has no `UNIQUE(run_id, employee_snapshot_id)`; triggers exist only for loan_ledger, kpi_results and document_template_versions. `payroll_runs.period_id` and `payroll_items.run_id` cascade on delete. `HandleCalculatePayroll` does `DELETE FROM payroll_runs WHERE period_id=$1` (handlers.go:515) guarded only by an application-level status check under `FOR UPDATE`.
- Impact: a duplicate run or a direct SQL/other-service write to a locked period's items is not prevented by the database. Readers use `ORDER BY run_at DESC LIMIT 1` in some places (handlers.go:330, :828, settle) and "any run" in others (`HandleGetPeriodItems`, bank export), so duplicates would double-pay in the bank file.
- Fix: `UNIQUE(period_id)` on payroll_runs, `UNIQUE(run_id, employee_snapshot_id)`, a trigger blocking UPDATE/DELETE on payroll_items/runs when the period is `locked`/`paid`, and `CHECK` totals consistency.
- Pinning test: DB-level test that inserting a second run fails and updating a locked item fails.

---

## LOW

### FIN-24 Offboarding severance basis and reason mapping are ambiguous
- Severity: LOW. Class: BUSINESS-RULE AMBIGUITY.
- Files: domain/offboarding/offboarding.go `CalculateSeverance`, handlers_offboarding.go:96-109.
- Evidence: wage basis is `base_salary` only (PP 35/2021 uses base plus fixed allowances). Reason `other` falls to the default multiplier 1.0 for both pesangon and UPMK (full PHK), while `termination` maps to the Pasal 52 (0.5) case. Kinds `efficiency_loss`/`deceased` are unreachable from the API. Output is advisory only (see FIN-09).
- Fix: confirm basis and reason mapping with HR/legal; restrict `other` to a manual amount.

### FIN-25 Loan payment idempotency and dating edge cases
- Severity: LOW. Class: CONFIRMED BUG (minor).
- Files: handlers_loan_actions.go:335-339, :314-318.
- Evidence: a replayed key returns 200 "sudah tercatat" even when the amount or date differs from the stored payment. Payment/payoff dates can be back-dated without a lower bound (`date.After(today())` is the only check), including into already-locked payroll periods. Same-key replays for `payoff` are not pre-checked; they rely on status `paid_off`.
- Fix: store and compare a request hash with the key; restrict back-dating to the open period or require a reason.

---

## What is solid

- Period transitions run under `SELECT ... FOR UPDATE` on `payroll_periods` with a transition table (`runPeriodTransition`, `payroll.CanTransition`); recalculating a locked/paid period is refused, and the calculate path replaces the run atomically in one transaction (handlers.go:441-690, test `payroll_atomic_test.go`).
- Money is `bigint` whole rupiah end to end; rounding via `math.Round` in one place per component; flat/annuity schedule math is integer-safe (`applyFlat`, `roundDiv`).
- `loan_ledger` is append-only (UPDATE/DELETE/TRUNCATE triggers), payroll payments are idempotent per (loan, period, kind, component), and the cap logic (`CapDeduction`) keeps loan cuts below net pay.
- Loan approve enforces requester ≠ approver, re-plans under the loan row lock, and every manual loan action locks the loan row first (`beginLoanAction`).
- Employee snapshots per period prevent duplicate employees on recalculation (`NOT EXISTS` + `DISTINCT ON`) and keep PTKP/NPWP/bank stable between calculations.
- Variable inputs from approved requests and bonus runs are consumed once via the `uq_variable_inputs_source_ref` unique index; the manual period-input endpoints lock the period row.
- Inputs, adjustments and bonus apply are restricted to draft/calculated periods; returned periods clear review/approval stamps.
- Loan product creation validates limits (rate, penalty value, tenor) in the application and with DB CHECK constraints.

## Absent / out of scope (stated plainly, no findings written)

- No payment gateway, webhook or subscription/recurring-billing code exists; the idempotency, retry and webhook scenarios in the audit template do not apply. Payment is a manual "mark paid" status flip (`HandleMarkPaid`), with no bank-confirmation reconciliation.
- No refunds, credit notes, invoices or accounts-receivable module (other than employee loans).
- Reimbursement is an approved `employee_requests` row pulled by `HandleSyncPeriodInputs`; it is non-taxable and added to net. There is no separate reimbursement run or receipt validation to audit.
- KPI results (`kpi_results`) do not feed payroll automatically. KPI bonus enters only through the manual `BONUS_KPI` input; there is no KPI-to-payroll code path to audit.
- No `reversal` handler for the loan ledger: the `reversal` kind exists in the schema (046) but no endpoint creates it, so a mistaken payment cannot be corrected through the application (noted as a gap, not a defect).
- No payroll reopen after lock/pay (by design). A correction after lock would need an adjustment in the next period; no such flow exists.
- Not audited here (other areas): authentication, RBAC middleware internals, frontend code, recruitment/HR modules, PDF payslip rendering, BPJS and Bukti Potong export content.
- Not executed: any write path. Findings marked "not executed" rest on code, schema and live read-only data.


---

# Lampiran B — Database dan performa

# Database Audit: Schema Integrity & Query Performance

Scope: `payroll_db` (PostgreSQL, tz Asia/Jakarta from postgresql.conf), `backend/migrations/001..050`, `backend/internal/delivery/http/*.go`.
Method: read-only. `psql` SELECT/EXPLAIN (no ANALYZE) only; migrations and Go code read statically. Nothing was written to the DB or the project.
Row scale in this DB (small): attendance_records 33,900; audit_logs 1,835; employee_snapshots 1,754 (74 pool + 1,680 per-period); payroll_items 1,680; payslips 1,680; payroll_runs 24; payroll_periods 24 (all `paid`); loans 21.
Because the data is small, every EXPLAIN shows Seq Scans that the planner would pick anyway. Performance findings are therefore marked POTENTIAL unless the code shape itself is the defect.

Class legend: CONFIRMED = reproduced by query or by reading the exact code/DDL; POTENTIAL = plausible, needs scale/concurrency to bite; ARCHITECTURAL RISK = design weakness, no current defect.

## Summary table

| ID | Sev | Class | Title |
|---|---|---|---|
| DB-01 | CRITICAL | CONFIRMED | `payroll_runs.total_*` are 0 in all 24 runs while items sum to billions |
| DB-02 | CRITICAL | CONFIRMED (cause unverified) | 94 payslips have negative net pay; December PPh21 exceeds gross |
| DB-03 | HIGH | CONFIRMED | `audit_logs` is not append-only (no triggers, no TRUNCATE guard) |
| DB-04 | HIGH | CONFIRMED | Payroll history is deletable and cascades from periods/companies; no DB guard on locked periods |
| DB-05 | HIGH | CONFIRMED | Unique index from migration 040 does not exist in `payroll_db`; snapshot insert is outside the transaction |
| DB-06 | HIGH | CONFIRMED | No migration runner or ledger; start.sh/Makefile apply only 001/002 |
| DB-07 | HIGH | CONFIRMED | Payroll calculation is N+1 (about 8 queries per employee), run on `s.DB` while a tx holds a row lock |
| DB-08 | HIGH | CONFIRMED | No pool limits, no server timeouts, zero context-aware DB calls |
| DB-09 | HIGH | CONFIRMED | Swallowed errors in payroll read path silently drop employees / default salary |
| DB-10 | HIGH | CONFIRMED | Salary lookup ignores the pay period; hard-coded 7,500,000 fallback; no overlap constraint |
| DB-11 | HIGH | CONFIRMED | No UNIQUE/CHECK on `payroll_items`/`payslips`/`payroll_runs` money rows |
| DB-12 | MEDIUM | CONFIRMED | Audit writes are outside the business transaction and their error is discarded |
| DB-13 | MEDIUM | CONFIRMED | 24 `paid` periods have `locked_at` NULL; approval timestamps are `timestamp without time zone` |
| DB-14 | MEDIUM | CONFIRMED | 85 foreign keys lack a leading-column index (table below) |
| DB-15 | MEDIUM | CONFIRMED | `::text` casts on uuid columns defeat indexes (kpi, roles) |
| DB-16 | MEDIUM | CONFIRMED | Unbounded list/report/export queries |
| DB-17 | MEDIUM | CONFIRMED | Per-row query loops outside payroll (KPI finalize, loan pull, leave accrual) |
| DB-18 | MEDIUM | POTENTIAL | `loanSelect` runs 8 correlated subqueries per row |
| DB-19 | MEDIUM | POTENTIAL | Audit list: leading-wildcard ILIKE, COUNT + OFFSET paging, INNER JOIN hides NULL-user rows |
| DB-20 | MEDIUM | POTENTIAL | Time-zone handling depends on server config; `today()` uses process clock |
| DB-21 | MEDIUM | ARCHITECTURAL RISK | `employee_external_id` is a soft key with no FK; `users.employee_external_id` unique across companies |
| DB-22 | MEDIUM | CONFIRMED | Seed migration 002 is not re-runnable for tax tables, yet start.sh runs it on every start |
| DB-23 | LOW | CONFIRMED | 7 status/type columns without CHECK |
| DB-24 | LOW | CONFIRMED | 70 negative SICK leave balances; no floor |
| DB-25 | LOW | POTENTIAL | Dashboard divides by `totalEmployees` (NaN breaks JSON) |
| DB-26 | LOW | CONFIRMED | Dashboard aggregates recomputed per request |
| DB-27 | LOW | CONFIRMED | Legacy `loan_schedules` table kept beside `loan_installments`; inconsistent soft-delete vocabulary |

Counts: CRITICAL 2, HIGH 9, MEDIUM 11, LOW 5 (27 total).

---

## CRITICAL

### DB-01 `payroll_runs.total_*` are zero for every run
- Severity: CRITICAL. Class: CONFIRMED (query).
- Location: `payroll_runs.total_gross/total_net/total_pph21/total_bpjs_employee/total_bpjs_employer`; consumer `handlers.go:827` (journal export).
- Evidence:
```sql
select p.name, r.total_gross, s.g sum_items_gross, r.total_net, s.n
from payroll_runs r join payroll_periods p on p.id=r.period_id
join (select run_id, sum(gross_income) g, sum(net_income) n from payroll_items group by 1) s on s.run_id=r.id;
-- 24 of 24 rows: total_gross=0, total_net=0, total_pph21=0, total_bpjs_employee=0
-- e.g. Payroll Januari 2025: items gross 1,481,374,258, net 1,295,620,532
```
  The live calc path writes totals correctly (`handlers.go:674`), so the zeros come from the seed script (`backend/seeds/seed_2_years_massive.py:287` inserts runs without totals). Verified by reading the script and the live result, not by re-running either.
- Impact: `HandleExportJournal` (`handlers.go:827`) reads `pr.total_*` and would emit a zero-value accounting journal for every seeded period. Any report that trusts the denormalised totals disagrees with the items.
- Fix: derive, do not store. Either drop the five columns and use a view, or keep them and enforce equality.
```sql
CREATE VIEW payroll_run_totals AS
SELECT run_id, SUM(gross_income) total_gross, SUM(net_income) total_net, SUM(pph21_amount) total_pph21,
       SUM(bpjs_employee) total_bpjs_employee, SUM(bpjs_employer) total_bpjs_employer
FROM payroll_items GROUP BY run_id;
-- one-off repair of existing rows (needs approval; it is an UPDATE):
-- UPDATE payroll_runs r SET total_gross=v.total_gross, ... FROM payroll_run_totals v WHERE v.run_id=r.id;
```
- Test: invariants test `SUM(payroll_items.*) = payroll_runs.total_*` for every run; run it against seed output and after every `HandleCalculatePayroll`.

### DB-02 Negative net pay and runaway December PPh21
- Severity: CRITICAL. Class: CONFIRMED anomaly in data; root cause NOT verified (payroll-engine domain, outside this audit).
- Evidence:
```sql
select count(*) filter (where net_income<0) from payroll_items;               -- 94
select count(*) filter (where pph21_amount>gross_income), count(*)            -- 94 of 140 December items
from payroll_items i join payroll_runs r on r.id=i.run_id join payroll_periods p on p.id=r.period_id where p.month=12;
-- EMP-053 Dec 2025: gross 70,551,156, pph21 129,142,800, net -60,223,090 (Jan-Nov: gross 396,558,089, tax 51,464,881)
```
  Both December periods (2025 and 2026): run totals net -1,186,326,067, pph21 4,166,143,250 vs gross 3,056,374,258.
- Impact: payslips with negative take-home. Annual tax withheld (about 180M) is far above any plausible annual liability for about 466M gross.
- Fix: not a DDL fix. Hand to the financial-logic auditor. DB-side guard: `CHECK (net_income >= 0)` once the cause is fixed, or a documented `deficit` field if negative nets are legitimate.
- Test: property test that December true-up `pph21 <= gross` and `net >= 0` for a 12-month fixture.

---

## HIGH

### DB-03 `audit_logs` is not append-only
- Severity: HIGH. Class: CONFIRMED.
- Evidence: `select tgname from pg_trigger where not tgisinternal` returns only `trg_versions_*`, `kpi_results_*`, `loan_ledger_*`. `audit_logs` (1,835 rows) has none; `payroll_*`, `payslips`, `salary_structures` have none. `audit_logs.user_id` FK has no ON DELETE and `users` can be deleted by SQL.
- Impact: any DB role with table rights (or a handler bug) can UPDATE/DELETE/TRUNCATE the audit trail; the project standard requires block UPDATE, DELETE and TRUNCATE.
- Fix:
```sql
CREATE FUNCTION audit_logs_append_only() RETURNS trigger LANGUAGE plpgsql AS
$$ BEGIN RAISE EXCEPTION 'audit_logs is append-only'; END $$;
CREATE TRIGGER audit_logs_guard BEFORE UPDATE OR DELETE ON audit_logs FOR EACH ROW EXECUTE FUNCTION audit_logs_append_only();
CREATE TRIGGER audit_logs_no_truncate BEFORE TRUNCATE ON audit_logs FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_append_only();
```
  Also `REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM <app_role>` (the app currently connects as `postgres` superuser, which bypasses grants; use a dedicated app role).
- Test: Pest/Go integration test that UPDATE, DELETE and TRUNCATE on `audit_logs` each raise.

### DB-04 Payroll history is deletable and cascades
- Severity: HIGH. Class: CONFIRMED (schema); exploitability is app/SQL level, ARCHITECTURAL RISK for the cascade chain.
- Evidence: `payroll_runs.period_id ... ON DELETE CASCADE`, `payroll_items.run_id ... ON DELETE CASCADE`, `payslips.payroll_item_id ... ON DELETE CASCADE`, `payroll_periods.company_id ... ON DELETE CASCADE`; about 75 foreign keys cascade from `companies` (full list from `pg_constraint where confdeltype='c'`: users, salary_structures, payroll_periods, leave_*, kpi_*, loans, loan_products, employee_snapshots, ...). `handlers.go:515` runs `DELETE FROM payroll_runs WHERE period_id=$1` on recalc, guarded only by `CanTransition` in Go. No trigger forbids deleting items of `locked`/`paid` periods.
- Impact: one `DELETE FROM companies` or `DELETE FROM payroll_periods` silently erases payslips, items and loan links. Published payslips (1,680 `seen`) depend on an application check alone.
- Fix: change history FKs to `RESTRICT` and add a guard trigger:
```sql
ALTER TABLE payroll_runs  DROP CONSTRAINT payroll_runs_period_id_fkey,
  ADD CONSTRAINT payroll_runs_period_id_fkey FOREIGN KEY (period_id) REFERENCES payroll_periods(id) ON DELETE RESTRICT;
-- same for payroll_periods.company_id; keep payroll_items.run_id CASCADE only if a trigger below blocks locked periods
CREATE FUNCTION forbid_locked_period_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE st text; BEGIN
  SELECT p.status INTO st FROM payroll_runs r JOIN payroll_periods p ON p.id=r.period_id
   WHERE r.id = COALESCE(OLD.run_id, OLD.id);
  IF st IN ('locked','paid') THEN RAISE EXCEPTION 'period % is locked', st; END IF; RETURN OLD; END $$;
```
  (Recalc then needs the DELETE only for non-locked states, which the trigger allows.)
- Test: attempt `DELETE FROM payroll_runs` / `payroll_periods` / `companies` on a paid period and assert failure.

### DB-05 Unique index of migration 040 is absent; snapshot insert is outside the transaction
- Severity: HIGH. Class: CONFIRMED.
- Evidence:
```sql
select indexname from pg_indexes where indexname like 'uq_snapshot%';   -- 0 rows
-- employee_snapshots indexes: only uq_employee_pool (WHERE period_id IS NULL), idx_emp_snap_ext_period (non-unique)
select count(*) from (select 1 from employee_snapshots where period_id is not null
  group by company_id, employee_external_id, period_id having count(*)>1) x;   -- 0 today
```
  `040_unique_period_snapshots.sql` wraps `CREATE UNIQUE INDEX` in a `DO` block that only emits `RAISE NOTICE` when duplicates exist, so a failed index creation is silent. The DB is currently clean (0 duplicate rows, 70 distinct employees per period), so the PENDING "3x snapshot" note is not reproducible now, but nothing prevents it.
  `handlers.go:~432` runs the snapshot `INSERT ... WHERE NOT EXISTS` on `s.DB` before `Begin()`; two concurrent calculations both pass NOT EXISTS (READ COMMITTED) and insert duplicates. `handlers.go:459` masks it with `DISTINCT ON`, but `payroll_items` of the other snapshot are then orphaned from reports that join by period.
- Fix:
```sql
CREATE UNIQUE INDEX CONCURRENTLY uq_snapshot_per_period
  ON employee_snapshots(company_id, employee_external_id, period_id) WHERE period_id IS NOT NULL;
```
  and use `INSERT ... ON CONFLICT DO NOTHING` inside the calc transaction after `FOR UPDATE` on the period row. Make 040 fail loudly (`RAISE EXCEPTION`) instead of NOTICE.
- Test: two concurrent calculate requests for the same period leave exactly N snapshots and one run.

### DB-06 No migration runner; fresh install is not reproducible by the documented commands
- Severity: HIGH. Class: CONFIRMED.
- Evidence: `to_regclass('schema_migrations')` is NULL; no migration code in `backend/cmd/api/main.go`. `start.sh` applies only `001_initial_schema.sql` and `002_seed_data.sql`; `Makefile migrate` the same two. 003..050 (48 files) are applied only by (a) `docker-compose.yml` mounting `./backend/migrations` into `/docker-entrypoint-initdb.d`, which runs only on an empty data volume, alphabetical, with no `ON_ERROR_STOP`, or (b) by hand. A developer following `make migrate` / `./start.sh` gets a database missing payroll_runs flow tables (003), RBAC (005), loans (010/046), etc. and a backend that fails at runtime. Numbering is contiguous 001..050, no duplicates, no down scripts.
- Impact: schema drift between environments; 040 above shows a migration can half-apply unnoticed.
- Fix: adopt a runner (goose/golang-migrate) with a `schema_migrations` ledger; `start.sh`/`make migrate` loop `for f in migrations/*.sql; do psql -v ON_ERROR_STOP=1 -1 -f "$f"; done` as the minimum. Add a CI job that builds a fresh DB and compares `pg_dump -s` to the live one.
- Test: CI creates an empty database from the migration set and runs the invariants file.

### DB-07 Payroll calculation is N+1 and bypasses its own transaction
- Severity: HIGH. Class: CONFIRMED (code); query counts are derived from reading, not measured.
- Location: `handlers.go:400-690` (`HandleCalculatePayroll`).
- Evidence: inside `for _, emp := range employees` it issues on `s.DB` (not `tx`): salary lookup (`:535`), variable inputs (`:549`), adjustments (`:580`), `absentDaysInPeriod` (3 queries, `handlers_attendance.go:491-515`), `previousMonths` in December (`handlers_simulation.go:15`), then 2 inserts on `tx`. About 8-9 round trips per employee, about 600 for the 70-employee company, plus the open `empRows` cursor (`defer empRows.Close()`) pinning another connection. The tx holds `FOR UPDATE` on the period row and deletes the previous run while those reads run on other connections, so they see pre-delete state, not tx state.
- Impact: slow recalcs that scale linearly with headcount; with any `SetMaxOpenConns` below about 3 the handler deadlocks on itself; inconsistent reads inside one logical operation.
- Fix: preload per-company maps once (salary by ext via `DISTINCT ON (employee_external_id) ... ORDER BY employee_external_id, effective_start_date DESC`; variable inputs and adjustments by `period_id` grouped in Go; attendance counts via one `GROUP BY employee_external_id` query; previous-months via one grouped query), pass `tx` to all reads, insert items with `COPY`/multi-row insert.
- Test: assert query count with a counting `driver.Driver` wrapper (<= 15 queries for 70 employees); equal results before/after.

### DB-08 No pool limits, server timeouts, or context propagation
- Severity: HIGH. Class: CONFIRMED.
- Evidence: `main.go:20` `sql.Open` with no `SetMaxOpenConns/SetMaxIdleConns/SetConnMaxLifetime`; `http.ListenAndServe(":"+port, router)` at `main.go:52` (no ReadHeader/Read/Write/Idle timeouts, no `http.Server`); `grep QueryContext|ExecContext|BeginTx` over `backend/internal` returns 0 hits (the `r.Context()` hits are only for `principalFrom`); `router.go` has no `middleware.Timeout`. 156 `.Query(` call sites.
- Impact: unlimited connections (Postgres default `max_connections=100` exhausted by bursts or slowloris); a cancelled client does not cancel the query; long reports hold connections indefinitely.
- Fix: `db.SetMaxOpenConns(25); db.SetMaxIdleConns(10); db.SetConnMaxLifetime(30*time.Minute)`; `srv := &http.Server{ReadHeaderTimeout: 5s, ReadTimeout: 30s, WriteTimeout: 60s, IdleTimeout: 120s}`; migrate to `QueryContext(r.Context(), ...)`; set `statement_timeout` per role. Do the DB-07 fix first, or lowering the pool will deadlock calc.
- Test: load test with 200 concurrent requests stays below the pool cap; cancelled request leaves no `pg_stat_activity` row.

### DB-09 Swallowed errors in financial reads
- Severity: HIGH. Class: CONFIRMED (code).
- Evidence: `handlers.go:466-470` `_ = empRows.Scan(...)` and no `empRows.Err()`; `:535-543` `_ = s.DB.QueryRow(salary).Scan(&baseSalary)` then `if baseSalary == 0 { baseSalary = 7500000 }`; `:580` adjustments query `err == nil` else silently skipped; `grep rows.Err()` finds 7 checks for 156 queries. The `RecordAuditLog` insert result is `_, _ =` discarded (`middleware.go:74`).
- Impact: a transient DB error, a lock timeout or a scan type mismatch makes an employee vanish from a payroll run, or be paid 7,500,000 instead of an error. Adjustments (deductions) lost without trace. A run is then committed as correct.
- Fix: propagate every error; treat `sql.ErrNoRows` for salary as a blocking validation error ("karyawan X belum punya struktur gaji"), never a default; check `rows.Err()` after every loop.
- Test: inject a failing DB (sqlmock) at each query in calc and assert the request fails with no run committed.

### DB-10 Salary selection ignores the period; weak salary constraints
- Severity: HIGH. Class: CONFIRMED (code + data).
- Evidence: `ORDER BY effective_start_date DESC LIMIT 1` with no `effective_start_date <= period_end` (`handlers.go:535`). `salary_structures` has PK and `idx_salary_struct_ext` only: no CHECK (`base_salary > 0`), no non-overlap constraint, `effective_end_date` ignored. 10 employees have two open rows:
```sql
select employee_external_id, array_agg(base_salary order by effective_start_date), array_agg(effective_start_date order by effective_start_date)
from salary_structures group by 1 having count(*)>1;
-- EMP-001: {11500000,12000000} {2022-03-06,2026-01-01}   EMP-002: {16500000,9500000} {2021-05-11,2026-01-01}
```
  Recalculating the 2025 periods (still allowed while status is `calculated/reviewed/approved`) would use the 2026 salary. EMP-002..004 salaries drop by about 40-60% in 2026, which looks like a data error.
- Fix:
```sql
ALTER TABLE salary_structures ADD CHECK (base_salary > 0), ADD CHECK (effective_end_date IS NULL OR effective_end_date >= effective_start_date);
CREATE EXTENSION IF NOT EXISTS btree_gist;
ALTER TABLE salary_structures ADD EXCLUDE USING gist (
  company_id WITH =, employee_external_id WITH =, daterange(effective_start_date, effective_end_date, '[]') WITH &&);
```
  (clean the 10 overlaps first) and query `WHERE effective_start_date <= $period_end AND (effective_end_date IS NULL OR effective_end_date >= $period_end)`.
- Test: two salary rows with a boundary at month start; assert each period picks its own, and overlapping insert fails.

### DB-11 Money rows have no uniqueness or arithmetic constraints
- Severity: HIGH. Class: CONFIRMED (schema); data currently clean.
- Evidence: `\d payroll_items` shows no CHECK and no unique other than PK; `payslips` has only PK (no unique on `payroll_item_id`). Data checks are clean today: duplicate (run, snapshot) = 0; payslips orphan/missing = 0/0; gross = sum(components) holds for all 1,680 rows; net = gross - deductions + reimbursement holds for all rows. The DB does not enforce any of it. Money columns are all `bigint` (no float/real/money columns exist), good.
- Fix:
```sql
ALTER TABLE payroll_items
  ADD CONSTRAINT uq_payroll_items_run_snapshot UNIQUE (run_id, employee_snapshot_id),
  ADD CONSTRAINT ck_items_nonneg CHECK (base_salary>=0 AND fixed_allowances>=0 AND variable_allowances>=0 AND overtime_amount>=0
     AND bonus_amount>=0 AND kpi_bonus_amount>=0 AND bpjs_employee>=0 AND bpjs_employer>=0 AND pph21_amount>=0
     AND loan_deduction>=0 AND unpaid_leave_deduction>=0 AND other_deductions>=0 AND non_taxable_reimbursement>=0),
  ADD CONSTRAINT ck_items_gross CHECK (gross_income = base_salary+fixed_allowances+variable_allowances+overtime_amount+bonus_amount+kpi_bonus_amount),
  ADD CONSTRAINT ck_items_net CHECK (net_income = gross_income-bpjs_employee-pph21_amount-loan_deduction-unpaid_leave_deduction-other_deductions+non_taxable_reimbursement);
CREATE UNIQUE INDEX uq_payslips_item ON payslips(payroll_item_id);
CREATE UNIQUE INDEX uq_payroll_runs_period ON payroll_runs(period_id);   -- one run per period (0 duplicates today)
```
  `ck_items_net` is compatible with all current rows but will reject the DB-02 negative nets only if `net_income >= 0` is added after DB-02 is resolved.
- Test: invariants test file: constraint violations raise; reconcile queries return 0 rows.

---

## MEDIUM

### DB-12 Audit write is outside the business transaction
- Severity: MEDIUM. Class: CONFIRMED.
- Evidence: `RecordAuditLog(db *sql.DB, ...)` (`middleware.go:69`) takes `*sql.DB`, not `*sql.Tx`, and discards the error. In `HandleCalculatePayroll` it is called after `tx.Commit()` (`handlers.go:691`). A crash between commit and audit insert leaves a payroll run with no audit row; an audit failure is invisible.
- Fix: variant `RecordAuditTx(tx *sql.Tx, ...)` called before `Commit`, returning the error.
- Test: force the audit insert to fail; assert the business write rolls back.

### DB-13 Lock state is not enforced and timestamps lack a zone
- Severity: MEDIUM. Class: CONFIRMED.
- Evidence: `select status, count(*), count(locked_at) from payroll_periods group by 1` gives `paid | 24 | 0`: all 24 paid periods have no `locked_at`/`locked_by`. `reviewed_at`, `approved_at` (periods) and `leave_requests.decided_at`, `employee_requests.decided_at` are `timestamp without time zone` while the rest of the schema is `timestamptz`. No CHECK ties `status` to the timestamps.
- Fix: `ALTER COLUMN ... TYPE timestamptz USING x AT TIME ZONE 'Asia/Jakarta'`; `CHECK (status NOT IN ('locked','paid') OR locked_at IS NOT NULL)` after back-filling the seed rows.
- Test: invariant query `status IN ('locked','paid') AND locked_at IS NULL` returns 0.

### DB-14 Foreign keys without a covering index
- Severity: MEDIUM. Class: CONFIRMED (`pg_constraint` vs `pg_index`, first key column only, so composite indexes that start with the FK column count as covered).
- Hot or growing ones first; the full list has 85 rows. The first three show Seq Scans in EXPLAIN (`payroll_runs` seq scan filtered by `period_id`; `payslips` seq scan joined on `payroll_item_id`).

| Table.column | References | On delete | Priority |
|---|---|---|---|
| payroll_runs.period_id | payroll_periods | CASCADE | High (every report, cascade delete scans) |
| payslips.payroll_item_id | payroll_items | CASCADE | High (portal payslips, cascade) |
| users.role_id | roles | NO ACTION | High (auth/RBAC) |
| notifications.user_id | users | CASCADE | High (per-request list) |
| leave_requests.leave_type_id | leave_types | NO ACTION | Medium |
| leave_balance_ledgers.leave_type_id | leave_types | CASCADE | Medium |
| variable_inputs.pay_component_id | pay_components | NO ACTION | Medium |
| loan_installments.payroll_period_id | payroll_periods | NO ACTION | Medium |
| loan_schedules.deduction_period_id, employee_request_id | payroll_periods, employee_requests | NO ACTION, CASCADE | Low (legacy) |
| kpi_assignments.template_id | kpi_templates | NO ACTION | Medium |
| kpi_template_items.template_id | kpi_templates | CASCADE | Medium |
| workflow_steps.instance_id, approver_user_id | workflow_instances, users | CASCADE, NO ACTION | Medium |
| workflow_instances.definition_id | workflow_definitions | NO ACTION | Low |
| bonus_runs.period_id | payroll_periods | RESTRICT | Medium |
| interviews.application_id, interviewer_user_id | applications, users | RESTRICT, NO ACTION | Low |
| applications.candidate_id (via candidate_id), job_postings.requisition_id | candidates, requisitions | RESTRICT | Low |
| payroll_periods.approved_by/reviewed_by/locked_by | users | NO ACTION | Low |
| *.company_id on salary_structures, holidays, kpi_templates/cycles/grade_scales, leave_types, announcements, workflow_definitions, offboarding_task_templates, requisitions, job_postings, interviews, recruitment_approvals, candidate_documents, leave_attachments, payroll_adjustments, application_events | companies | CASCADE | Low (single tenant today; needed for cascade/multi-tenant) |
| *.created_by / decided_by / updated_by / done_by / uploaded_by / cancelled_by (about 35 columns) | users | NO ACTION | Low (only matters if users are ever deleted) |

- Fix (top tier): 
```sql
CREATE INDEX CONCURRENTLY idx_payroll_runs_period ON payroll_runs(period_id);   -- or the UNIQUE index in DB-11
CREATE UNIQUE INDEX CONCURRENTLY uq_payslips_item ON payslips(payroll_item_id);
CREATE INDEX CONCURRENTLY idx_users_role ON users(role_id);
CREATE INDEX CONCURRENTLY idx_notifications_user ON notifications(user_id, created_at DESC);
CREATE INDEX CONCURRENTLY idx_leave_requests_type ON leave_requests(leave_type_id);
CREATE INDEX CONCURRENTLY idx_leave_ledger_type ON leave_balance_ledgers(leave_type_id);
```
- Test: `pg_constraint`-vs-`pg_index` query in CI returns no FK without index for the High/Medium rows.

### DB-15 `::text` casts on indexed uuid columns
- Severity: MEDIUM. Class: CONFIRMED (code).
- Evidence: `handlers_kpi_final.go:80` `WHERE cycle_id::text = $1`; `:103` `WHERE assignment_id::text = $1`; `handlers_roles_crud.go:28` `WHERE role_id::text = $1`; `handlers_loans.go:62-68` `l.product_id::text = $n`. A cast on the column prevents use of `kpi_assignments(cycle_id)` / `role_permissions(role_id)` indexes.
- Fix: bind as uuid: `WHERE cycle_id = $1::uuid` (and validate the id as a UUID in Go).
- Test: EXPLAIN-based test or code-level lint forbidding `\w+::text = \$`.

### DB-16 Unbounded list, report and export queries
- Severity: MEDIUM. Class: CONFIRMED (code: SQL has no LIMIT); impact grows with data.
- Evidence (script listing `.Query(` strings without LIMIT): `handlers.go:713` payroll items for a period, `:764` bank-transfer export, `:864` portal payslips (all history for one employee), `handlers_reports.go:46,151`, `handlers_tax_bupot.go:40` (annual BUPOT: all items for the year), `handlers_payroll_inputs.go:61,211`, `handlers_bonus.go:74`, `handlers_compensation.go:158`, `handlers_rbac.go:157` (all users), `handlers_org.go:43,209`, `handlers_attendance.go:162` (one month, bounded by dates). Positive: `people`, audit, loans (LIMIT 200), notifications are paged.
- Impact: today at most 70 employees x 12 periods; at 5,000 employees a BUPOT or bank export loads 60,000 rows into Go memory and into one JSON/XLSX response.
- Fix: keyset pagination for lists; stream exports with `rows.Next()` straight to the writer; cap `limit`. Add `LIMIT`/pagination to `handlers.go:864` first (grows forever per employee).
- Test: request with 10,000-row fixture stays under a memory cap; response page size is bounded.

### DB-17 Per-row query loops outside payroll
- Severity: MEDIUM. Class: CONFIRMED (code).
- Evidence: `handlers_kpi_final.go:100-130` runs `kpi_scores` plus `disciplinary_cases` per assignment inside the finalize tx (2 queries x N); `handlers_loan_book.go:200` `pullLoanInstallments` calls `loadLoanBook(tx, id)` per active loan then a DELETE/INSERT on `variable_inputs`; `handlers_leave_adv.go:125` accrual runs one INSERT per employee (`tx.Exec` in a loop) after reading all employees; `handlers_leave_adv.go:104` reads the cursor with `defer rows.Close()` while opening the tx.
- Fix: batch with `INSERT ... SELECT` (accrual becomes one statement), one grouped query for KPI scores/disciplinary cases keyed by employee.
- Test: query-count assertion for finalize of a 70-assignment cycle.

### DB-18 `loanSelect` correlated subqueries
- Severity: MEDIUM. Class: POTENTIAL (21 loans, planner seq-scans tiny tables; only shape is evidenced).
- Evidence: `handlers_loans.go:34-49`: 4 subselects on `loan_installments`, 3 on `loan_ledger`, 2 name lookups (`users`, `employee_snapshots`) per row. EXPLAIN shows SubPlans 1-4 per loan row; `loans` ordered by `created_at` without an index (`idx_loans_employee` is `(company_id, employee_external_id, status)`).
```
Limit -> Sort(l.created_at DESC) -> Seq Scan on loans l (company_id=...)
  SubPlan 2..4 -> Seq Scan on loan_installments / loan_ledger (loan_id = l.id)
```
  Up to 200 rows x 9 subplans = about 1,800 index probes per page at scale.
- Fix: pre-aggregate with `LEFT JOIN LATERAL` or two `GROUP BY loan_id` CTEs; `CREATE INDEX idx_loans_company_created ON loans(company_id, created_at DESC);` and `loan_ledger(loan_id, kind, component) INCLUDE (amount)`.
- Test: EXPLAIN (ANALYZE) on a 5,000-loan synthetic set, budget < 50 ms.

### DB-19 Audit log list
- Severity: MEDIUM. Class: POTENTIAL (1,835 rows today).
- Evidence: `handlers_audit.go:25-47` `ILIKE '%term%'` on `u.name`, `entity_id`, `entity_type` (cannot use btree); `COUNT(*)` of the filtered join plus `OFFSET` paging; `SELECT DISTINCT action` each request; filter joins `users` so rows with `user_id IS NULL` (nullable column) never appear (0 such rows today; `handlers_approvals.go:497` uses LEFT JOIN, so the two views disagree). EXPLAIN: Nested Loop users -> Bitmap Heap Scan audit_logs by `idx_audit_user` then Sort on `created_at`.
- Fix: `pg_trgm` GIN index on `entity_id`; keyset pagination on `(created_at, id)`; `company_id` column on `audit_logs` instead of joining through users; LEFT JOIN.
- Test: audit row with NULL user is visible in the list.

### DB-20 Time zone depends on server configuration
- Severity: MEDIUM. Class: POTENTIAL.
- Evidence: `show timezone` = Asia/Jakarta, source `configuration file`; no `ALTER DATABASE/ROLE ... SET timezone` in any migration (other databases `villatoba_*` have it, `payroll_db` does not). `docker-compose.yml` uses `postgres:16-alpine` (UTC default). `handlers_contracts.go:17` `today()` builds a date from `time.Now()` in the process zone then labels it UTC; 24 uses of `CURRENT_DATE` in handlers; `attendance` uses `localDate`. Business date `date` columns are fine, timestamps are timestamptz.
- Impact: between 00:00 and 07:00 WIB in a UTC container, "today" is yesterday: wrong attendance day, loan due month, contract expiry.
- Fix: `ALTER DATABASE payroll_db SET timezone='Asia/Jakarta';` in a migration; one Go clock helper using `time.LoadLocation("Asia/Jakarta")`; replace `CURRENT_DATE` with a bound parameter.
- Test: freeze time at 2026-01-31 18:00 UTC (= 01:00 WIB Feb 1) and assert the business date.

### DB-21 `employee_external_id` is a soft key
- Severity: MEDIUM. Class: ARCHITECTURAL RISK (no orphans today: salary_structures, attendance_records, loans, users all 0 orphan rows against the pool snapshot).
- Evidence: `employee_external_id` appears in about 25 tables with no FK; the "employee" master is `employee_snapshots WHERE period_id IS NULL`, a pool row mixed with per-period history rows in the same table (1,680 of 1,754). `users.employee_external_id` has `UNIQUE` globally (`users_employee_external_id_key`) plus a duplicate non-unique index `idx_users_employee_ext`. Portal queries (e.g. `handlers.go:864`) filter by ext id without `company_id`.
- Impact: deleting/renaming a pool row orphans salary, loans, ledger; a second company reusing "EMP-001" cannot have a user.
- Fix (long term): `employees(id, company_id, external_id UNIQUE(company_id, external_id))` and FKs from dependants; short term: `UNIQUE (company_id, employee_external_id)` on users and `DROP INDEX idx_users_employee_ext` (duplicate).
- Test: orphan-detection invariant queries per table.

### DB-22 Seed migration 002 is not re-runnable
- Severity: MEDIUM. Class: CONFIRMED by static reading (not executed: it would write).
- Evidence: `002_seed_data.sql:45,68,115,131` insert `pph21_brackets` and `ter_rates` without `ON CONFLICT`, and `ter_rates` has no unique key beyond the random PK (only `idx_ter_lookup`, non-unique). `start.sh` re-applies 001+002 on every launch (`start.sh:30-31`). Current live `ter_rates` has 66 rows with 0 duplicate (category,min,max) groups, so the live DB was seeded once. A second start would duplicate the tax tables, and TER lookups pick whichever duplicate sorts first.
- Fix: `CREATE UNIQUE INDEX uq_ter_rates ON ter_rates(category, min_gross, effective_start)`; `UNIQUE(layer, effective_start)` on `pph21_brackets`; add `ON CONFLICT DO NOTHING`; stop `start.sh` re-seeding.
- Test: run migrations twice on a scratch DB; row counts unchanged.

---

## LOW

### DB-23 Status/type columns without CHECK
`pay_components.type`, `loan_schedules.status`, `workflow_instances.status`, `workflow_steps.status`, `employee_requests.type`, `document_templates.kind`, `recruitment_approvals.kind` (query over `information_schema` vs `pg_constraint`; status of payroll periods, loans, leave and ledger kinds are checked). Fix: `ALTER TABLE ... ADD CONSTRAINT ... CHECK (col IN (...)) NOT VALID; VALIDATE`. Test: invalid value insert raises.

### DB-24 Negative leave balances
`select ... group by employee_external_id, leave_type_id having sum(amount)<0` returns 70 rows, all type SICK at -1.00. Ledger design has no floor; whether negative sick balance is allowed is a business rule (ambiguity, not asserted as a bug). Fix if disallowed: balance check under `FOR UPDATE` in the deduct path. Test: deduction beyond balance fails.

### DB-25 Dashboard divide by zero
`handlers_analytics.go:~430` `float64(totalLeft) / float64(totalEmployees) * 100`; with 0 employees this yields NaN/Inf and `json.Marshal` fails. POTENTIAL (not triggered; 74 employees). Fix: guard `totalEmployees == 0`. Test: empty-company dashboard returns 200.

### DB-26 Aggregates recomputed per request
`handlers_analytics.go:340-420` (attendance generate_series x COUNT FILTER, age distribution loading one row per employee, 6-month turnover with 2 correlated subselects per month). Fine at 74 employees; the age query transfers one row per employee. Fix: compute age buckets in SQL (`width_bucket`); materialize monthly aggregates only after correctness is settled and with invalidation rules. Test: dashboard stays under budget with 5,000-employee fixture.

### DB-27 Legacy structure and mixed soft-delete vocabulary
`loan_schedules` (0 rows) still exists beside `loan_installments`/`loan_ledger` (FKs from payroll_periods and employee_requests keep it alive); deactivation uses `is_active`, `cancelled_at`, `revoked_at`, `closed_at` and `status` in different tables, making a generic "active" filter impossible. Fix: drop `loan_schedules` after a final check; document the convention in CLAUDE.md. Test: none.

---

## Constraints to add (consolidated)

| Table | Constraint | Why | Finding |
|---|---|---|---|
| audit_logs | append-only triggers incl. TRUNCATE | tamper resistance | DB-03 |
| payroll_runs | UNIQUE(period_id); FK to RESTRICT | one run per period; no cascade erase | DB-04/11 |
| payroll_items | UNIQUE(run_id, employee_snapshot_id); non-negative CHECKs; gross and net equations | reconciliation | DB-11 |
| payslips | UNIQUE(payroll_item_id) | one slip per item | DB-11 |
| employee_snapshots | UNIQUE(company_id, employee_external_id, period_id) WHERE period_id IS NOT NULL | duplicate snapshots | DB-05 |
| salary_structures | CHECK(base_salary>0), CHECK end>=start, EXCLUDE overlap | single salary per date | DB-10 |
| payroll_periods | CHECK(locked/paid -> locked_at NOT NULL) | lock evidence | DB-13 |
| ter_rates, pph21_brackets | UNIQUE keys | idempotent seed | DB-22 |
| users | UNIQUE(company_id, employee_external_id) | tenant safety | DB-21 |
| 7 status/type columns | CHECK(IN ...) | enum integrity | DB-23 |
| payroll_items/payroll_runs/payslips | trigger forbidding change when period locked/paid | history immutability | DB-04 |

## Data sanity results (read-only SQL)

| Check | Result |
|---|---|
| payroll_runs total_* vs SUM(payroll_items) | 24/24 mismatch (totals 0) -> DB-01 |
| Duplicate runs per period | 0 |
| Periods without a run | 0 |
| Duplicate items per (run, snapshot) / per (run, employee) | 0 / 0 |
| Duplicate per-period snapshots | 0 (index 040 absent -> DB-05) |
| Items pointing at pool snapshot / snapshot period != run period | 0 / 0 |
| Payslips without item / items without payslip | 0 / 0 |
| gross = sum of components; net = gross - deductions + reimb | 0 violations / 0 violations |
| Negative net_income | 94 (all December) -> DB-02 |
| Employees (pool) without salary_structures | 0; with 2 open salary rows: 10 -> DB-10 |
| Orphans: salary_structures, attendance, loans vs pool snapshot; users vs snapshot | 0 / 0 / 0 / 0 |
| Loan principal vs sum(non-cancelled installments) for active/paid_off loans | 0 mismatches |
| Active/paid_off loans without a disbursement ledger row | 0 |
| Deducted installments without any ledger payment | 0 |
| Ledger principal payments exceeding loan principal | 0 |
| Audit rows with NULL user / orphan user | 0 / 0 |
| Periods locked/paid with locked_at NULL | 24 of 24 -> DB-13 |
| Negative leave balances | 70 (SICK) -> DB-24 |
| Duplicate ter_rates (category, min, max) | 0 |

## EXPLAIN evidence summary (no ANALYZE)

1. Salary lookup (`handlers.go:535`): `Seq Scan on salary_structures` + Sort; `idx_salary_struct_ext` is on `(employee_external_id)` only, planner ignores it at 84 rows. Per-employee per run (DB-07, DB-10).
2. `loanSelect`: `Seq Scan on loans`, SubPlans 2-4 seq-scan `loan_installments`/`loan_ledger` per row (DB-18).
3. Audit list: `idx_users_company` -> per-user Bitmap Scan on `idx_audit_user` -> Sort; ILIKE as Filter, no index use for the pattern (DB-19).
4. Period items report: `Seq Scan on payroll_runs r (period_id = ...)` then `idx_payroll_items_run` (DB-14: no index on `payroll_runs.period_id`).
5. Portal payslips: `Seq Scan on payslips` hash-joined on `payroll_item_id` (DB-14).
6. Snapshot NOT EXISTS: `Seq Scan on employee_snapshots x` filtered by `company_id AND period_id`, since `idx_emp_snap_ext_period` leads with `employee_external_id` (DB-05; add the unique index above, which also serves this probe).

## What is solid

- All money columns are `bigint` or `integer`; there are no `real`/`double`/`money` columns in `public`. Rates are `numeric(6,4)`.
- `loan_ledger`, `kpi_results` and `document_template_versions` have BEFORE UPDATE/DELETE and BEFORE TRUNCATE triggers; `loan_ledger` also has `amount > 0`, kind/component CHECKs, and three partial unique indexes for idempotency and one-payment-per-period.
- `payroll_periods` has `UNIQUE(company_id, year, month)` and a status CHECK; period transitions use `FOR UPDATE` and state-checked transitions (`handlers_period_flow.go`).
- Calculation itself is one transaction (`tx.Begin`, period `FOR UPDATE`, run replace, items, payslips, totals, status) and idempotent per period (no duplicate runs in data).
- Loans: `loan_installments UNIQUE(loan_id, seq)`, split CHECK `amount = principal + interest`, and live data reconciles (installments vs principal, disbursement rows, no overpayment).
- Idempotency keys exist elsewhere (`uq_variable_inputs_source_ref`, `uq_leave_attachment_once`, `uq_comp_open`); attendance has `UNIQUE(company_id, employee_external_id, work_date)`; every table has a primary key.
- List endpoints for people, audit, notifications and loans are paginated or capped (`LIMIT 200`); search terms escape LIKE wildcards (`people.EscapeLike`).
- Migrations are numbered contiguously 001..050 with no duplicate numbers, and 43 of 50 use `IF NOT EXISTS`; constraint changes use `DROP ... IF EXISTS` then re-add.


---

# Lampiran C — Keamanan dan operasional

# Security and Production-Readiness Audit: Sistem Payroll / HRIS

Scope: `/home/rivael/Documents/Free/Next/Payroll/SIstem-payroll` (Go + chi backend, Next.js 14 frontend).
Method: read-only code review, SELECT-only psql, harmless GET/login probes against `localhost:8080` and `:3000`. No source or data was modified. No secret values appear below (they are redacted).
Classes: CONFIRMED = exact code read or reproduced. POTENTIAL = plausible, depends on deployment or an unverified assumption. ARCHITECTURAL RISK = design weakness with no single bug.

Limits of this audit: the database holds only one company, so cross-company findings (SEC-02, SEC-03, SEC-15) are CONFIRMED by code reading but were not reproduced live. Write endpoints were not exercised (read-only constraint).

## Summary

| Severity | Security (SEC) | Operations (OPS) |
|---|---|---|
| CRITICAL | 2 | 0 |
| HIGH | 4 | 3 |
| MEDIUM | 9 | 7 |
| LOW | 2 (plus SEC-18, informational) | 3 |

Findings are ordered by severity within each series.

---

## Route classification

Global middleware: RequestID, RealIP, Logger, Recoverer, CORS. There is no rate limiter, body-size limiter or security-header middleware.

`/api/admin/*` and `/api/portal/*` sit inside the `AuthMiddleware` + `LoadPrincipal` group. `LoadPrincipal` re-reads role, permissions and active flag from the DB on every request, so role changes and deactivation take effect at once.

| Route | Method | Guard |
|---|---|---|
| `/health` | GET | public |
| `/api/auth/login` | POST | public (no rate limit) |
| `/api/auth/me`, `/api/account/password`, `/api/notifications*`, `/api/company`, `/api/menus` | GET/POST | auth-only (self-scoped, acceptable) |
| `/api/requests/{kind}/{id}` and `/leave/{id}/attachment` | GET | auth-only; scoping done in handler (`scopedRequests`) |
| `/api/admin/custom-fields`, `/custom-values/{entity}/{id}` (GET, PUT) | GET/PUT | auth-only in router; handler checks `e.View` / `e.Manage` (verified: employee gets 403) |
| `/api/admin/kpi/assignments/{id}` (GET) and `/self`, `/review` (PUT) | GET/PUT | auth-only in router; `kpiAccessFor` checks relation/permission in handler. Also mounted under `/api/portal` |
| `/api/approvals` (list, decide) | GET/POST | `approvals.decide_all`, `approvals.team` or `approvals.money`; relation check in handler |
| `/api/portal/*` (payslips, leave, kpi, interviews, attendance, requests, loans) | all | auth-only by design; data is scoped by claims `EmployeeExternalID` and `CompanyID`. The payslip PDF is an exception, see SEC-15 |
| `/api/admin/employees`, `/people*`, `/profile` | GET/PUT/POST | `employees.view` / `employees.manage` (sensitive fields need `employees.sensitive`) |
| `/api/admin/organization*`, `departments`, `offices` | GET/POST/PUT | `organization.view` / `organization.manage` |
| `/api/admin/payroll/periods*` | GET | `payroll.view` |
| `/api/admin/payroll/periods` (create), `/calculate` | POST | `payroll.manage` |
| `/api/admin/payroll/periods/{id}/adjustments`, `/inputs`, `/sync-inputs` | POST/DELETE | `payroll.inputs` |
| `/api/admin/payroll/periods/{id}/review`, `/lock`, `/approve`, `/return`, `/paid` | POST | `payroll.review`, `payroll.lock`, `payroll.approve`, `payroll.pay` |
| `/api/admin/payroll/periods/{id}/export-bank`, `/export-journal` | GET | `payroll.export` (cross-company flaw, SEC-02) |
| `/api/admin/payroll/simulate` | POST | `payroll.simulate` |
| `/api/admin/loans*`, `/loan-products*` | all | `loans.view`, `loans.manage`, `loans.approve` (approve, reject, payoff, payments, postpone), `loans.waive` (waive-penalty, write-off) |
| `/api/admin/bonus-runs*` | all | `bonus.view` / `bonus.manage` |
| `/api/admin/components`, `/people/{ext}/compensation*` | all | `compensation.view` / `compensation.manage` |
| `/api/admin/tax/*`, `/bpjs*` | GET | `tax.view`/`tax.export`, `bpjs.view`/`bpjs.export` |
| `/api/admin/reports/*` | GET/POST/DELETE | `reports.view` / `reports.export` |
| `/api/admin/audit-logs` | GET | `audit.view` |
| `/api/admin/roles*`, `/menus` (PUT), `/users*`, `/users/{id}/reset-password` | all | `roles.manage`, `users.manage` |
| `/api/admin/companies` (GET), `/companies/switch` | GET/POST | `admin.access` only (SEC-03) |
| `/api/admin/companies` (POST) | POST | `roles.manage` |
| `/api/admin/settings`, `/company`, `/leave-types` | all | `settings.view` / `settings.manage` |
| `/api/admin/recruitment/*` | all | `recruitment.view`/`manage`; `settings.manage` for stages, workflows and rules |
| `/api/admin/leave/*` | all | `leave.manage` |
| `/api/admin/attendance/*`, `/shifts*` | all | `attendance.view` / `attendance.manage` |
| `/api/admin/discipline*`, `/offboardings*`, `/contracts*`, `/movements*` | all | `ir.*`, `offboarding.*`, `contracts.*` |
| `/api/admin/templates*` | all | `templates.view` / `templates.manage` |
| `/api/admin/sync/upload`, `/confirm` | POST | `employees.sync` |

Result: no data route is auth-only without a handler-level permission or ownership check. There is no `RequireRole` use (the function exists in `middleware.go` but is unused). The gaps are scoping (company_id) and maker-checker, not missing gates.

### Role-probe evidence (live, read-only)

| Path | admin | hr | finance | supervisor | employee |
|---|---|---|---|---|---|
| `/api/admin/roles`, `/users`, `/audit-logs` | 200 | 403 | 403 | 403 | 403 |
| `/api/admin/payroll/periods`, `/settings`, `/loans`, `/people`, `/dashboard/metrics`, `/custom-fields` | 200 | 200 | 200 | 403 | 403 |
| `/api/admin/companies` | 200 | 200 | 200 | 403 | 403 |
| `/api/admin/payroll/periods/{id}/export-bank` and `/items` | 200 | 200 | 200 | 403 | 403 |
| `/api/portal/payslips` | 200 | 200 | 200 | 200 | 200 |
| no token to `/api/admin/roles` | 401 | | | | |

---

## Security findings

### SEC-01. Seeded accounts carry the bcrypt hash of the well-known password `password`, including Super Admin
Severity: CRITICAL. Class: CONFIRMED.
Location: `backend/migrations/002_seed_data.sql:24-29`. Also `start.sh:36-37`, `Makefile:15-18`, `docker-compose.yml:15` (migrations mounted into `docker-entrypoint-initdb.d`), `README.md:33`.
Evidence:
- All 6 seeded users share one bcrypt hash (`select count(distinct password_hash)` returned 1 for 6 users).
- A local bcrypt compare of that hash gave `password` = true and `password123` = false.
- `HandleLogin` (`handlers.go:94`) accepts the real hash, so `admin@payroll.com` / `password` works even with `DEMO_PASSWORD_LOGIN` off.
- The README says the demo password is "accepted only while `DEMO_PASSWORD_LOGIN=true`", which is false.
- The `commonPasswords` list rejects `password` and `password123` on change. Nothing forces a change of the seeded accounts.
Scenario: anyone who deploys with `docker compose up` or `psql -f 002_seed_data.sql` gets a Super Admin whose password is the most-guessed string, and the README tells the operator the account is locked down.
Impact: full takeover, including payroll, roles, bank exports and PII.
Fix:
- Move demo users out of the schema seed into `seeds/` (demo only).
- In production seeding, create the first admin from env (`ADMIN_EMAIL`, a one-time random password printed once) with a `must_change_password` flag.
- Correct the README.
Test: a migration test that fails if any `users.password_hash` verifies against a short common-password list. Boot-time check: with `APP_ENV=production`, refuse to start if any active user verifies against `password` or `password123`.

### SEC-02. Cross-company IDOR on payroll period items, bank export and journal export (decrypts bank account numbers)
Severity: CRITICAL (data exposure, multi-company). Class: CONFIRMED by code. Not reproduced live (single company in DB).
Location:
- `handlers.go:713-720` (`HandleGetPeriodItems`: `WHERE pr.period_id = $1`)
- `handlers.go:760-770` (`HandleExportBankCSV`: `WHERE pr.period_id = $1`, then `security.Decrypt(bank_account_no)` at 786)
- `handlers.go:826-833` (`HandleExportJournalCSV`)
- `handlers.go:459` (employee list inside the calculate flow; this one is guarded earlier by the scoped fetch at 408)
Evidence: other period handlers include `AND company_id = $2` (`HandleCalculatePayroll` 408, `runPeriodTransition` 38, `HandleGetPeriodItem` 1285). These three take the `{id}` from the URL and never compare the period's company to `claims.CompanyID`. A `grep` of queries with `id = $` and no `company_id` found these among about 90 candidates. The rest are mostly preceded by a scoped lock read, which I spot-checked for loans, KPI and people updates.
Scenario: a user with `payroll.view` or `payroll.export` in company A requests `/api/admin/payroll/periods/<period uuid of B>/export-bank` and receives B's names, banks, plaintext account numbers and net pay. A UUID must be known or leaked, so this is not guessable. It combines with SEC-03, where the same user can simply switch company.
Impact: disclosure of salaries and bank accounts across tenants. The bank CSV is also the file used to pay out salaries.
Fix: add `JOIN payroll_periods pp ... AND pp.company_id = $n` to all three (reuse the pattern at `handlers.go:1285`). Make a shared `periodForCompany(id, companyID)` helper and call it first in every period handler.
Test: with two companies, company A's token gets 404 for company B's `items`, `export-bank` and `export-journal`. Put it in an invariants file next to `payroll_flow_authz_test.go`. No such test exists today.

### SEC-03. Any `admin.access` holder can mint a token for any company; roles are global
Severity: HIGH (CRITICAL if tenants are meant to be isolated). Class: CONFIRMED by code; business intent unknown.
Location: `router.go` (`/companies`, `/companies/switch` gated only by `AdminAccess`), `handlers_company.go:113-139` (`HandleListCompanies` lists all companies), `handlers_company.go:142-176` (`HandleSwitchCompany`). `roles` and `role_permissions` have no `company_id` (schema query).
Evidence: `HandleSwitchCompany` checks only that the target company exists, then calls `auth.GenerateToken(c.UserID, in.CompanyID, ...)`. `admin.access` is held by HR Payroll, Finance, Approver and Auditor (`rbac.go:136-140`), not only Super Admin. The role and permissions carry over, because they are looked up by user id, not by company.
Scenario: an HR user switches to a sibling tenant and has HR rights there (employees, payroll, exports).
Impact: complete cross-company access. A company-scoped permission model does not exist: there is no per-company membership table.
Fix: a `user_companies` membership table. `switch` must verify membership and, preferably, per-company roles. Restrict list/create/switch to a dedicated permission (for example `companies.switch`). If the app is deliberately single-tenant, remove the switch and create-company routes.
Test: a user without membership gets 403 on switch. A switched token cannot read the original company's data.

### SEC-04. Hard-coded fallback secrets; only the JWT is enforced in production, and only when `APP_ENV=production`
Severity: HIGH. Class: CONFIRMED.
Location: `auth/jwt.go:12` (literal signing key in source, redacted here), `security/crypto.go:18-23` (fallback 32-byte AES key `1234…` pattern), `cmd/api/main.go:31-38`.
Evidence:
- If `JWT_SECRET` is unset and `APP_ENV` is not `production`, the server logs a warning and uses the source-code key.
- `DATA_ENCRYPTION_KEY` has no production guard at all: a missing or wrong-length value silently falls back to the repo key. `security.Hash` (NIK lookup hash) also uses that key.
- `docker-compose.yml` sets neither `APP_ENV`, `JWT_SECRET` nor `DATA_ENCRYPTION_KEY`, so the shipped compose deployment runs on public keys.
- `LoadPrincipal` reloads role from the DB by `user_id`, but a forger who knows a user UUID can sign a token for it. The seeded Super Admin UUID is in a public migration.
Scenario: compose deployment, forge an HS256 token for the seeded admin UUID, full admin. All "encrypted" NIK/KK/bank data is decryptable with the repo key.
Impact: auth bypass and PII decryption.
Fix: fail fast at startup when `JWT_SECRET` (>= 32 chars) or `DATA_ENCRYPTION_KEY` is missing, regardless of `APP_ENV`. Provide an explicit `ALLOW_INSECURE_DEV_KEYS=true` for local use. Add a key-id prefix to ciphertext to allow rotation. Remove the literal from source.
Test: `main` boot test that exits non-zero without the keys. A unit test that no default key is compiled into non-test builds.

### SEC-05. No login throttling or lockout; client IP is spoofable
Severity: HIGH. Class: CONFIRMED.
Location: `handlers.go:61-129`, `router.go:17` (`middleware.RealIP`).
Evidence:
- 10 consecutive failed logins to `/api/auth/login` all returned 401 and none returned 429.
- A repo-wide grep for rate-limit, lockout or `LOGIN_FAILED` finds only the password-change counter (`handlers_password.go:15`: 5 failures per 15 min, counted from `audit_logs`).
- Failed and successful logins are not written to the audit log.
- bcrypt cost is 10 (`jwt.go:27`).
- `RealIP` rewrites `RemoteAddr` from `X-Forwarded-For` / `X-Real-IP` for any client, so any future IP-based limiter, and the `ip_address` stored by `RecordAuditLog`, can be forged (SEC-14).
Scenario: online guessing against `admin@payroll.com` with no cost, made worse by SEC-01.
Impact: credential brute force and stuffing.
Fix: limit per normalized email plus IP (for example 5 failures per 15 min with exponential backoff). Audit `LOGIN_FAILED` and `LOGIN_OK`. Mount `RealIP` only behind a configured trusted proxy. Consider cost 12.
Test: the sixth bad attempt returns 429. A correct password after lockout is still refused until the window ends.

### SEC-06. Loan self-dealing: borrower is never compared with the acting user
Severity: HIGH. Class: CONFIRMED by code.
Location: `handlers_loan_actions.go:180` (approve only checks `requester == claims.UserID`), `:217-231` (reject), `:456+` (payoff/payments/postpone), `:533` (`HandleWaiveLoanPenalty`), `:555` (`HandleWriteOffLoan`). `grep` for `EmployeeExternalID` shows it is only used on the portal paths (`:100,111,116,124,157`).
Evidence: `loans.waive` is held by Finance, `loans.approve` by Finance and HR (`rbac.go:136-138`). Nothing stops a user from approving, waiving the penalty on, postponing or writing off a loan whose `employee_external_id` equals their own `claims.EmployeeExternalID`. The approve guard only blocks "the person who created the request".
Scenario: HR creates a loan for a Finance employee (creator is HR, not the borrower). That Finance employee approves it, waives the penalty and later writes it off.
Impact: insider loan fraud on money-changing actions (the new `loans.approve` / `loans.waive` permissions give no protection against it).
Fix: in `beginLoanAction`, load `employee_external_id` and reject when it equals the actor's `EmployeeExternalID` for approve, reject, payoff, payment, postpone, waive and write-off. Mirror `approval.Relation.IsSelf` used in `HandleDecideRequest` (`handlers_approvals.go:355-356`).
Test: a dataset of every `loans.*` mutation where actor is also the borrower returns 403 (the per-action matrix style used in `rbac_test.go`).

### SEC-07. Token in localStorage, 24h lifetime, no logout or revocation, no security headers
Severity: MEDIUM. Class: CONFIRMED (posture), the XSS vector itself is POTENTIAL.
Location: `frontend/src/lib/api.ts:15-38`, `auth/jwt.go:47` (24h), no `next.config.*`, no `src/middleware.*`; API responses carry no `Content-Security-Policy`, `X-Frame-Options`, `Strict-Transport-Security` or `Referrer-Policy` (probed: only `X-Powered-By: Next.js` on `/login`, nothing on the API).
Evidence: any XSS can read `payroll_token`. I found no `dangerouslySetInnerHTML` outside the standard shadcn `chart.tsx` (values from a static config). There is no server-side logout, so a stolen token is valid for 24h. Revocation works only for password change (`password_changed_at`), deactivation and role changes, which `LoadPrincipal` handles well. `X-Frame-Options` is missing, so clickjacking is possible.
Fix: set headers in `next.config` (CSP, frame-ancestors, nosniff, referrer policy, HSTS at the proxy). Prefer a httpOnly + SameSite cookie, or a short access token plus refresh token. Add a `token_version` (or `jti` deny list) so logout works.
Test: Playwright asserts the headers. An API test that a token is refused after logout.

### SEC-08. DEMO_PASSWORD_LOGIN is a global master password and defaults on in `start.sh`
Severity: MEDIUM. Class: CONFIRMED.
Location: `handlers.go:94` (login), `handlers_password.go:47` (change-password "current" check), `start.sh:20`, `cmd/api/main.go:40-43`, `frontend/.env.local` (`NEXT_PUBLIC_DEMO_LOGIN` set).
Evidence: with the flag on, `password123` is accepted for any account, including real ones created later, not only seeded demo users. The running local API has the flag on. The only guard is `APP_ENV=production`; a staging or compose deployment without that variable inherits the backdoor if the variable is exported. `NEXT_PUBLIC_DEMO_LOGIN` is baked into the frontend bundle at build time and renders the demo-account buttons.
Fix: restrict the bypass to the seeded demo user ids or emails. Make `start.sh` ask for opt-in. Refuse the flag unless a loopback `DATABASE_URL`. Add a visible banner.
Test: with the flag on, a non-demo user cannot log in with `password123`.

### SEC-09. Internal errors leak to clients
Severity: MEDIUM. Class: CONFIRMED (live).
Location: `handlers.go:288,337,466,725,772,876,1017,1195` (`writeError(w, 500, err.Error())`); `handlers.go` PDF error `"Gagal meng-generate PDF slip gaji: "+err.Error()`; `handlers_analytics.go:682`; `middleware.go:31` (JWT parse error echoed into JSON, unescaped string concatenation); `middleware.go:63` (role name echoed, unused function).
Evidence: `GET /api/admin/payroll/periods/not-a-uuid/items` returned `{"error":"pq: invalid input syntax for type uuid: \"not-a-uuid\" (22P02)"}` (HTTP 500). The same path on export-bank behaves the same. A malformed bearer token returns `token is malformed: token contains an invalid number of segments`. Also these auth errors are `Content-Type: text/plain` with a JSON body.
Impact: driver, table and library details in responses; the unescaped JWT error string can also break the JSON.
Fix: one `internalError(w, err)` that logs with request id and returns a generic Indonesian message. Validate UUID path params and return 400 or 404. Use `writeError` for auth failures.
Test: a fuzz test of UUID params asserts no body contains `pq:`.

### SEC-10. Audit log is mutable, swallow-on-failure, and sits outside the business transaction
Severity: MEDIUM. Class: CONFIRMED.
Location: `middleware.go:69-78` (`_, _ = db.Exec`), `migrations/001_initial_schema.sql:40` (the comment says "Immutable"); triggers list shows guards only for `loan_ledger`, `kpi_results` and template versions.
Evidence:
- `audit_logs` has no UPDATE/DELETE/TRUNCATE trigger. Anyone with DB write access, or a future bug, can rewrite history.
- The audit write happens after `tx.Commit()` (for example `handlers_rbac.go:303`, loan actions via `commitLoanAction`) and its error is ignored, so a money or permission change can commit with no audit row.
- `ip_address` stores `r.RemoteAddr`, which includes the port and is forgeable through `RealIP`.
- Login success and failure are not audited.
- Coverage is otherwise broad: roles, users, password reset, loans, payroll transitions, exports, sensitive views.
Fix: an `AFTER`-style trigger blocking UPDATE, DELETE and TRUNCATE on `audit_logs`. Pass the `*sql.Tx` into the audit writer for the critical actions. Log the failure loudly when an audit insert fails.
Test: an invariants test that UPDATE/DELETE/TRUNCATE on `audit_logs` raises. A test that a failing audit insert rolls back the role-permission change.

### SEC-11. Money-moving exports are unaudited and not state-gated
Severity: MEDIUM. Class: CONFIRMED.
Location: `handlers.go:760-815` (`HandleExportBankCSV`), `:826+` (`HandleExportJournalCSV`).
Evidence: neither handler calls `RecordAuditLog` (the other exports do: BPJS, tax, e-Bupot, 1721-A1). Neither checks `payroll_periods.status`, so a bank transfer file can be produced for a period that is only `calculated`, not approved or locked.
Impact: the file that actually moves salary money can be generated before approval, by anyone with `payroll.export`, with no trail.
Fix: require status in (`approved`, `locked`, `paid`) and write an `EXPORT_BANK_CSV` audit row with row count and total.
Test: export on a `calculated` period returns 409. An audit row exists after export.

### SEC-12. No maker-checker across payroll review, approve and pay
Severity: MEDIUM. Class: POTENTIAL (business-rule question).
Location: `handlers_period_flow.go:55-72,113,152`; `handlers_payroll_inputs.go:282-291`.
Evidence: transitions record `reviewed_by` / `approved_by` but never compare them with the previous actor or with who calculated. A Super Admin (all permissions) or a user holding both `payroll.review` and `payroll.approve` can run the whole chain alone. Default roles do separate duties (HR reviews and locks, Finance approves and pays), so this is only a problem for custom roles or Super Admin.
Fix: reject approve when `approved_by == reviewed_by`, and pay when `pay` actor equals the approver, unless an explicit "single approver" setting is on.
Test: same-user review then approve returns 403.

### SEC-13. Upload and body limits are inconsistent
Severity: MEDIUM. Class: CONFIRMED.
Location: `handlers.go:147` (`ParseMultipartForm(10<<20)` with no `MaxBytesReader` and `io.ReadAll(file)`), `handlers_templates.go:377` (same pattern), about 25 `json.NewDecoder(r.Body).Decode` calls without `MaxBytesReader` (for example `handlers_bonus.go:111`, `handlers_compensation.go:93`, `handlers_attendance.go:307`), `docx.go:16` (`zip.NewReader` with no decompressed-size cap), `ListenAndServe` without `ReadTimeout`.
Evidence: 10 MB is only the in-memory threshold; larger multipart bodies spill to temp files on disk, uncapped. JSON bodies of any size are decoded. Good: `decodeBody` caps at 1 MiB, the leave and candidate document paths cap at 5-8 MB with magic-byte checks (`candidate.ValidateDocument`), and files are stored as `bytea` in the DB, so there is no path traversal and no static serving of uploads. Downloads send `nosniff` and `attachment`.
Fix: global `http.MaxBytesReader` middleware (1 MiB default, route overrides), cap decompressed docx size and entry count, add server timeouts (OPS-03).
Test: a 50 MB upload returns 413. A zip-bomb docx is rejected.

### SEC-14. Audit IP is forgeable via `RealIP`; CORS is hard-coded to localhost
Severity: LOW. Class: CONFIRMED.
Location: `router.go:17,22-29`.
Evidence: `RealIP` trusts client headers unconditionally. CORS origins are four hard-coded localhost URLs and `AllowCredentials: true`, so a real domain needs a code change and a redeploy (the browser will block the production frontend). The deployment uses bearer tokens, so classic CSRF does not apply and the credentials flag is unneeded. `X-CSRF-Token` is listed as an allowed header but nothing checks it.
Fix: load origins from `CORS_ORIGINS`. Drop `AllowCredentials`. Use `RealIP` only behind a known proxy.

### SEC-15. Payslip PDF ownership is checked by employee id only, no company, and publication state is ignored
Severity: MEDIUM. Class: CONFIRMED by code.
Location: `handlers.go:922-957`.
Evidence: the query is `WHERE p.id = $1`. The owner test is `claims.EmployeeExternalID == empExtID` with no company comparison, and any holder of `payroll.export` passes (`isAdmin`) for any company. `employee_external_id` is only unique per company, so a user in company B whose ext id equals one in company A, plus a leaked payslip UUID, reads it. `published_at` is scanned (`publishedAt`) but never checked, so an employee can fetch a payslip that HR has not published yet if they know the id. Positive: payslips are referenced by UUID, and the existing test (`authorization_test.go`) covers an unknown id only.
Fix: add `AND es.company_id = claims.CompanyID`, and `AND p.published_at IS NOT NULL` for the owner path.
Test: two-company test, plus an unpublished-payslip test.

### SEC-16. PII at rest: bank and tax fields are plaintext in the current database
Severity: MEDIUM. Class: CONFIRMED for the current DB; POTENTIAL for new production data.
Evidence:
- `employee_snapshots.bank_account_no`: 1754 of 1754 rows are plain digits (psql). `npwp` is stored formatted and readable. `employee_profiles.birth_date` and `candidates.birth_date` are plaintext columns.
- NIK and KK are encrypted (`nik_enc`, `kk_enc`; no plaintext NIKs found) and masked without `employees.sensitive`. Sync and people-write code paths do call `security.Encrypt` (`handlers.go:222-223`, `handlers_people_write.go:57`), so rows entered through the app are encrypted; the plaintext rows come from the seeds.
- `security.Reveal` silently accepts plaintext, so legacy plaintext is never flagged or migrated.
- Salary figures sit in `payroll_items` and `result_snapshot` unencrypted, which is normal, but they are visible to HR, Finance, Approver and Auditor roles. Everyone listed has `payroll.view`.
Fix: a one-off migration job encrypting legacy `bank_account_no` and `npwp`. Log a warning on `Reveal` of non-ciphertext. Decide whether birth date needs encryption, and mask bank accounts in the payroll item list.
Test: an invariant that no `bank_account_no` matches `^[0-9]+$`.

### SEC-17. Password reset and account lifecycle gaps
Severity: LOW. Class: CONFIRMED.
Evidence (what is good first): reset and change end old sessions (`password_changed_at` vs token `iat`), deactivation is enforced per request, a reset cannot target yourself or a more-privileged user (`handlers_password.go:83-100`), and the temporary password is random and shown once.
Gaps:
- No `must_change_password`: the temporary password stays valid indefinitely.
- Login for an unknown email skips bcrypt, so response time reveals which emails exist (the error text is uniform).
- `password_changed_at` is truncated to the second, and `iat` is compared with `<`, so a token minted in the same second as a reset survives it (narrow window).
- `HandleUpdateUser` counts the last Super Admin across all companies (`handlers_rbac.go:250-254`), not per company.
Fix: a `must_change_password` column and middleware gate. A dummy bcrypt compare for unknown users. Use `<=`.

### SEC-18. XSS, SSRF, redirects, SQL injection: no confirmed issues
Severity: informational. Class: CONFIRMED (clean).
- SQL: all user values are parameterized. The concatenations found are fixed identifiers (`distinctValues` column in `handlers_people.go:103`, `requestTable(kind)` from an enum in `handlers_approvals.go:390`, table maps in `handlers_workflows.go:84,141`, `customEntities` table map) or allowlisted sort/filter fragments (`requestSorts`, `requestFilters`). LIKE input is escaped via `people.EscapeLike`.
- Frontend: no `dangerouslySetInnerHTML` except the shadcn chart style tag. `window.open` receives blob URLs only.
- No outbound HTTP calls exist in the backend, so there is no SSRF surface. I found no redirect parameters.
- Formula injection: `csvSafe` covers tax, BPJS, e-Bupot and report CSVs. Only `exporter/bank_and_journal.go` (names, account holder) writes raw values (bank import files, LOW).

---

## What is solid

- Server-side permission checks on every mutating route, with a permission catalog in code and roles in the DB; `LoadPrincipal` refreshes permissions per request so revocation is immediate.
- Privilege-escalation controls in `handlers_rbac.go`: cannot grant or remove a permission you lack, cannot edit your own role or account, cannot manage a more-powerful account, last-Super-Admin check taken under row locks in a fixed order.
- JWT algorithm is pinned to HMAC, so `alg=none` and RS/HS confusion tokens are refused. Passwords use bcrypt, minimum length with a floor, a common-password list, and a 72-byte cap.
- Parameterized SQL throughout; company scoping is present and consistent on loans, KPI, approvals, leave attachments, candidate documents, users and roles-by-user.
- State transitions on payroll periods run under `FOR UPDATE` in a transaction; loan actions use `beginLoanAction` with a scoped row lock and status check.
- File handling: magic-byte validation, size caps, storage in the DB (no filesystem paths), `nosniff` and `attachment` on download, downloads audited.
- Sensitive views are audited (`VIEW_EMPLOYEE_SENSITIVE`, document downloads, tax and BPJS exports) and NIK/KK/bank/NPWP are masked without `employees.sensitive`.
- `loan_ledger` and `kpi_results` are append-only through triggers, including TRUNCATE.

---

## Operations findings

### OPS-01. A clean checkout cannot build a working database: migrations 003-050 are never applied
Severity: HIGH. Class: CONFIRMED.
Location: `start.sh:30-35`, `Makefile:14-19`, `backend/migrations/` (50 files).
Evidence: both scripts run only `001_initial_schema.sql` and `002_seed_data.sql`. There is no migration runner or `schema_migrations` table in code (`cmd/api/main.go` only pings the DB). `docker-compose.yml` mounts the folder into `docker-entrypoint-initdb.d`, which runs all files once and only on an empty volume; later migrations are never applied to an existing volume. The seed (002) also runs again on every `start.sh`.
Impact: the README's "1-command startup" yields a backend whose queries fail on missing tables and columns (payroll flow, loans, KPI, RBAC permissions).
Fix: adopt a migration tool (goose, golang-migrate, or an embedded runner with a version table), run it at startup or as a deploy step, and split schema from demo seed.
Test: CI job that applies all migrations to an empty DB, boots the API and hits `/health`.

### OPS-02. No `.gitignore`, and almost nothing is under version control
Severity: HIGH. Class: CONFIRMED.
Evidence: `git ls-files` lists only `README.md` (one commit). `backend/`, `frontend/`, `docs/`, scripts and `docker-compose.yml` are untracked. There is no `.gitignore`, so the first `git add .` would stage `frontend/.env.local`, `backend/bin/api` (compiled binary), `frontend/node_modules`, `.next` and `.playwright-mcp/` logs. No secrets were found inside the playwright logs, but they are browser traces.
Fix: add `.gitignore` (env files, `bin/`, `node_modules/`, `.next/`, `.playwright-mcp/`, `*.log`) and commit a baseline before any further work. Provide `.env.example`.

### OPS-03. No HTTP server timeouts and no graceful shutdown
Severity: HIGH. Class: CONFIRMED.
Location: `cmd/api/main.go:52` (`http.ListenAndServe`).
Evidence: no `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout` or `IdleTimeout`; no signal handling, no `Shutdown`, no `db.Close` on exit path beyond `defer`. SIGTERM kills in-flight payroll calculations and loan transactions mid-request. Slow-client connections can exhaust the server.
Fix: use `http.Server{ReadHeaderTimeout: 5s, ReadTimeout: 30s, WriteTimeout: 60s (exports longer), IdleTimeout: 120s}` plus `signal.NotifyContext` and `srv.Shutdown(ctx)`; set `db.SetMaxOpenConns`, `SetConnMaxLifetime`.
Test: an integration test that starts the server, sends SIGTERM during a slow request and expects completion.

### OPS-04. Production configuration is not validated and has insecure defaults
Severity: MEDIUM. Class: CONFIRMED.
Location: `main.go:15-18`, `security/crypto.go:18-23`.
Evidence: `DATABASE_URL` falls back to `postgres:postgres@localhost` with `sslmode=disable`; `PORT` defaults silently; only `JWT_SECRET` has a production guard and only under `APP_ENV=production` (see SEC-04). `docker-compose.yml` hard-codes `postgres/postgres` and publishes port 5432 to the host. `start.sh` also falls back to 8088 when 8080 is busy while the frontend default API URL (`api.ts:1`) is 8088 but compose and README say 8080.
Fix: a `config.Load()` that validates all required variables and returns an error list; require `DATABASE_URL` in production; document every variable in `.env.example`.

### OPS-05. Health endpoint is liveness only; no container health checks
Severity: MEDIUM. Class: CONFIRMED.
Evidence: `/health` returns `{"status":"ok"}` without touching the DB (`router.go:33`). Neither Dockerfile defines `HEALTHCHECK`; compose uses `depends_on` without `condition: service_healthy`, so the API can start before Postgres accepts connections (the ping at startup then calls `log.Fatalf`, and `restart: always` loops).
Fix: add `/ready` that pings the DB, and wire `healthcheck` blocks in compose.

### OPS-06. Container and compose setup
Severity: MEDIUM. Class: CONFIRMED.
Location: `backend/Dockerfile`, `docker-compose.yml`, `backend/go.mod:3`.
Evidence:
- Builder image `golang:1.22-alpine` versus `go 1.26.3` in `go.mod`. The Go toolchain would try to download a newer toolchain at build time, or fail offline.
- The final image runs as root in `/root/`, with no pinned digest.
- Compose sets no `APP_ENV`, `JWT_SECRET` or `DATA_ENCRYPTION_KEY` (SEC-04), uses the demo seed (SEC-01), and publishes Postgres.
- The frontend image runs `npm start` after copying `node_modules`, with `NEXT_PUBLIC_API_URL` baked at build time to `http://localhost:8080`.
Fix: align Go versions, run as a non-root user, remove the published DB port, inject secrets via env or secret files.

### OPS-07. Testing strategy, CI, and coverage gaps
Severity: MEDIUM. Class: CONFIRMED.
Evidence:
- No `.github/workflows` or other CI config exists.
- `make test` and `start.sh` run `go test ./internal/domain/...` (pure logic) and `go test ./tests`. The DB tests skip silently when `TEST_DATABASE_URL` is unset (`approvals_test.go:42-44`), so `make test` reports success with most tests skipped.
- `tests/authorization_test.go:15` connects straight to the dev database `payroll_db`, not a `*_test` database, contradicting the `*_test`-only convention used elsewhere.
- Counts: 41 test files in `backend/tests` plus 31 domain test files, 5 frontend vitest files. No tests for login throttling, company switch, bank or journal export, payslip cross-company, or loan self-action. The existing authz test only checks an all-zero UUID returns non-200.
- No coverage reporting is configured, no browser E2E in the repo.
Fix: a CI workflow (migrate an empty `*_test` DB, `go test ./...`, `go vet`, `staticcheck`, `govulncheck`, `pnpm lint/test/build`, `npm audit`), fail on skipped DB tests in CI, and an invariants file for the cross-company and maker-checker cases above.

### OPS-08. Logging and observability are minimal
Severity: MEDIUM. Class: CONFIRMED.
Evidence: chi `middleware.Logger` writes unstructured text; `log.Printf` with emoji elsewhere; the request id is generated but not included in handler logs or error responses; failures return generic text without logging the original error (many `_ =` ignored DB errors, and the audit writer swallows its own). `Recoverer` prints stacks to stderr and returns a plain-text 500 with no id. Query strings (employee ids, periods) are logged. No metrics, tracing, or alerting.
Fix: `slog` JSON logging with request id, user id (never tokens or bodies), a central `internalError` that logs the cause (also fixes SEC-09), basic Prometheus counters.

### OPS-09. Scheduled reports are a stub: nothing runs or is delivered
Severity: MEDIUM. Class: CONFIRMED.
Location: `handlers_analytics.go:649-675`, `migrations/045_scheduled_reports.sql`.
Evidence: there is no scheduler, goroutine or ticker anywhere in the backend (grep for `go func`, `time.Ticker`, `AfterFunc` found none outside tests). `HandleRunScheduledReport` only updates `last_run_at`, writes an audit row and answers "Laporan berhasil digenerate dan dikirim ke antrean pengiriman" without generating or sending anything. Users are told a report was queued for the recipients when it was not.
Impact: misleading success message, and any "schedule" column is decorative. There is no multi-instance risk today only because nothing runs in the background.
Fix: either implement a worker (a leased job table with `FOR UPDATE SKIP LOCKED` and a unique run key per schedule and period, so double runs and multiple instances are safe) or change the UI and message to say it is not implemented.
Test: running the worker twice produces one delivery per schedule period.

### OPS-10. No backup, restore, deployment or runbook documentation
Severity: MEDIUM. Class: CONFIRMED.
Evidence: `README.md` and `docs/` contain nothing about `pg_dump` backups, restore tests, migration order on a live DB, TLS or reverse proxy, log retention, or rollback. Production variables are described in two README lines. Payroll and PII data make a documented backup mandatory before any migration.
Fix: add `docs/ops/runbook.md` (env table, backup and restore drill, upgrade steps, key rotation for `JWT_SECRET` and `DATA_ENCRYPTION_KEY`).

### OPS-11. Dependency and toolchain hygiene
Severity: LOW. Class: POTENTIAL (not scanned; no network installs were run).
Evidence:
- `go.mod` marks nearly every direct dependency `// indirect` (chi, cors, jwt, pq, gofpdf), which suggests it was never tidied; `go mod tidy` and a vulnerability scan were not run here.
- `github.com/jung-kurt/gofpdf` is an archived, unmaintained library used for payslip and tax PDFs.
- `excelize` pulls a pre-release pseudo-version of `xuri/efp`.
- Frontend uses caret ranges (`next ^14.2.24`, installed 14.2.35, which is past the known 14.2.x middleware advisories) with `pnpm-lock.yaml` committed (the Dockerfile uses `--frozen-lockfile`, good). Next 14 and React 18 are an older line.
- There is no `npm audit` or `govulncheck` step anywhere.
Fix: run `go mod tidy`, `govulncheck ./...`, `pnpm audit` in CI; plan a replacement for gofpdf.

### OPS-12. Hard-coded corporate debit account in the Mandiri bank file
Severity: LOW. Class: CONFIRMED.
Location: `infrastructure/exporter/bank_and_journal.go:42` (a fixed 13-digit placeholder written to every Mandiri row as the debit account).
Evidence: the debit account is a constant, not a company setting. A real payroll file would debit a wrong or non-existent account. Account holder and employee names are also written without `csvSafe` (formula-injection hygiene for the bank portal's spreadsheet step).
Fix: store the company's source account in `company_settings`, validate it before export, and apply `csvSafe` to text fields.

### OPS-13. Seed and demo assets live next to production code paths
Severity: LOW. Class: CONFIRMED.
Evidence: `backend/seeds/` (demo_data.sql, massive_2_years.sql, Python generators) and demo defaults in `start.sh` (`DEMO_PASSWORD_LOGIN=true`) are the default start path. There is no separation between a "demo" and a "production" run profile.
Fix: `make dev-demo` versus `make migrate` (schema only) and a documented production bootstrap (SEC-01).

---

## Suggested order of work

1. SEC-01 (default admin password) and SEC-04 (secret fail-fast), because they gate every other control.
2. SEC-02, SEC-03, SEC-15 (cross-company scoping) with a two-company invariants test file.
3. SEC-05 (login throttle), SEC-06 (loan self-action), SEC-10 and SEC-11 (audit and export controls).
4. OPS-01 to OPS-03 (migrations, `.gitignore` and first commit, server timeouts and shutdown).
5. CI (OPS-07), then the remaining MEDIUM and LOW items.


---

# Lampiran D — Hardcode vs dinamis

# Audit: what is hardcoded that should be dynamic

Scope: `backend/` (Go) and `frontend/src/` (Next.js), plus read-only SELECTs against `payroll_db`. No file or data was modified.
Method: grep + reading code; DB facts verified with SELECT. Items I could not verify are marked "(unverified)".
Paths are relative to `/home/rivael/Documents/Free/Next/Payroll/SIstem-payroll`.

Legend. State: GO = hardcoded in Go, TS = hardcoded in TypeScript, SEED = only in seed/migration SQL, PARTIAL = configurable but incomplete.
Effort: S < 1 day, M = 1-4 days, L > 4 days. Priority: P0 regulatory/financial/security risk, P1 should fix before real tenants, P2 planned, P3 optional. "KEEP" = leave hardcoded on purpose.

## 0. Summary of what is already good (do not rebuild)

- `company_settings` + `settings.Definitions` (`backend/internal/domain/settings/settings.go`) is a sound mechanism: typed, min/max validated, Indonesian labels, audited (`UPDATE_SETTINGS`, handlers_settings.go:85). 42 keys. It covers overtime multipliers, BPJS rates/ceilings, THR, contract limits, SP validity, password length, loan deduction cap, non-NPWP surcharge.
- DB-driven and already dynamic: roles/role_permissions, pay_components (taxable/bpjs flags), leave_types, holidays (`company_id IS NULL` = national), shifts, pipeline_stages + rules, interview_criteria, approval_workflows for requisition/offer, offboarding_task_templates, document_templates (+versions), custom_field_defs, kpi_grade_scales and kpi_penalty_rules (both per company with `effective_start`, verified by SELECT), disabled_menus, loan_products.
- `loan_products` is the right pattern: per-product limits, method, rate_bps, penalty, postponement, early-repayment policy, and the loan copies them into `loans.rules_snapshot` at creation (handlers_loan_book.go:49-66). This satisfies "documents copy the value at creation".
- The weak spot is the regulatory core (section 1): the tables exist but are global, unversioned in practice, not editable by any API, and not snapshotted into payroll results.

---

## 1. Regulatory rules

### DYN-01 PPh 21 tables (TER, Pasal 17 brackets, PTKP) are effectively frozen, unversioned, unsnapshotted  [P0, L]
- What: `ter_rates`, `pph21_brackets`, `ptkp_values` hold the numbers (seeded by migrations/002_seed_data.sql:33,68,115,131). Tables have `effective_start/effective_end`, but:
  - `loadRulesBundle` reads them with no date filter: `SELECT ... FROM ter_rates ORDER BY min_gross` / `FROM pph21_brackets` / `FROM ptkp_values` (backend/internal/delivery/http/handlers.go:1224-1257). The effective columns are never consulted, so adding a 2027 row would mix old and new tiers into one list.
  - `ptkp_values` has `UNIQUE (status_code)` (`ptkp_values_status_code_key`), so a second PTKP version for TK/0 cannot even be inserted.
  - `tax_rules` table exists and is empty (SELECT count = 0). Never referenced.
  - No router entry edits these tables (grep of router.go for ter/ptkp/pph21: none). Changing a PMK means a SQL migration + deploy.
  - Errors are swallowed: `_ = rows.Scan(...)`, query error just skips the block (handlers.go:1225-1257). With an empty or non-matching tier set `CalculateTER` keeps `appliedRate = 0` and returns tax 0 with no anomaly (tax.go:71-100). Silent zero PPh 21.
  - Payroll results do not record the rule version: `payroll_items.result_snapshot` keys are name, anomalies, net_income, tax_result, bpjs_result, ... (SELECT jsonb_object_keys) - no `rules`, no rule ids/dates. Recalculating an open period uses today's tables; a locked period cannot be re-derived to prove which rates applied.
- Risk: a PMK update (new TER table, new PTKP, bracket change) cannot be applied without a deploy, and applying it by overwriting rows changes the meaning of history. Wrong or zero tax is a direct financial/regulatory exposure.
- Recommendation: one versioned rule-set mechanism (see section 9, mechanism A). Rule set = `(kind, effective_from, payload jsonb or child rows)`; engine resolves by the **period end date**; `result_snapshot.rules = {ter: id, brackets: id, ptkp: id, bpjs: id, version label}`; engine returns an anomaly `RULES_MISSING` (critical, blocks lock) instead of 0 when no tier matches. Edited by a new permission `tax.rules.manage` (not `settings.manage`), validation: non-overlapping ranges, contiguous tiers, rates 0-100, effective_from not in a locked period, every change audited with before/after. Drop `UNIQUE(status_code)` for `UNIQUE(status_code, effective_start)`.

### DYN-02 BPJS rates and ceilings: two sources of truth, no effective dating  [P0, M]
- What: the engine's BPJS rule comes from `company_settings` (`bpjsRuleFrom`, handlers_settings.go:111-126; keys `bpjs.*` in settings.go). Separately `bpjs_rules` (effective_start, JKK risk classes 1-5, ceilings) is seeded and **never read by Go** (grep for `bpjs_rules` in internal/cmd: no hit). Third copy: `bpjs.DefaultRule()` (bpjs.go:21-34, "TODO-VERIFY"). Settings defaults repeat the same numbers (settings.go: JP ceiling 10042300, Kesehatan 12000000).
- Gaps: JKK is one number per company (`bpjs.jkk_employer_rate`), while the table models 5 risk classes; ceilings (JP ceiling is adjusted yearly, Kesehatan ceiling changes with regulation) have no `effective_from` and no history other than the audit log; a settings change retroactively alters a recalculation of an open period.
- Recommendation: make BPJS a versioned rule set (DYN-01 mechanism A, national/global, edited by a platform/HR-tax role). Company only chooses `bpjs.jkk_risk_class` (1-5, setting) and maybe opt-outs (e.g. an employer not enrolled in JP). Delete `bpjs_rules` or make it the single source; remove the Go `DefaultRule()` outside tests. Keep the percent-to-fraction conversion in one place.

### DYN-03 PTKP/TER category mapping in code; unknown PTKP silently becomes TK/0  [P0, S-M]
- What (GO): `DefaultPTKPValues()` (tax.go:38-49) and `ResolveTERCategory()` (tax.go:55-66, `default: return "A"`). Used by:
  - engine.go:92 `ptkpAmount = 54000000 // TK/0 default fallback` when the status is not in the DB map;
  - handlers_tax_bupot.go:127-130 reads `tax.DefaultPTKPValues()` instead of the DB (so bukti potong and payroll can disagree after any DB edit), fallback 54,000,000;
  - handlers_tax_bupot.go:102-106 `ptkpStatus = "TK/0"`, handlers_simulation.go:103 default `"TK/0"`.
- Verified inconsistency: input validation accepts `K/I/0..3` (`ptkpPattern`, handlers_people_write.go:21) and the simulator offers them (frontend/src/app/(admin)/admin/simulation/page.tsx:41). `ptkp_values` has only 8 statuses and `ResolveTERCategory` has no case for K/I -> category A and PTKP 54,000,000. An employee saved as `K/I/1` is taxed as TK/0 with no warning.
- Recommendation: the TER category per PTKP status becomes a column of the PTKP rule set (`ter_category`); engine fails with an anomaly (critical, blocks payroll lock) when the status is unknown instead of falling back; one resolver used by payroll, simulation and bukti potong; the PTKP list for UI selects comes from the API. Remove the three hardcoded fallbacks.

### DYN-04 Biaya jabatan, PKP rounding, December reconciliation rule  [P1, S]
- What (GO): biaya jabatan 5% and annual cap 6,000,000 (tax.go:143-144, "TODO-VERIFY"); bukti potong repeats it as `monthsCount * 500000` and `* 0.05` (handlers_tax_bupot.go:121-123), a second implementation; PKP rounded down to 1000 (tax.go); "December or leaver" = `periodMonth == 12` (handlers.go:599); fiscal year = calendar year.
- Risk: biaya jabatan parameters are in the PPh 21 regulation and have changed historically; two implementations drift. Month 12 and calendar year are the legal masa pajak - not configurable.
- Recommendation: biaya jabatan (rate, monthly cap, annual cap) and pension-deduction caps go into the same versioned tax rule set (DYN-01); one function used by engine and bupot. KEEP hardcoded: PKP rounding to 1000, December reconciliation in month 12, calendar fiscal year (statutory constants), with a one-line pointer to the regulation.

### DYN-05 Overtime hour thresholds and work-week pattern  [P1, M]
- State: PARTIAL. Multipliers and divisor are settings (`overtime.*`, `payroll.overtime_hourly_divisor`, Definitions). Hardcoded: the hour boundaries "first hour", "first 8 hours", "9th", "10th+" (overtime.go:82-100); these match the 5-day-week table only. A 6-day-week company uses 7/8/9-hour boundaries per Kepmenakertrans 102/2004; the only switch is `overtime.saturday_is_rest_day` (bool), which cannot express it. `DefaultConfig()` (overtime.go:28-36) duplicates settings defaults a third time. No daily/weekly overtime cap found in overtime.go (unverified elsewhere).
- Recommendation: replace the boolean with `payroll.work_week_days` (5|6), derive boundaries from it, keep multipliers as settings. Optional guardrail settings `overtime.max_hours_per_day/week` (min 0 = off) with an anomaly instead of a block. Remove `DefaultConfig` duplication by building defaults from `settings.Definitions`.

### DYN-06 Severance (PP 35/2021) tables and reason multipliers  [P2, M; partly KEEP]
- State (GO): UP months by service year, UPMK bands, reason multipliers 0.5/1.0/1.75/2.0 and Pasal citations (offboarding.go:70-149).
- Finding beyond hardcoding: the HTTP whitelist of offboarding kinds is `resign, termination, contract_end, retirement, other` (handlers_offboarding.go:141) while the calculator branches on `efficiency_loss/efisiensi`, `sp3`, `deceased/meninggal` too. Those branches look unreachable from the API (unverified end-to-end); `other` falls into the default 1.0/1.0 multiplier, which pays full severance for an unspecified reason.
- Recommendation: this changes with a government regulation, not per company, and a wrong override by an admin is dangerous. KEEP in Go as a table-driven structure (data, not nested switch) with `RuleVersion: "PP35/2021"` stored in the result. Fix the whitelist/reason mismatch. Make only the **wage basis** (which components count) and the leave payout divisor settings.

### DYN-07 Settings that are editable but wired to nothing  [P1, S]
- Verified by grepping every key outside settings.go and tests: `loan.max_tenor_months`, `loan.max_salary_multiple`, `payroll.pay_day`, `obligations.bpjs_kesehatan_day`, `obligations.bpjs_ketenagakerjaan_day`, `obligations.pph21_payment_day`, `obligations.spt_masa_day` are never read. An admin can change them and nothing happens.
- Related TS: `frontend/src/components/app/dashboard/obligations.ts:9-15` hardcodes 10/10/15/20 (the dashboard card ignores the settings the admin edits). Loan limits moved to `loan_products` (handlers_loans.go:215-236), so the two `loan.*` keys are obsolete.
- Recommendation: either wire `obligations.*` into `/api/...` and the dashboard (dashboard fetches settings, falls back to statutory defaults) and use `payroll.pay_day` for the payroll calendar, or remove the keys. Delete both `loan.max_*` keys (migrate any stored values). Add a test that fails when a Definition key has no consumer.

### DYN-08 Daily-rate divisors: three different bases  [P2, S]
- State: overtime hourly = monthly / 173 (setting, default 173); unpaid-leave = base / `payroll.unpaid_leave_divisor` (setting, default 21) but `input.WorkingDaysInMonth` wins when > 0 (engine.go:68-74) and the engine has a literal fallback `divisor = 21 // standard fallback (TODO-VERIFY)` (engine.go:72); proration uses `ActiveWorkingDays/WorkingDaysInMonth` (engine.go:17-23); leave payout at offboarding takes a divisor argument (offboarding.go:23-29); attendance absence deduction reuses the unpaid-leave divisor (settings help text).
- Risk: one employee's missing day can be priced three ways depending on the path. Business-rule ambiguity, not a code bug.
- Recommendation: one setting `payroll.daily_rate_basis` = `fixed_divisor` | `calendar_workdays` with `payroll.daily_rate_divisor`, used by unpaid leave, absence, proration and leave payout. Ask the business which one is intended before implementing (Ruling needed). Remove the engine literal 21.

### DYN-09 Already configurable but with legal bounds missing  [P2, S]
- THR (`thr.*`), non-NPWP surcharge (`payroll.non_npwp_surcharge`, 0-100), contract limits are settings. Issues: `contract.pkwt_max_months` allows up to 120 (settings.go Max:120) while the statutory PKWT maximum is 5 years (PP 35/2021) - an admin can configure an unlawful limit; `contract.probation_max_months` max 12 vs the 3-month legal maximum; `thr.multiplier` default 1.0 with Max 5 is fine (employer may pay more); `thr.min_service_months` default 1 (legal minimum), Max 24 lets an admin deny THR to someone legally entitled.
- Recommendation: add an optional `LegalMin/LegalMax` to `Definition` distinct from the UI range, and reject values that violate it (or require a confirmation flag recorded in the audit). Keep keys as they are.

---

## 2. Payroll / HR policy

### DYN-10 Salary fallback `baseSalary = 7500000`  [P0, S]
- Where: backend/internal/delivery/http/handlers.go:542 (`if baseSalary == 0 { baseSalary = 7500000 // default fallback }`), after `_ = s.DB.QueryRow(...)` at :537 ignoring the error.
- Risk: an employee with no `salary_structures` row (or a failed query) is paid Rp 7.5 million with tax and BPJS computed on an invented number, inside a locked, auditable payroll. This is fabricated money, not a configuration gap.
- Recommendation: no setting. Skip the employee, add anomaly `NO_SALARY_STRUCTURE` (critical) and block approval until resolved; handle the query error. Test: employee without structure produces an anomaly, not a payslip. Also resolve the salary row by the period end date (`effective_start_date <= period end`), currently "latest row" regardless of period (handlers.go:535-538) (unverified for back-dated periods).

### DYN-11 Bank transfer file: debit account and journal chart of accounts  [P1, M]
- Where (GO): Mandiri file writes a literal corporate debit account `"1230098765432"` (backend/internal/infrastructure/exporter/bank_and_journal.go:42); journal uses fixed GL codes 510100/510200/510300/210100/210200/110400/110100 (:97-115). BCA/Mandiri column layouts are in code (:24-60).
- Risk: a file uploaded to a bank debiting the wrong (placeholder) account; accounting journals that do not match the tenant's COA.
- Recommendation: company-level configuration: `payroll_bank_accounts` (bank, account number, holder, is_default) and `gl_account_map` (purpose -> account code/name) edited under `settings.manage`, validation non-empty before export, export refuses when missing. KEEP bank file layouts in code (they are formats, not data), but select the format by the account's bank.

### DYN-12 Placeholder or fabricated data in regulatory outputs  [P1, S-M]
- `handlers_tax_bupot.go:100-107`: when the employee has no calculated items it fabricates a baseline (`minMonth=1, maxMonth=12, empName=empID, ptkp "TK/0"`) and still produces a bukti potong. Number formats: `"1.1-12.%02d-%07d"` with a constant sequence `1` (:148) and `"BP-21.%02d%02d-%s"` (:233) - the e-Bupot document number is the same for everyone.
- `handlers_bpjs_export.go:44-51` "Fallback mock KPJ/NIK for demo compatibility": KPJ and NIK are both the employee id, birth date literal `"1990-01-01"`.
- Recommendation: return 404/422 when no data; per-company sequence table (`document_sequences(company_id, kind, year, last)` with a unique constraint, incremented in the same transaction as the issue) for bupot numbers; export real NIK/KPJ/birth date from encrypted profile fields or refuse with a list of employees missing data. Fabricated values must not exist in production code paths.

### DYN-13 Pay-component semantics decided by code string  [P2, M]
- Where: handlers.go:561-573 `switch code { "OVERTIME","THR","BONUS","BONUS_KPI","DED_LOAN","DED_UNPAID_LEAVE","REIMBURSEMENT"; default -> otherDed }`; the whitelist `inputComponents` (handlers_payroll_inputs.go:12-24); handlers_loan_book.go:220 `pc.code = 'DED_LOAN'`; handlers_bonus.go:310 `component = "THR"`. `pay_components` already has `is_taxable/is_bpjs_base/type`, but how an input folds into the engine is not data. Any other code becomes a deduction (comment at handlers_payroll_inputs.go:11).
- Also in the DB: demo/dup rows (`TES` "tes", duplicate `TUNJ_JAB`/`TJ_JABATAN`, `TUNJ_MAKAN`/`TJ_MAKAN`).
- Recommendation: add `pay_components.engine_role` enum (`overtime|bonus|kpi_bonus|thr|loan_deduction|unpaid_leave|reimbursement|other_allowance|other_deduction`) with a unique-per-company constraint for system roles; system components flagged `is_system` (cannot be renamed/deactivated). Engine maps by role, not code. KEEP the engine's bucket set in code (it defines the payslip structure).

### DYN-14 Leave policy: annual-leave type found by "first paid type", accrual as request parameters  [P2, M]
- Where: `SELECT id FROM leave_types WHERE company_id=$1 AND is_paid = true ORDER BY created_at ASC LIMIT 1` (handlers_leave_adv.go:93-94 and :172-176) - "annual" is whichever paid type was created first; accrual `Amount` defaults to 1.0 day and carry-over limit are body parameters per run (:80, :236, e.g. "max 6 days"); table `leave_policies` (accrual_method, seeded 12/6/6 in migrations/002_seed_data.sql:166) is not read by any Go code (grep `leave_policies`: none). Seed ANNUAL max_consecutive 12.
- Recommendation: `leave_types.is_annual` (one per company, partial unique index) and policy columns on `leave_policies` (entitlement, accrual method, carry-over limit, carry-over expiry) read by the accrual/expiry jobs; the endpoints trigger a job, they do not carry policy. Statutory minimum (12 days after 12 months, Pasal 79 UU 13/2003) validated as a floor.

### DYN-15 Request limits and sanity caps  [P2, S]
- `maxRequestAmount = 999_999_999_999` (handlers_approvals.go:206) and overtime hours `0 < h <= 24` (:234); same number in settings Max for money. Not a business policy; there is no per-type limit (reimbursement category caps, monthly caps, overtime max hours per day/week).
- Recommendation: KEEP one shared constant for the numeric sanity ceiling (import it from a single `limits` package; project-standards already suggests `integer|min:1|max:999999999999`). Add real policy only if the business asks (reimbursement categories with `max_per_claim`, `requires_receipt`); do not invent it now.

### DYN-16 Security and session parameters  [P2, S]
- Hardcoded: JWT lifetime 24h (backend/internal/infrastructure/auth/auth.go:47); password-change attempt limit `5` per `15 * time.Minute` (handlers_password.go:15); password rule "letters + digits + not derived from email" and a 5-entry `commonPasswords` list (domain/identity/password.go:17-33); `security.password_min_length` is a setting (floor 8). I did not find a login attempt limiter in `HandleLogin` (unverified; grep for attempt/lock in handlers.go lines 70-125 matched nothing) - a gap, not a config item.
- Recommendation: settings `security.session_hours` (1-72), `security.max_failed_logins` and `security.lockout_minutes`, applied to login and password change; KEEP the complexity rule in code (policy-light, tested). Add the login throttle regardless of configurability (see project-standards section 5).

### DYN-17 Time zone  [P2, S]
- `AT TIME ZONE 'Asia/Jakarta'` is literal in ~22 SQL strings (handlers_interviews.go:16,35,203; handlers_pipeline.go:190,200,202; handlers_workflows.go:54,354; handlers_templates.go:89; handlers_analytics.go:243,534; handlers_compensation.go:39; ...). Go side: `LoadLocation("Asia/Jakarta")` with FixedZone fallback (handlers_attendance.go:19-22). No company timezone.
- Indonesia has WIB/WITA/WIT; a tenant in Makassar sees clock times an hour off, and attendance late-minutes would be computed against WIB.
- Recommendation: one `Clock` helper plus `companies.timezone` (default Asia/Jakarta); SQL receives the zone as a parameter or the formatting moves to Go. Business dates stay `date` columns. Effort M if SQL is parameterised across all handlers; do it as touched.

### DYN-18 Pagination sizes  [P3, KEEP]
- `peoplePageSize = 25`, `auditPageSize = 25` (handlers_people.go:17, handlers_audit.go:12); frontend `PAGE_SIZES = [25, 50, 100]` (components/app/pagination.tsx:7). Matches project-standards (25/page). KEEP; only centralise the constant. Do not make it a tenant setting.

### DYN-19 Currency, locale, fiscal year, week definition  [KEEP]
- IDR/"Rp"/`id-ID` formatting (lib/formatters.ts, lib/money.ts, ~22 occurrences of id-ID), `lang="id"` (app/layout.tsx:23), calendar fiscal year, Sunday always a rest day (`DayTypeFor`, overtime.go). A single-language, single-currency Indonesian product; i18n and multi-currency would be speculative (YAGNI). Only action: route every date/number format through `lib/formatters.ts` (some pages call `toLocaleString("id-ID")` directly, e.g. app/(portal)/portal/kpi/page.tsx:33, portal/kpi/[id]/page.tsx:26). Holidays and the Saturday rule are already data/settings.

---

## 3. Loans

### DYN-20 Loan policy: mostly good; cleanup and small gaps  [P3]
- Already dynamic with creation-time snapshot: limits, tenor, method, rate_bps, penalty, postponement, discount cap, early repayment (loan_products + loans.rules_snapshot).
- Cleanup: (a) obsolete `loan.max_tenor_months`/`loan.max_salary_multiple` settings (DYN-07); (b) `defaultMaxPostponeMonths = 3` (handlers_loan_book.go:48) duplicates the DB default and is used when an old snapshot lacks the field - KEEP as a legacy fallback and comment why; (c) `loan.max_deduction_percent` is a company setting read at calculation time (handlers.go:431), not snapshotted - acceptable (it caps a payroll period, not a contract), but note it for the audit trail via the DYN-01 rule snapshot; (d) no `min_amount`, no eligibility by employment status, no guarantor/purpose - do not build until requested; (e) loan approval is the single-step permission gate (DYN-26).

---

## 4. Identity and documents

### DYN-21 Company name hardcoded in UI  [P1, S]
- Where (TS): `"PT Nusantara Digital"` in frontend/src/app/login/page.tsx:63,84,93; (portal)/portal/page.tsx:68; (admin)/admin/page.tsx:138; components/app/app-shell.tsx:28 (`const COMPANY`, used as the initial state and overwritten by `/api/company` at app-shell.tsx:~70, so only the first paint is wrong). The settings page already edits name/legal name/NPWP/address (settings/company-tab.tsx; `companies` columns legal_name, address, city, phone, email, npwp, website).
- Gap: the login page is unauthenticated and cannot call `/api/company` (SettingsView permission, router.go:180). No logo column exists on `companies`.
- Recommendation: public, rate-limited `GET /api/public/branding` returning only `{name, logo_url?}` for the host/default company; pages read the company from the shared session/context; remove the literal. Placeholder text "Contoh: PT Nusantara..." in company-tab.tsx:128,144 is fine. Document PDFs already use `companies` (writeLetter -> `co.name`, `profile.line()`): good.

### DYN-22 Logo and brand colour  [P2, M]
- `components/app/logo.tsx` is a static SVG (fills `#fff`, lines 10-12); `companies` has no logo column; theme tokens are global. Needed only for white-label/multi-tenant; letterhead images already exist per document template version (`document_template_versions.letterhead`, handlers_templates.go:89).
- Recommendation: add `companies.logo` (file via authorised/public-branding endpoint, mime and size validated, the project-standards exception: "public disk only for logos"). KEEP the colour theme in CSS tokens; no per-tenant colours unless sold as white-label.

### DYN-23 Document numbering  [P2, M]
- Letters: `letter_number` is stored on offers (handlers_offer_letter.go:60 reads `COALESCE(o.letter_number, '')`) - I did not find where it is generated (unverified; the sample uses `CONTOH/2026/0001`, letter/kinds.go:106). Bukti potong numbering is hardcoded (DYN-12). There is no `INV-`/`BIP/` style generator in this codebase; the only formats are the two bupot formats and the file names (`sipp_bpjstk_%04d%02d.csv`, `edabu_bpjskes_...`, `BPA1_%s_%02d_%d.pdf`).
- Recommendation: mechanism C (below): `document_sequences` + `document_number_formats(company_id, kind, pattern 'SK/{seq:4}/{roman_month}/{yyyy}', reset 'yearly|monthly')`, allocated inside the issuing transaction with a unique backstop. Needed for offer letters, warning letters, employment certificates (all three `letter.Kinds`). File names KEEP hardcoded (they follow the agency's expected naming).

### DYN-24 Email / WhatsApp templates  [no item]
- No SMTP/WhatsApp/mailer code exists (grep of internal/ for smtp|whatsapp|mailer|sendgrid: none). Notifications are in-app (`notifications` table). Nothing hardcoded to fix; when e-mail is added, reuse `document_templates` (kind `notification_*`) rather than a new mechanism.

### DYN-25 Letter kinds and merge fields  [KEEP]
- `letter.Kinds` (offer_letter, warning_letter, employment_certificate) with fields, permission, DefaultBody are in Go (letter/kinds.go:14-60); the body text per company is editable and versioned in DB (document_templates + versions). The set of kinds and merge fields is a code contract (the generating handler supplies the values), so KEEP. docx synonym matching (infrastructure/docx/docx.go:171-181) is heuristics; KEEP.

---

## 5. Workflows and approvals

### DYN-26 Approval chains for leave/overtime/reimbursement/loan are not configurable  [P1, L - needs business ruling]
- State: `approval.CanDecide` (domain/approval/approval.go) is a single step gated by three permissions (`approvals.decide_all/team/money`) and relation (team member, self). No amount thresholds, no multi-step, no SLA/escalation, no delegation. Configurable chains exist only for `kind IN ('requisition','offer')` (CHECK `approval_workflows_kind_check`), with `min_amount`, department scope, role/user steps (handlers_workflows.go:24-31). Request types are a Go whitelist (`overtime`, `reimbursement` in handlers_approvals.go:233-246; leave and loan have their own endpoints).
- Risk: a company that needs "loans above Rp 10 million require Finance Director" has no way to say it; "who approves what" is baked into role-permission sets.
- Recommendation (Ruling needed from the owner - this changes what gets built): extend `approval_workflows.kind` to `leave|overtime|reimbursement|loan` and reuse the existing step engine; fall back to today's single-step permission rule when no workflow matches (backward compatible). `min_amount` for money kinds, `min_days` for leave. Do not build SLA/escalation until asked.

### DYN-27 Permission catalogue and menus duplicated FE/BE  [P2, M]
- Backend: `rbac.Catalog` (56 permission keys with Indonesian labels, domain/rbac/rbac.go:10-125) - correct per project standards (permissions in code). Frontend re-declares every key in `P` (frontend/src/lib/roles.ts:11-70+) and the whole menu tree (roles.ts, 382 lines) with required permissions. Adding a permission on the backend without the matching TS constant is a silent drift. Role default permission sets also live in Go (`rbac.DefaultRolePermissions`) and in DB (roles table: Finance 24, Super Admin 56, Supervisor 2, ... verified).
- Menus: per-company hiding exists (`disabled_menus`, handlers `HandleSetDisabledMenus`, router.go:288) with protected entries (rbac.go:202-205). Menu structure itself: KEEP in code.
- Recommendation: serve the catalogue at an endpoint (the roles UI likely does already, unverified) and generate/verify `P` with a vitest or Go test that diffs both lists (S). KEEP the menu tree in TS.

### DYN-28 Discipline (SP) rules  [P2, S]
- Settings: validity months (`ir.warning_valid_months`, one value for all kinds) and escalation (`ir.require_escalation`). Hardcoded kinds `verbal/sp1/sp2/sp3` (domain/discipline/discipline.go) and the fixed chain in `CheckEscalation`. KPI penalty points per kind are per company in `kpi_penalty_rules` (DB, verified: verbal 2, sp1 5, sp2 10 blocks_bonus, sp3 20 blocks_bonus).
- Gap: UU/PKB practice commonly differs per kind (e.g. SP1 vs SP3 validity); one number cannot express it.
- Recommendation: KEEP the four kinds as enum (legal vocabulary); change the setting to per-kind validity (`ir.valid_months.sp1/sp2/sp3`, default = old value) only if requested. Low priority.

### DYN-29 Contract types, employment status, offboarding kinds  [P3, mostly KEEP]
- Contract types `pkwt/pkwtt/probation/intern` (contract-meta.ts:1-6 and domain/contract), employment status mapping `contract.EmploymentStatus(...)` (handlers_contracts.go:222). `employee_snapshots.employment_status` is free text from sync (CSV sample uses `permanent`), so the frontend normalises with regexes (`lib/employment.ts:1-7`: `/perm|tetap/i`, `/contract|kontrak|pkwt/i`, ...). Offboarding kinds whitelist in handlers (DYN-06).
- Recommendation: KEEP the legal categories as enums; make the sync adapter normalise to the enum at import (backend), delete the regex mapper. Departments, offices, job titles are already data (`departments`, `offices`; job title free text, no "job level" table found - add only when grades drive pay).

### DYN-30 Custom fields coverage  [P2, S]
- `custom_field_defs` exists but has only entity `employee` (4 defs, SELECT). Other entities that tenants typically extend (candidate, contract, loan, leave request) have no custom fields. `custom-entities.ts` is in the frontend (unverified scope). Extend only on request; not a hardcoding defect.

### DYN-31 Dynamic already (no action): KPI, recruitment pipeline, offboarding checklist  [info]
- KPI grade bands/multipliers and penalty rules: DB per company with effective_start. Pipeline stages and stage rules/actors: DB (`pipeline_stages` kinds start/normal/interview/offer/hired/rejected). Offboarding tasks: `offboarding_task_templates`. Remaining hardcoded bits are presentation: `RATING_LABEL` 1-5 and the "/ 5" display (components/app/recruitment-meta.ts:42, (admin)/admin/recruitment/interviews/page.tsx:81, pipeline/[id]/page.tsx:129), KPI cycle status/period labels (lib/kpi-meta.ts:1-26). KEEP.

---

## 6. Enums and labels

### DYN-32 Label maps duplicated, and Indonesian text frozen into stored data  [P3]
- ~15 TS meta files map backend codes to labels (bonus-meta.ts, kpi-meta.ts, contract-meta.ts, discipline-meta.ts, offboarding-meta.ts, loan-meta.ts, attendance-meta.ts, recruitment-meta.ts, lib/approvals.ts:26 KIND_LABEL, lib/leave-types.ts). Two are identical duplicates: `DISCIPLINE_PENALTY_LABEL` (lib/kpi-meta.ts:26) and `DISCIPLINE_KIND` (components/app/discipline-meta.ts:1). Backend also embeds labels: SQL `CASE er.type WHEN 'overtime' THEN 'Lembur' ...` (handlers_approvals.go:29), approvals SQL building `label`, and engine anomaly descriptions are persisted into `payroll_items.result_snapshot` in Indonesian (engine.go:22,...: "Gaji diprorata %d/%d hari kerja"), so history cannot be re-rendered in another wording.
- Recommendation: given Indonesian-only (DYN-19) keep labels, but (a) dedupe the two discipline maps, (b) store anomaly `code` + structured params in the snapshot and render text in the UI (S, good for tests), (c) unknown values already fall back to neutral badges (project standard) - verify each meta file does. No i18n framework.

---

## 7. Frontend

### DYN-33 Rates tab shows literals that look like live configuration  [P1, S]
- `components/app/settings/rates-tab.tsx:49,76` prints "Rp 10.042.300 / bulan" and "Rp 12.000.000 / bulan" as static JSX; lines 127-159 hardcode the five Pasal 17 brackets; line 108 and 208 hardcode biaya jabatan and 500,000/6,000,000; TER/PTKP lists (:172-192) likewise. These come from the same numbers the admin can now edit in `bpjs.*` settings, so after a ceiling change the screen displays the old ceiling while payroll uses the new one.
- Recommendation: render from `/api/settings` (BPJS) and a read endpoint for the tax rule set (DYN-01) with its `effective_from` and version label; this tab becomes the read-only (or, with `tax.rules.manage`, editable) view. Until then label it "referensi" with the date.

### DYN-34 Colour tokens, `any`, API base  [P3, S]
- Raw palette classes instead of theme tokens: `bg-sky-50 text-sky-700 border-sky-200` (components/app/recruitment-meta.ts:10 BLUE; contract-meta.ts:10). Hex: only `#fff` x3 in components/app/logo.tsx:10-12 (acceptable inside an SVG mark). Project-standards: colours through tokens.
- `any`: `err: any` / `apiFetch<any>` in app/(portal)/portal/leave/page.tsx:53,84,101 and app/(admin)/admin/employee-sync/page.tsx:43,50,62,70 (7 occurrences; violates "no any").
- `API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8088"` (lib/api.ts:1) while the backend defaults to `PORT` 8080 (cmd/api/main.go): the fallbacks disagree, so a build without the env var calls the wrong port. Make the env var required at build (fail fast) rather than keeping a default.
- API paths as string literals across pages (`/api/portal/payslips`, ...): KEEP; a typed client would be speculative.

### DYN-35 Lists the UI hardcodes but the backend owns  [P2, S]
- PTKP options in the simulator (simulation/page.tsx:41) - should come from the PTKP rule set (DYN-03). Obligation days (DYN-07). `GENDER_LABEL`, `PERIOD_TYPE` etc. are small closed enums: KEEP.

---

## 8. Dev and demo leftovers that would be wrong in production

### DYN-36 Demo users seeded by a migration; demo defaults on in start.sh  [P0, S]
- `backend/migrations/002_seed_data.sql:20-27` creates six users (admin@payroll.com, hr@..., finance@..., supervisor@..., employee@..., joko@...) with a shared known password hash, plus company `20000000-...-001` and fixed UUIDs. Anything that applies the migration folder to a real database creates these accounts (start.sh:30 does exactly that). `start.sh:23` defaults `DEMO_PASSWORD_LOGIN` to `true`; backend accepts the literal `"password123"` for any account when the flag is on (handlers.go:94, handlers_password.go:47). main.go refuses the flag under `APP_ENV=production` (good) but the seeded users and the other defaults remain. Frontend: `DEMO_PASSWORD = "password123"` and the account list in app/login/page.tsx:14-20 (shown only when `NEXT_PUBLIC_DEMO_LOGIN=true`).
- Recommendation: split migrations into schema-only and `seeds/dev/`; production bootstrap = a one-time `create-admin` command with a generated password, forced change on first login. Reference data (leave types, KPI scales, pipeline stages, roles) via an idempotent `seed-reference` per company created. start.sh keeps the demo flag but prints a warning; default it to `false` and make demo an explicit `make demo`.

### DYN-37 Encryption key and DB URL fallbacks  [P0, S]
- `backend/internal/infrastructure/security/crypto.go:15-20`: if `DATA_ENCRYPTION_KEY` is not exactly 32 bytes the key silently becomes `"12345678901234567890123456789012"`. NIK/KK are encrypted with it and `Hash()` uses it for lookup digests. Unlike JWT_SECRET, there is no production guard (compare main.go:26-33). A production deploy that forgets the variable stores personal data under a publicly known key.
- `cmd/api/main.go:15-17`: default `DATABASE_URL` = `postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable`; no production requirement.
- Recommendation: in production (`APP_ENV=production`) refuse to start without `DATA_ENCRYPTION_KEY` and `DATABASE_URL`, log a warning in development; same pattern already used for JWT_SECRET. Key rotation procedure to `CLAUDE.md`.

### DYN-38 Mock code paths and junk data  [P1/P3]
- `infrastructure/syncadapter/adapter.go:190-215` `ApiEmployeeSource.FetchEmployees` returns hardcoded fake employees (EMP-101 "Bambang Prakoso", salary 9,500,000) as a "stub" - if enabled in a tenant it imports fabricated people with salaries. Disable behind the dev flag or return a not-configured error [P1, S].
- Bupot/BPJS export mocks: see DYN-12.
- DB contains test data: pay_component `TES`/"tes" (default 10000), duplicate components, 16 components in dev DB; ensure these are only in dev DB, not in any migration (they are not in 002_seed_data.sql from my grep; they came from manual use) [P3].
- `seeds/*.py|sql` (demo_all.py, massive_2_years.sql, ...) are dev tools: keep out of the production image (Dockerfile COPY check recommended; unverified).
- Frontend sample text/CSV (`employee-sync/page.tsx:80`) and `PT Contoh Perusahaan` sample merge values (letter/kinds.go:107) are samples; fine.

---

## 9. Proposed configuration architecture

Three mechanisms, nothing else. Everything below stays inside the existing patterns (Go + Postgres, audit trail, permission enum).

**A. Versioned statutory rule sets (global, effective-dated, immutable once used)**
- Table `rule_sets(id, kind, version_label, effective_from, payload jsonb, created_by, created_at)`, `UNIQUE(kind, effective_from)`; kinds: `pph21_ter`, `pph21_pasal17`, `ptkp`, `biaya_jabatan`, `bpjs` (rates + ceilings + JKK class table), optional `ump`. Payload validated by a Go struct per kind (non-overlapping tiers, rates 0-100, required PTKP statuses).
- Immutability: rows referenced by a `payroll_items`/run cannot be updated or deleted (trigger); a correction is a new row with a later `effective_from`. Engine resolves by period end date and writes `result_snapshot.rules = {kind: id}` + `payroll_runs.rules_version` for recalculation and audit. Missing rule or unknown PTKP = critical anomaly that blocks lock (DYN-01/03).
- Editing: new permission `tax.rules.manage` (platform tax admin), API with dry-run diff, audited. This replaces `bpjs.*` rate keys, `ter_rates`, `pph21_brackets`, `ptkp_values`, `bpjs_rules`, `tax_rules`. Severance and overtime boundary tables stay in Go with a `RuleVersion` string (regulation changes are rare; DYN-06).

**B. Company settings with schema (existing mechanism, finished)**
- Keep `company_settings` + `Definitions`. Add: `LegalMin/LegalMax` bounds (DYN-09), a consumer test (DYN-07), an `effective_from` only for the few keys that feed money across periods (`payroll.*divisor*`, `loan.max_deduction_percent`) - others apply "from now". New keys only where the business has a real choice: `payroll.work_week_days`, `payroll.daily_rate_basis`, `security.session_hours`, `security.max_failed_logins`, `bpjs.jkk_risk_class`, `companies.timezone` (column).
- Company-owned rows rather than settings when the value is a list: `payroll_bank_accounts`, `gl_account_map` (DYN-11), loan products (exists).

**C. Lookup/sequence tables for identity and numbering**
- `document_number_formats` + `document_sequences` (DYN-23), `companies.logo`, public branding endpoint (DYN-21/22). Pay component `engine_role` and `leave_types.is_annual` are columns on existing tables (DYN-13/14), not new mechanisms.
- Approvals: extend the existing `approval_workflows` instead of a new engine (DYN-26).

**Explicitly KEEP hardcoded (decided, to avoid over-engineering):** PKP rounding to 1000, December reconciliation month, calendar fiscal year, IDR/id-ID/WIB-default locale, pagination 25/50/100, numeric sanity ceiling, bank file layouts, letter kinds + merge fields, menu tree and permission catalogue (code), status badge label maps, API path strings, severance table (versioned in Go), password complexity rule, file naming for agency exports.

### Roadmap

| Order | Items | Why first | Effort |
|---|---|---|---|
| 1 (do now, no design needed) | DYN-10 remove salary fallback; DYN-37 production guards for encryption key and DB URL; DYN-36 split demo seeds/bootstrap; DYN-38 disable stub adapter; DYN-12 remove fabricated bupot/BPJS data | Fabricated money, known key, known accounts | S each, ~3 days total |
| 2 | DYN-03 unknown PTKP anomaly + single resolver; DYN-01 part 1: fail loudly on empty tiers, store rule ids in snapshot | Stops silent wrong tax before the schema work | S-M |
| 3 | Mechanism A: DYN-01/02/04 versioned rule sets, `tax.rules.manage`, DYN-33 rates tab reads API | Core regulatory risk (yearly ceilings, PMK changes) | L |
| 4 | DYN-07 dead settings (wire or delete), DYN-09 legal bounds, DYN-05 work week, DYN-08 daily-rate basis (after a Ruling) | Settings integrity | M |
| 5 | DYN-11 bank account + COA config, DYN-21 public branding, DYN-23 numbering | First real-tenant needs | M |
| 6 | DYN-26 approval chains for money/leave (after the owner decides thresholds), DYN-13 `engine_role`, DYN-14 leave policy | Business-driven | L |
| 7 | DYN-16/17 session + timezone, DYN-27 permission drift test, DYN-30/32/34/35 cleanups | Hygiene | S-M |

### Rulings to confirm with the owner (decisions only the user can make)
1. Ruling: daily-rate basis for unpaid leave/proration/absence (fixed 21 vs calendar workdays vs 173) - affects employee pay; cost if wrong: under/over-deduction in every period.
2. Ruling: should leave/overtime/reimbursement/loan approvals gain amount thresholds and multi-step chains, or stay a single permission-gated step - cost if wrong: building a workflow engine nobody uses.
3. Ruling: who may edit national tax/BPJS rule sets (a platform admin vs each company's Super Admin) - cost if wrong: one tenant changes a shared rule and alters others' calculations (rule sets are global in the proposal).
