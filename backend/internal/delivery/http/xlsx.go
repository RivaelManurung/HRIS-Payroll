package http

import (
	"net/http"
	"strconv"

	"github.com/xuri/excelize/v2"
)

// writeXLSX sends a one-sheet workbook. Numeric columns are stored as numbers; every other cell is stored as a string, so a value starting with "=" is never evaluated.
func writeXLSX(w http.ResponseWriter, filename, title string, columns []string, numeric []bool, rows [][]string) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Laporan"
	f.SetSheetName("Sheet1", sheet)
	header, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"0F172A"}, Pattern: 1}})
	right, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Horizontal: "right"}, NumFmt: 3})
	for i, c := range columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStr(sheet, cell, c)
		_ = f.SetCellStyle(sheet, cell, cell, header)
		_ = f.SetColWidth(sheet, string(rune('A'+i)), string(rune('A'+i)), 22)
	}
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			if c < len(numeric) && numeric[c] {
				if n, err := strconv.ParseFloat(v, 64); err == nil {
					_ = f.SetCellFloat(sheet, cell, n, -1, 64)
					_ = f.SetCellStyle(sheet, cell, cell, right)
					continue
				}
			}
			_ = f.SetCellStr(sheet, cell, v)
		}
	}
	_ = f.SetDocProps(&excelize.DocProperties{Title: title})
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return f.Write(w)
}
