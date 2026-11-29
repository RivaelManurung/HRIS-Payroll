package pdf

import (
	"bytes"
	"fmt"

	"github.com/jung-kurt/gofpdf"
)

// GenerateReportPDF generates a clean tabular PDF report
func GenerateReportPDF(title string, companyName string, columns []string, rows [][]string) ([]byte, error) {
	// Use landscape for wide tables (>4 columns)
	orientation := "P"
	pageWidth := 210.0
	margin := 15.0
	if len(columns) > 4 {
		orientation = "L"
		pageWidth = 297.0
	}

	pdf := gofpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(margin, margin, margin)
	pdf.AddPage()

	usableWidth := pageWidth - (2 * margin)

	// Header
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(usableWidth, 7, companyName, "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 11)
	pdf.CellFormat(usableWidth, 6, title, "", 1, "L", false, 0, "")
	pdf.SetDrawColor(200, 205, 215)
	pdf.SetLineWidth(0.4)
	pdf.Line(margin, pdf.GetY()+2, margin+usableWidth, pdf.GetY()+2)
	pdf.Ln(4)

	colWidth := usableWidth / float64(len(columns))

	// Table Header
	pdf.SetFillColor(240, 243, 248)
	pdf.SetTextColor(30, 41, 59)
	pdf.SetFont("Arial", "B", 8.5)
	for _, col := range columns {
		pdf.CellFormat(colWidth, 7, col, "1", 0, "C", true, 0, "")
	}
	pdf.Ln(-1)

	// Table Body
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(51, 65, 85)

	fill := false
	for _, row := range rows {
		if pdf.GetY() > 180 && orientation == "L" {
			pdf.AddPage()
			// repeat header
			pdf.SetFillColor(240, 243, 248)
			pdf.SetFont("Arial", "B", 8.5)
			for _, col := range columns {
				pdf.CellFormat(colWidth, 7, col, "1", 0, "C", true, 0, "")
			}
			pdf.Ln(-1)
			pdf.SetFont("Arial", "", 8)
		}

		if fill {
			pdf.SetFillColor(248, 250, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}

		for _, cell := range row {
			// truncate cell text if too long
			cellText := cell
			if len(cellText) > 28 {
				cellText = cellText[:25] + "..."
			}
			pdf.CellFormat(colWidth, 6, cellText, "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		fill = !fill
	}

	// Footer page number
	pdf.SetY(-12)
	pdf.SetFont("Arial", "I", 7.5)
	pdf.SetTextColor(140, 150, 165)
	pdf.CellFormat(usableWidth, 6, fmt.Sprintf("Dokumen dicetak otomatis oleh Sistem Payroll - Halaman %d", pdf.PageNo()), "", 0, "R", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
