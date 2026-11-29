package docx

import (
	"bytes"
	"strings"
	"testing"
)

func TestGenerateAndExtractDocx(t *testing.T) {
	sampleText := `SURAT PERINGATAN

Yang bertanda tangan di bawah ini menerangkan bahwa:
Nama: [Nama Karyawan]
ID: [ID Karyawan]
Jabatan: [Jabatan]

Telah melakukan pelanggaran: [Uraian Pelanggaran]
Perusahaan: [Nama Perusahaan]`

	b, err := GenerateSampleDocx("warning_letter", sampleText)
	if err != nil {
		t.Fatalf("GenerateSampleDocx failed: %v", err)
	}
	if len(b) == 0 {
		t.Fatal("generated docx is empty")
	}

	extracted, err := ExtractText(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}

	if !strings.Contains(extracted, "SURAT PERINGATAN") {
		t.Errorf("extracted text does not contain title: %q", extracted)
	}
	if !strings.Contains(extracted, "[Nama Karyawan]") {
		t.Errorf("extracted text does not contain placeholder: %q", extracted)
	}

	fields := []string{"nomor_surat", "tanggal_surat", "nama", "id_karyawan", "jabatan", "jenis_tindakan", "tanggal_terbit", "berlaku_sampai", "pelanggaran", "perusahaan"}
	placeholders := DetectPlaceholders(extracted, fields)

	if len(placeholders) < 5 {
		t.Errorf("expected at least 5 placeholders, got %d: %+v", len(placeholders), placeholders)
	}

	// Verify suggestion mapping
	foundMap := make(map[string]string)
	for _, p := range placeholders {
		foundMap[p.Placeholder] = p.SuggestedField
	}

	if foundMap["[Nama Karyawan]"] != "nama" {
		t.Errorf("expected [Nama Karyawan] to map to 'nama', got %q", foundMap["[Nama Karyawan]"])
	}
	if foundMap["[ID Karyawan]"] != "id_karyawan" {
		t.Errorf("expected [ID Karyawan] to map to 'id_karyawan', got %q", foundMap["[ID Karyawan]"])
	}
	if foundMap["[Jabatan]"] != "jabatan" {
		t.Errorf("expected [Jabatan] to map to 'jabatan', got %q", foundMap["[Jabatan]"])
	}
	if foundMap["[Uraian Pelanggaran]"] != "pelanggaran" {
		t.Errorf("expected [Uraian Pelanggaran] to map to 'pelanggaran', got %q", foundMap["[Uraian Pelanggaran]"])
	}
	if foundMap["[Nama Perusahaan]"] != "perusahaan" {
		t.Errorf("expected [Nama Perusahaan] to map to 'perusahaan', got %q", foundMap["[Nama Perusahaan]"])
	}
}
