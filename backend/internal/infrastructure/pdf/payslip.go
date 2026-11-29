package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/jung-kurt/gofpdf"
	"sistem-payroll/backend/internal/domain/payroll"
)

// PayslipData holds the snapshot data required to generate an official Indonesian employee payslip
type PayslipData struct {
	CompanyName   string
	PeriodName    string
	PayDate       string
	EmployeeName  string
	EmployeeID    string
	JobTitle      string
	Department    string
	PTKPStatus    string
	NPWP          string
	BankName      string
	BankAccountNo string
	Calculation   payroll.CalculationResult
}

// GeneratePayslipPDF renders a professional Indonesian payslip PDF in memory
func GeneratePayslipPDF(data PayslipData) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	// 1. Header
	pdf.SetFont("Arial", "B", 16)
	pdf.SetTextColor(30, 41, 59) // slate-800
	pdf.CellFormat(0, 8, data.CompanyName, "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(71, 85, 105) // slate-600
	pdf.CellFormat(0, 6, "SLIP GAJI KARYAWAN", "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(0, 5, fmt.Sprintf("Periode: %s | Tanggal Pembayaran: %s", data.PeriodName, data.PayDate), "", 1, "C", false, 0, "")
	pdf.Ln(4)

	// Divider line
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.5)
	pdf.Line(15, pdf.GetY(), 195, pdf.GetY())
	pdf.Ln(4)

	// 2. Employee Info Grid
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(51, 65, 85)

	leftX := 15.0
	rightX := 110.0

	// Row 1
	pdf.SetXY(leftX, pdf.GetY())
	pdf.CellFormat(30, 5, "Nama Karyawan", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 5, ": "+data.EmployeeName, "", 0, "L", false, 0, "")
	pdf.SetX(rightX)
	pdf.CellFormat(25, 5, "Status PTKP", "", 0, "L", false, 0, "")
	pdf.CellFormat(55, 5, ": "+data.PTKPStatus, "", 1, "L", false, 0, "")

	// Row 2
	pdf.SetX(leftX)
	pdf.CellFormat(30, 5, "ID Karyawan", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 5, ": "+data.EmployeeID, "", 0, "L", false, 0, "")
	pdf.SetX(rightX)
	pdf.CellFormat(25, 5, "NPWP", "", 0, "L", false, 0, "")
	pdf.CellFormat(55, 5, ": "+data.NPWP, "", 1, "L", false, 0, "")

	// Row 3
	pdf.SetX(leftX)
	pdf.CellFormat(30, 5, "Jabatan / Dept", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 5, fmt.Sprintf(": %s / %s", data.JobTitle, data.Department), "", 0, "L", false, 0, "")
	pdf.SetX(rightX)
	pdf.CellFormat(25, 5, "Bank / Rekening", "", 0, "L", false, 0, "")
	pdf.CellFormat(55, 5, fmt.Sprintf(": %s (%s)", data.BankName, data.BankAccountNo), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	// 3. Earnings & Deductions Tables (Side by Side)
	colW := 88.0
	gap := 4.0
	yStart := pdf.GetY()

	// Table Header
	pdf.SetFillColor(241, 245, 249) // slate-100
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(30, 41, 59)

	// Left: Penghasilan (Earnings)
	pdf.SetXY(leftX, yStart)
	pdf.CellFormat(colW, 6, "  PENGHASILAN (EARNINGS)", "1", 0, "L", true, 0, "")

	// Right: Potongan (Deductions)
	pdf.SetXY(leftX+colW+gap, yStart)
	pdf.CellFormat(colW, 6, "  POTONGAN (DEDUCTIONS)", "1", 1, "L", true, 0, "")

	// Rows
	pdf.SetFont("Arial", "", 8.5)
	rowY := pdf.GetY()

	drawRow := func(labelL string, valL int64, labelR string, valR int64) {
		pdf.SetXY(leftX, rowY)
		pdf.CellFormat(52, 5, "  "+labelL, "L", 0, "L", false, 0, "")
		pdf.CellFormat(36, 5, formatRupiah(valL)+"  ", "R", 0, "R", false, 0, "")

		pdf.SetXY(leftX+colW+gap, rowY)
		pdf.CellFormat(52, 5, "  "+labelR, "L", 0, "L", false, 0, "")
		pdf.CellFormat(36, 5, formatRupiah(valR)+"  ", "R", 1, "R", false, 0, "")
		rowY += 5
	}

	drawRow("Gaji Pokok", data.Calculation.BaseSalary, "PPh 21", data.Calculation.TaxResult.TaxAmount)
	drawRow("Tunjangan Tetap", data.Calculation.FixedAllowancesTotal, "BPJS Ketenagakerjaan (JHT)", data.Calculation.BPJSResult.JHTEmployee)
	drawRow("Tunjangan Variabel", data.Calculation.VariableAllowancesTotal, "BPJS Ketenagakerjaan (JP)", data.Calculation.BPJSResult.JPEmployee)
	drawRow("Uang Lembur (Overtime)", data.Calculation.OvertimeAmount, "BPJS Kesehatan", data.Calculation.BPJSResult.KesehatanEmployee)
	drawRow("Bonus / THR", data.Calculation.BonusAmount, "Potongan Cuti (Unpaid Leave)", data.Calculation.UnpaidLeaveDeduction)
	drawRow("Bonus Kinerja (KPI)", data.Calculation.KpiBonusAmount, "Cicilan Pinjaman", data.Calculation.LoanDeduction)
	drawRow("Reimbursement (Non-pajak)", data.Calculation.NonTaxableReimbursement, "Potongan Lainnya", data.Calculation.OtherDeductions)

	// Subtotals
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetFillColor(248, 250, 252)

	pdf.SetXY(leftX, rowY)
	pdf.CellFormat(52, 6, "  Total Bruto + Reimburse", "1", 0, "L", true, 0, "")
	pdf.CellFormat(36, 6, formatRupiah(data.Calculation.GrossIncome+data.Calculation.NonTaxableReimbursement)+"  ", "1", 0, "R", true, 0, "")

	pdf.SetXY(leftX+colW+gap, rowY)
	pdf.CellFormat(52, 6, "  Total Potongan", "1", 0, "L", true, 0, "")
	pdf.CellFormat(36, 6, formatRupiah(data.Calculation.TotalEmployeeDeductions)+"  ", "1", 1, "R", true, 0, "")
	pdf.Ln(6)

	// 4. NET PAY HIGHLIGHT BOX
	pdf.SetFillColor(238, 242, 255) // indigo-50
	pdf.SetDrawColor(99, 102, 241)  // indigo-500
	pdf.SetLineWidth(0.8)

	boxY := pdf.GetY()
	pdf.Rect(leftX, boxY, 180, 14, "DF")

	pdf.SetXY(leftX+6, boxY+3)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(49, 46, 129)
	pdf.CellFormat(70, 8, "GAJI BERSIH (TAKE HOME PAY)", "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(67, 56, 202)
	pdf.CellFormat(98, 8, formatRupiah(data.Calculation.NetIncome), "", 1, "R", false, 0, "")
	pdf.Ln(10)

	// 5. Employer Contribution Section (Transparency info)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 5, "* Iuran BPJS Dibayar Perusahaan (Benefit Perusahaan, tidak memotong gaji bersih):", "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 7.5)
	pdf.CellFormat(0, 4, fmt.Sprintf("JHT (3.7%%): %s | JP (2.0%%): %s | JKK (0.24%%): %s | JKM (0.3%%): %s | Kesehatan (4.0%%): %s | Total: %s",
		formatRupiah(data.Calculation.BPJSResult.JHTEmployer),
		formatRupiah(data.Calculation.BPJSResult.JPEmployer),
		formatRupiah(data.Calculation.BPJSResult.JKKEmployer),
		formatRupiah(data.Calculation.BPJSResult.JKMEmployer),
		formatRupiah(data.Calculation.BPJSResult.KesehatanEmployer),
		formatRupiah(data.Calculation.BPJSResult.TotalEmployerContribution),
	), "", 1, "L", false, 0, "")

	// 6. Footer Disclaimer & Timestamp
	pdf.Ln(10)
	pdf.SetFont("Arial", "I", 7.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(0, 4, "Dokumen ini dibuat otomatis secara digital oleh Sistem Payroll dan sah tanpa tanda tangan basah.", "", 1, "C", false, 0, "")
	pdf.CellFormat(0, 4, "Waktu Cetak: "+time.Now().Format("02/01/2006 15:04:05 MST"), "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatRupiah(val int64) string {
	if val < 0 {
		return "-Rp " + formatNumber(-val)
	}
	return "Rp " + formatNumber(val)
}

func formatNumber(val int64) string {
	s := fmt.Sprintf("%d", val)
	n := len(s)
	if n <= 3 {
		return s
	}
	rem := n % 3
	if rem == 0 {
		rem = 3
	}
	res := s[:rem]
	for i := rem; i < n; i += 3 {
		res += "." + s[i:i+3]
	}
	return res
}
