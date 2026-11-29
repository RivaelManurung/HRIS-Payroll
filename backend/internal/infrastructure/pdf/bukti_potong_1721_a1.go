package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/jung-kurt/gofpdf"
)

// Form1721A1Data represents the required statutory fields for Form 1721-A1
type Form1721A1Data struct {
	TaxYear           int
	PeriodStartMonth  int
	PeriodEndMonth    int
	BupotNumber       string
	CompanyNPWP       string
	CompanyName       string
	CompanyAddress    string
	EmployeeNIK       string
	EmployeeNPWP      string
	EmployeeName      string
	EmployeeAddress   string
	Gender            string
	PTKPStatus        string
	JobTitle          string
	BaseSalary        int64
	Allowances        int64
	Overtime          int64
	InsuranceEmployer int64 // JKK, JKM, BPJS Kes employer
	BonusTHR          int64
	GrossIncome       int64
	OccupationalFee   int64 // Biaya Jabatan
	PensionDeduction  int64 // Iuran JHT + JP employee
	TotalDeductions   int64
	NetIncome         int64
	PTKPAmount        int64
	TaxableIncomePKP  int64
	AnnualPPh21Owed   int64
	PPh21Withheld     int64
	SignedCity        string
	SignedDate        string
	SignerName        string
	SignerNPWP        string
}

func fmtIDR(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var res []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			res = append(res, '.')
		}
		res = append(res, byte(c))
	}
	if neg {
		return "-" + string(res)
	}
	return string(res)
}

