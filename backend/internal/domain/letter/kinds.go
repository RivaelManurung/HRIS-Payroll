package letter

import "errors"

// Kind describes one document type a tenant can customise: which merge fields it offers and who may generate it.
type Kind struct {
	Label       string
	Fields      []string
	Permission  string // permission needed to generate the document, mirrored by the route guard
	DefaultBody string
}

var Kinds = map[string]Kind{
	"offer_letter": {
		Label:      "Surat penawaran kerja",
		Fields:     []string{"nomor_surat", "tanggal_surat", "nama", "posisi", "departemen", "gaji", "gaji_terbilang", "tanggal_mulai", "batas_jawab", "perusahaan"},
		Permission: "recruitment.view",
		DefaultBody: `SURAT PENAWARAN KERJA

Dengan hormat,

Berdasarkan hasil rangkaian proses seleksi yang telah Saudara/i ikuti, dengan ini manajemen {{perusahaan}} menyampaikan penawaran kerja untuk bergabung bersama kami dengan rincian sebagai berikut:

Posisi / Jabatan: {{posisi}}
Departemen: {{departemen}}
Gaji Pokok: {{gaji}} ({{gaji_terbilang}} rupiah)
Tanggal Mulai: {{tanggal_mulai}}
Batas Konfirmasi: {{batas_jawab}}

Ketentuan mengenai hak, kewajiban, tunjangan, dan tata tertib lainnya akan diatur secara lengkap dalam Perjanjian Kerja dan Peraturan Perusahaan.

Mohon konfirmasi penerimaan penawaran ini paling lambat sebelum batas waktu konfirmasi yang telah ditentukan.

Demikian surat penawaran ini kami sampaikan. Atas perhatian dan kerja samanya, kami ucapkan terima kasih.`,
	},
	"warning_letter": {
		Label:      "Surat peringatan",
		Fields:     []string{"nomor_surat", "tanggal_surat", "nama", "id_karyawan", "jabatan", "jenis_tindakan", "tanggal_terbit", "berlaku_sampai", "pelanggaran", "perusahaan"},
		Permission: "ir.view",
		DefaultBody: `SURAT PERINGATAN KARYAWAN

Yang bertanda tangan di bawah ini menerangkan bahwa:

Nama: {{nama}}
ID Karyawan: {{id_karyawan}}
Jabatan: {{jabatan}}
Perusahaan: {{perusahaan}}
Tindakan: {{jenis_tindakan}}
Masa Berlaku: {{tanggal_terbit}} s/d {{berlaku_sampai}}
Atas pelanggaran: {{pelanggaran}}

Sehubungan dengan tindakan pelanggaran tata tertib tersebut, perusahaan memberikan sanksi berupa {{jenis_tindakan}} yang berlaku terhitung sejak {{tanggal_terbit}} sampai dengan {{berlaku_sampai}}. Apabila dalam masa berlaku surat ini Saudara/i kembali melakukan pelanggaran, maka perusahaan akan memberikan sanksi yang lebih berat sesuai peraturan yang berlaku.

Demikian surat peringatan ini diterbitkan untuk menjadi perhatian dan bahan evaluasi.`,
	},
	"employment_certificate": {
		Label:      "Surat keterangan kerja",
		Fields:     []string{"nomor_surat", "tanggal_surat", "nama", "id_karyawan", "jabatan", "departemen", "tanggal_masuk", "status_kerja", "perusahaan"},
		Permission: "employees.manage",
		DefaultBody: `SURAT KETERANGAN KERJA

Yang bertanda tangan di bawah ini menerangkan bahwa:

Nama: {{nama}}
ID Karyawan: {{id_karyawan}}
Jabatan: {{jabatan}}
Departemen: {{departemen}}
Perusahaan: {{perusahaan}}
Status Kerja: {{status_kerja}}
Masa Kerja: Terhitung sejak {{tanggal_masuk}} sampai surat ini diterbitkan

Adalah benar merupakan karyawan pada {{perusahaan}} yang selama masa kerjanya telah menunjukkan integritas dan dedikasi yang baik bagi kemajuan perusahaan.

Demikian surat keterangan ini dibuat dengan sebenarnya agar dapat dipergunakan sebagaimana mestinya.`,
	},
}

// ValidateBody refuses an empty body or any merge field the kind does not provide.
func ValidateBody(kind, body string) error {
	k, ok := Kinds[kind]
	if !ok {
		return errors.New("Jenis dokumen tidak dikenal")
	}
	if len(trim(body)) == 0 || len(body) > 8000 {
		return errors.New("Isi surat wajib diisi (maksimal 8.000 karakter)")
	}
	vars := map[string]string{}
	for _, f := range k.Fields {
		vars[f] = ""
	}
	_, err := Render(body, vars)
	return err
}

func trim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\t' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

var sampleValues = map[string]string{
	"nomor_surat": "CONTOH/2026/0001", "tanggal_surat": "1 Januari 2026", "nama": "Nama Contoh", "posisi": "Software Engineer", "departemen": "Engineering",
	"gaji": "Rp 15.000.000", "gaji_terbilang": "lima belas juta", "tanggal_mulai": "1 Februari 2026", "batas_jawab": "8 Januari 2026", "perusahaan": "PT Contoh Perusahaan",
	"id_karyawan": "EMP-000", "jabatan": "Staf", "jenis_tindakan": "Surat Peringatan 1", "tanggal_terbit": "1 Januari 2026", "berlaku_sampai": "1 Juli 2026",
	"pelanggaran": "Contoh uraian pelanggaran", "tanggal_masuk": "1 Januari 2024", "status_kerja": "karyawan tetap (PKWTT)",
}

// Samples gives every merge field of a kind a realistic placeholder value, for test prints.
func Samples(kind string) map[string]string {
	out := map[string]string{}
	for _, f := range Kinds[kind].Fields {
		out[f] = sampleValues[f]
	}
	return out
}
