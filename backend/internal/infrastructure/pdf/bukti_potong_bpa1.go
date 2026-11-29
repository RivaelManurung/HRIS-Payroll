package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/jung-kurt/gofpdf"
)

// FormBPA1Data represents the fields for monthly PPh 21 Withholding Slip (Form 1721-VIII)
type FormBPA1Data struct {
	BupotNumber    string
	Month          int
	Year           int
	CompanyName    string
	CompanyNPWP    string
	CompanyAddress string
	EmployeeID     string
	EmployeeNIK    string
	EmployeeNPWP   string
	EmployeeName   string
	JobTitle       string
	PTKPStatus     string
	TERCategory    string
	TERRate        float64
	GrossIncome    int64
	TaxAmount      int64
	SignerName     string
	SignedCity     string
	SignedDate     string
}

// GenerateFormBPA1 renders the monthly PPh 21 withholding certificate (1721-VIII)
func GenerateFormBPA1(d FormBPA1Data) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	// Outer border
	pdf.SetDrawColor(30, 41, 59)
	pdf.SetLineWidth(0.4)
	pdf.Rect(15, 15, 180, 267, "D")

	// Header
	pdf.SetXY(18, 18)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(120, 5, "KEMENTERIAN KEUANGAN REPUBLIK INDONESIA", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(54, 5, "FORMULIR 1721 - VIII", "", 1, "R", false, 0, "")

	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(120, 4, "DIREKTORAT JENDERAL PAJAK", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(54, 4, fmt.Sprintf("MASA: %02d / %d", d.Month, d.Year), "", 1, "R", false, 0, "")

	pdf.SetX(18)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(174, 5, "BUKTI PEMOTONGAN PPh PASAL 21 BULANAN (BPA1 / TER)", "B", 1, "C", false, 0, "")

	pdf.Ln(3)

	// Nomor Bukti Potong
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetX(18)
	pdf.CellFormat(35, 5, "Nomor Bukti Potong", "", 0, "L", false, 0, "")
	pdf.CellFormat(139, 5, ": "+d.BupotNumber, "", 1, "L", false, 0, "")

	// 1. Identitas Pemotong
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetFillColor(241, 245, 249)
	pdf.CellFormat(180, 5, " A. IDENTITAS PEMOTONG PAJAK", "TB", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "", 8.5)
	pdf.SetX(18)
	pdf.CellFormat(35, 4.5, "NPWP Pemotong", "", 0, "L", false, 0, "")
	pdf.CellFormat(139, 4.5, ": "+d.CompanyNPWP, "", 1, "L", false, 0, "")
	pdf.SetX(18)
	pdf.CellFormat(35, 4.5, "Nama Pemotong", "", 0, "L", false, 0, "")
	pdf.CellFormat(139, 4.5, ": "+d.CompanyName, "", 1, "L", false, 0, "")

	// 2. Identitas Penerima
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(180, 5, " B. IDENTITAS PENERIMA PENGHASILAN", "TB", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "", 8.5)
	pdf.SetX(18)
	pdf.CellFormat(35, 4.5, "NIK / NPWP", "", 0, "L", false, 0, "")
	pdf.CellFormat(75, 4.5, ": "+d.EmployeeNIK+" / "+d.EmployeeNPWP, "", 0, "L", false, 0, "")
	pdf.CellFormat(25, 4.5, "Status PTKP", "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 4.5, ": "+d.PTKPStatus, "", 1, "L", false, 0, "")

	pdf.SetX(18)
	pdf.CellFormat(35, 4.5, "Nama Pegawai", "", 0, "L", false, 0, "")
	pdf.CellFormat(75, 4.5, ": "+d.EmployeeName, "", 0, "L", false, 0, "")
	pdf.CellFormat(25, 4.5, "Jabatan", "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 4.5, ": "+d.JobTitle, "", 1, "L", false, 0, "")

	// 3. Rincian Objek Pajak
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(180, 5, " C. RINCIAN PENGHASILAN DAN PEMOTONGAN PPh PASAL 21", "TB", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "B", 8)
	pdf.SetX(18)
	pdf.CellFormat(30, 6, "Kode Objek Pajak", "1", 0, "C", false, 0, "")
	pdf.CellFormat(60, 6, "Jumlah Bruto (Rp)", "1", 0, "C", false, 0, "")
	pdf.CellFormat(44, 6, "Tarif Efektif (TER)", "1", 0, "C", false, 0, "")
	pdf.CellFormat(40, 6, "PPh 21 Dipotong (Rp)", "1", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 8.5)
	pdf.SetX(18)
	pdf.CellFormat(30, 8, "21-100-01", "1", 0, "C", false, 0, "")
	pdf.CellFormat(60, 8, fmtIDR(d.GrossIncome), "1", 0, "R", false, 0, "")
	rateStr := fmt.Sprintf("Kategori %s (%.2f%%)", d.TERCategory, d.TERRate*100)
	if d.TERCategory == "" {
		rateStr = "Pasal 17"
	}
	pdf.CellFormat(44, 8, rateStr, "1", 0, "C", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(40, 8, fmtIDR(d.TaxAmount), "1", 1, "R", false, 0, "")

	// Penjelasan Regulasi
	pdf.Ln(4)
	pdf.SetFont("Arial", "I", 7.5)
	pdf.SetX(18)
	pdf.MultiCell(174, 3.8, "Dasar Hukum: PP No. 58 Tahun 2023 & Peraturan Menteri Keuangan No. 168 Tahun 2023 tentang Petunjuk Pelaksanaan Pemotongan Pajak atas Penghasilan Sehubungan dengan Pekerjaan, Jasa, atau Kegiatan Pribadi.", "", "L", false)

	// 4. Tanda Tangan
	pdf.Ln(10)
	pdf.SetFont("Arial", "", 8.5)
	if d.SignedCity == "" {
		d.SignedCity = "Jakarta"
	}
	if d.SignedDate == "" {
		d.SignedDate = time.Now().Format("02/01/2006")
	}

	pdf.SetX(120)
	pdf.CellFormat(70, 4.5, fmt.Sprintf("%s, %s", d.SignedCity, d.SignedDate), "", 1, "C", false, 0, "")
	pdf.SetX(120)
	pdf.CellFormat(70, 4.5, "Pemotong Pajak", "", 1, "C", false, 0, "")

	pdf.Ln(14)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetX(120)
	name := d.SignerName
	if name == "" {
		name = d.CompanyName
	}
	pdf.CellFormat(70, 4.5, name, "B", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.SetX(120)
	pdf.CellFormat(70, 4, "NPWP: "+d.CompanyNPWP, "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