// GenerateForm1721A1 renders an official Indonesian Form 1721-A1 PDF
func GenerateForm1721A1(d Form1721A1Data) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.AddPage()

	// Outer border
	pdf.SetDrawColor(30, 41, 59)
	pdf.SetLineWidth(0.4)
	pdf.Rect(10, 10, 190, 277, "D")

	// 1. Header Box
	pdf.SetXY(12, 12)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(120, 5, "KEMENTERIAN KEUANGAN REPUBLIK INDONESIA", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(66, 5, "FORMULIR 1721 - A1", "", 1, "R", false, 0, "")

	pdf.SetX(12)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(120, 4, "DIREKTORAT JENDERAL PAJAK", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.CellFormat(66, 4, fmt.Sprintf("TAHUN PAJAK: %d", d.TaxYear), "", 1, "R", false, 0, "")

	pdf.SetX(12)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(186, 4, "BUKTI PEMOTONGAN PAJAK PENGHASILAN PASAL 21 BAGI PEGAWAI TETAP", "B", 1, "C", false, 0, "")

	pdf.Ln(2)

	// Nombor Bukti Potong & Masa
	pdf.SetFont("Arial", "", 8)
	pdf.SetX(12)
	pdf.CellFormat(35, 4.5, "Nomor Bukti Potong", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 4.5, ": "+d.BupotNumber, "", 0, "L", false, 0, "")
	pdf.CellFormat(35, 4.5, "Masa Perolehan", "", 0, "L", false, 0, "")
	pdf.CellFormat(55, 4.5, fmt.Sprintf(": %02d - %02d", d.PeriodStartMonth, d.PeriodEndMonth), "", 1, "L", false, 0, "")

	// 2. Identitas Pemotong
	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(241, 245, 249) // slate-100
	pdf.CellFormat(190, 4.5, " A. IDENTITAS PEMOTONG PAJAK", "TB", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.SetX(12)
	pdf.CellFormat(35, 4, "1. NPWP Pemotong", "", 0, "L", false, 0, "")
	pdf.CellFormat(150, 4, ": "+d.CompanyNPWP, "", 1, "L", false, 0, "")
	pdf.SetX(12)
	pdf.CellFormat(35, 4, "2. Nama Pemotong", "", 0, "L", false, 0, "")
	pdf.CellFormat(150, 4, ": "+d.CompanyName, "", 1, "L", false, 0, "")

	// 3. Identitas Penerima Penghasilan
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(190, 4.5, " B. IDENTITAS PENERIMA PENGHASILAN YANG DIPOTONG", "TB", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.SetX(12)
	pdf.CellFormat(35, 4, "1. NPWP / NIK", "", 0, "L", false, 0, "")
	pdf.CellFormat(70, 4, ": "+d.EmployeeNPWP+" / "+d.EmployeeNIK, "", 0, "L", false, 0, "")
	pdf.CellFormat(30, 4, "4. Status PTKP", "", 0, "L", false, 0, "")
	pdf.CellFormat(50, 4, ": "+d.PTKPStatus, "", 1, "L", false, 0, "")

	pdf.SetX(12)
	pdf.CellFormat(35, 4, "2. Nama Pegawai", "", 0, "L", false, 0, "")
	pdf.CellFormat(70, 4, ": "+d.EmployeeName, "", 0, "L", false, 0, "")
	pdf.CellFormat(30, 4, "5. Jenis Kelamin", "", 0, "L", false, 0, "")
	pdf.CellFormat(50, 4, ": "+d.Gender, "", 1, "L", false, 0, "")

	pdf.SetX(12)
	pdf.CellFormat(35, 4, "3. Nama Jabatan", "", 0, "L", false, 0, "")
	pdf.CellFormat(150, 4, ": "+d.JobTitle, "", 1, "L", false, 0, "")

	// 4. Rincian Penghasilan dan Perhitungan PPh 21
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(190, 4.5, " C. RINCIAN PENGHASILAN DAN PENGHITUNGAN PPh PASAL 21", "TB", 1, "L", true, 0, "")

	printRow := func(num, desc string, val int64, isBold bool) {
		if isBold {
			pdf.SetFont("Arial", "B", 8)
		} else {
			pdf.SetFont("Arial", "", 8)
		}
		pdf.SetX(12)
		pdf.CellFormat(8, 4.2, num, "", 0, "L", false, 0, "")
		pdf.CellFormat(130, 4.2, desc, "", 0, "L", false, 0, "")
		pdf.CellFormat(45, 4.2, fmtIDR(val), "", 1, "R", false, 0, "")
	}

	pdf.SetFont("Arial", "I", 8)
	pdf.SetX(12)
	pdf.CellFormat(185, 4, "Penghasilan Bruto:", "", 1, "L", false, 0, "")

	printRow("1.", "Gaji Pokok / Pensiun", d.BaseSalary, false)
	printRow("2.", "Tunjangan PPh", 0, false)
	printRow("3.", "Tunjangan Lainnya, Uang Lembur, dan sebagainya", d.Allowances+d.Overtime, false)
	printRow("4.", "Honorarium dan Imbalan Lain Sejenisnya", 0, false)
	printRow("5.", "Premi Asuransi yang dibayar Pemberi Kerja (JKK, JKM, Kes)", d.InsuranceEmployer, false)
	printRow("6.", "Penerimaan dalam bentuk Natura yang Dikenakan Pajak", 0, false)
	printRow("7.", "Tantiem, Bonus, Gratifikasi, Jasa Produksi dan THR", d.BonusTHR, false)
	printRow("8.", "Jumlah Penghasilan Bruto (1 s.d 7)", d.GrossIncome, true)

	pdf.SetFont("Arial", "I", 8)
	pdf.SetX(12)
	pdf.CellFormat(185, 4, "Pengurangan:", "", 1, "L", false, 0, "")

	printRow("9.", "Biaya Jabatan (5% dari Bruto, maks Rp 6.000.000 / thn)", d.OccupationalFee, false)
	printRow("10.", "Iuran Pensiun atau Iuran THT / JHT (yang dibayar Pegawai)", d.PensionDeduction, false)
	printRow("11.", "Jumlah Pengurangan (9 + 10)", d.TotalDeductions, true)

	pdf.SetFont("Arial", "I", 8)
	pdf.SetX(12)
	pdf.CellFormat(185, 4, "Penghitungan PPh Pasal 21:", "", 1, "L", false, 0, "")

	printRow("12.", "Jumlah Penghasilan Neto (8 - 11)", d.NetIncome, false)
	printRow("13.", "Penghasilan Neto Masa Sebelumnya", 0, false)
	printRow("14.", "Jumlah Penghasilan Neto Setahun / Disetahunkan", d.NetIncome, true)
	printRow("15.", "Penghasilan Tidak Kena Pajak (PTKP)", d.PTKPAmount, false)
	printRow("16.", "Penghasilan Kena Pajak (PKP) Setahun (14 - 15)", d.TaxableIncomePKP, true)
	printRow("17.", "PPh Pasal 21 Terutang atas PKP Setahun (Tarif Ps. 17)", d.AnnualPPh21Owed, true)
	printRow("18.", "PPh Pasal 21 yang telah Dipotong Masa Sebelumnya", 0, false)
	printRow("19.", "PPh Pasal 21 Terutang", d.AnnualPPh21Owed, true)
	printRow("20.", "PPh Pasal 21 dan PPh Pasal 26 yang Telah Dipotong & Dilunasi", d.PPh21Withheld, true)

	// 5. Tanda Tangan Pemotong
	pdf.Ln(2)
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(190, 4.5, " D. TANDA TANGAN PEMOTONG PAJAK", "TB", 1, "L", true, 0, "")

	if d.SignedCity == "" {
		d.SignedCity = "Jakarta"
	}
	if d.SignedDate == "" {
		d.SignedDate = time.Now().Format("02/01/2006")
	}

	pdf.SetFont("Arial", "", 8)
	pdf.SetX(125)
	pdf.CellFormat(65, 4, fmt.Sprintf("%s, %s", d.SignedCity, d.SignedDate), "", 1, "C", false, 0, "")
	pdf.SetX(125)
	pdf.CellFormat(65, 4, "Pemotong Pajak / Kuasa", "", 1, "C", false, 0, "")

	pdf.Ln(10) // Space for signature & stamp

	pdf.SetFont("Arial", "B", 8)
	pdf.SetX(125)
	name := d.SignerName
	if name == "" {
		name = d.CompanyName
	}
	pdf.CellFormat(65, 4, name, "B", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.SetX(125)
	npwp := d.SignerNPWP
	if npwp == "" {
		npwp = d.CompanyNPWP
	}
	pdf.CellFormat(65, 4, "NPWP: "+npwp, "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
