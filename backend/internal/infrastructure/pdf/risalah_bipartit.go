package pdf

import (
	"bytes"
	"fmt"

	"github.com/jung-kurt/gofpdf"
)

type BipartiteRisalahData struct {
	CaseNumber      string
	MeetingDate     string
	Agenda          string
	CompanyName     string
	CompanyAddress  string
	EmployerReps    string
	EmployeeReps    string
	EmployeeID      string
	EmployeeName    string
	DisputeType     string
	Summary         string
	AgreementStatus string
	AgreementTerms  string
}

// GenerateRisalahBipartit generates official PDF minutes of bipartite negotiations (UU 2/2004)
func GenerateRisalahBipartit(d BipartiteRisalahData) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.AddPage()

	// Header / Kop
	pdf.SetFont("Arial", "B", 13)
	pdf.CellFormat(170, 6, d.CompanyName, "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(170, 5, d.CompanyAddress, "", 1, "C", false, 0, "")
	pdf.SetDrawColor(30, 41, 59)
	pdf.SetLineWidth(0.6)
	pdf.Line(20, 34, 190, 34)
	pdf.Ln(6)

	// Title
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(170, 6, "RISALAH PERUNDINGAN BIPARTIT", "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(170, 5, fmt.Sprintf("Nomor: %s", d.CaseNumber), "", 1, "C", false, 0, "")
	pdf.Ln(4)

	// Intro text
	pdf.SetFont("Arial", "", 10)
	intro := fmt.Sprintf("Pada hari ini, tanggal %s, telah dilaksanakan perundingan Bipartit penyelesaian perselisihan hubungan industrial bertempat di kantor %s, dengan rincian sebagai berikut:",
		d.MeetingDate, d.CompanyName)
	pdf.MultiCell(170, 5, intro, "", "L", false)
	pdf.Ln(3)

	// Parties
	rowItem := func(label, val string) {
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(55, 5, label, "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(5, 5, ":", "", 0, "L", false, 0, "")
		pdf.MultiCell(110, 5, val, "", "L", false)
	}

	rowItem("Jenis Perselisihan", fmt.Sprintf("%s (%s)", d.DisputeType, d.Agenda))
	rowItem("Perwakilan Pengusaha", d.EmployerReps)
	rowItem("Perwakilan Pekerja / Pekerja", fmt.Sprintf("%s - %s (%s)", d.EmployeeName, d.EmployeeReps, d.EmployeeID))
	pdf.Ln(3)

	// Pokok Masalah / Summary
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(170, 5, "I. POKOK PERSOALAN & PENDAPAT PARA PIHAK", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 9)
	pdf.MultiCell(170, 5, d.Summary, "", "L", false)
	pdf.Ln(3)

	// Hasil / Kesepakatan
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(170, 5, "II. KESIMPULAN & HASIL PERUNDINGAN", "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	statusText := "SEPAKAT / MENCAPAI KESEPAKATAN"
	if d.AgreementStatus == "tidak_sepakat" {
		statusText = "TIDAK SEPAKAT / DEADLOCK (Lanjut ke Mediasi Disnaker)"
	} else if d.AgreementStatus == "belum_sepakat" {
		statusText = "BELUM SEPAKAT (Akan dijadwalkan perundingan lanjutan)"
	}
	pdf.CellFormat(170, 5, fmt.Sprintf("Status Hasil: %s", statusText), "", 1, "L", false, 0, "")

	if d.AgreementTerms != "" {
		pdf.SetFont("Arial", "", 9)
		pdf.MultiCell(170, 5, fmt.Sprintf("Isi Kesepakatan / Catatan:\n%s", d.AgreementTerms), "", "L", false)
	}
	pdf.Ln(6)

	// Penutup
	pdf.SetFont("Arial", "", 9)
	pdf.MultiCell(170, 5, "Demikian Risalah Perundingan Bipartit ini dibuat dengan sebenarnya dalam rangkap secukupnya untuk dipergunakan sebagaimana mestinya sesuai ketentuan UU No. 2 Tahun 2004.", "", "L", false)
	pdf.Ln(10)

	// Signatures
	y := pdf.GetY()
	pdf.SetXY(20, y)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(80, 5, "Pihak Pengusaha,", "", 0, "C", false, 0, "")
	pdf.SetXY(110, y)
	pdf.CellFormat(80, 5, "Pihak Pekerja,", "", 1, "C", false, 0, "")

	pdf.Ln(18)
	y2 := pdf.GetY()
	pdf.SetXY(20, y2)
	pdf.CellFormat(80, 5, fmt.Sprintf("( %s )", d.EmployerReps), "", 0, "C", false, 0, "")
	pdf.SetXY(110, y2)
	empSign := d.EmployeeName
	if empSign == "" {
		empSign = d.EmployeeReps
	}
	pdf.CellFormat(80, 5, fmt.Sprintf("( %s )", empSign), "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
