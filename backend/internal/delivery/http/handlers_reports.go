package http

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/people"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

type reportRow struct {
	ItemID  string
	Ext     string
	Name    string
	PTKP    string
	NPWP    string
	BPJSTK  string
	BPJSKes string
	Calc    payroll.CalculationResult
}

type reportPeriod struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Month  int    `json:"month"`
	Year   int    `json:"year"`
}

// loadReportRows reads the calculation snapshots of the latest run of a period.
func (s *Server) loadReportRows(companyID, periodID string) (reportPeriod, []reportRow, int, string) {
	var p reportPeriod
	err := s.DB.QueryRow(`SELECT id::text, name, status, month, year FROM payroll_periods WHERE id = $1::uuid AND company_id = $2`, periodID, companyID).
		Scan(&p.ID, &p.Name, &p.Status, &p.Month, &p.Year)
	if err == sql.ErrNoRows {
		return p, nil, http.StatusNotFound, "Periode payroll tidak ditemukan"
	}
	if err != nil {
		return p, nil, http.StatusBadRequest, "Periode tidak valid"
	}
	rows, err := s.DB.Query(`
		SELECT pi.id::text, es.employee_external_id, es.name, es.ptkp_status, COALESCE(es.npwp, ''),
		       COALESCE(es.bpjs_ketenagakerjaan_no, ''), COALESCE(es.bpjs_kesehatan_no, ''), pi.result_snapshot
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		WHERE pr.period_id = $1::uuid ORDER BY es.name`, periodID)
	if err != nil {
		return p, nil, http.StatusInternalServerError, "Gagal memuat hasil payroll"
	}
	defer rows.Close()
	var out []reportRow
	for rows.Next() {
		var r reportRow
		var raw []byte
		if err := rows.Scan(&r.ItemID, &r.Ext, &r.Name, &r.PTKP, &r.NPWP, &r.BPJSTK, &r.BPJSKes, &raw); err != nil {
			return p, nil, http.StatusInternalServerError, "Gagal memuat hasil payroll"
		}
		_ = json.Unmarshal(raw, &r.Calc)
		out = append(out, r)
	}
	return p, out, 0, ""
}

func npwpFor(r *http.Request, raw string) string {
	raw = security.Reveal(raw)
	if raw == "" {
		return ""
	}
	if principalFrom(r.Context()).Has(rbac.EmployeesSensitive) {
		return raw
	}
	return people.MaskTail(raw, 3)
}

func (s *Server) HandleTaxMonthly(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	period, rows, code, msg := s.loadReportRows(claims.CompanyID, r.URL.Query().Get("period"))
	if code != 0 {
		writeError(w, code, msg)
		return
	}
	var totalGross, totalTax int64
	items := make([]map[string]interface{}, 0, len(rows))
	for _, x := range rows {
		t := x.Calc.TaxResult
		totalGross += x.Calc.GrossIncome
		totalTax += t.TaxAmount
		items = append(items, map[string]interface{}{
			"item_id": x.ItemID, "employee_id": x.Ext, "name": x.Name, "npwp": npwpFor(r, x.NPWP), "has_npwp": x.NPWP != "",
			"ptkp_status": x.PTKP, "method": t.Method, "ter_category": t.TERCategory, "ter_rate": t.TERRate,
			"gross_income": x.Calc.GrossIncome, "tax_amount": t.TaxAmount, "surcharge": t.NonNPWPSurchargeAmount,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"period": period, "items": items, "total_gross": totalGross, "total_tax": totalTax,
		"final": period.Status == "locked" || period.Status == "paid",
	})
}

// csvSafe stops spreadsheet formula injection from names and other free text.
func csvSafe(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		_ = cw.Write(row)
	}
	cw.Flush()
}

func money(n int64) string { return strconv.FormatInt(n, 10) }

func (s *Server) HandleTaxExport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	period, rows, code, msg := s.loadReportRows(claims.CompanyID, r.URL.Query().Get("period"))
	if code != 0 {
		writeError(w, code, msg)
		return
	}
	out := make([][]string, 0, len(rows))
	for _, x := range rows {
		t := x.Calc.TaxResult
		out = append(out, []string{csvSafe(x.Ext), csvSafe(x.Name), csvSafe(npwpFor(r, x.NPWP)), x.PTKP, t.Method, t.TERCategory,
			strconv.FormatFloat(t.TERRate, 'f', -1, 64), money(x.Calc.GrossIncome), money(t.TaxAmount)})
	}
	RecordAuditLog(s.DB, claims.UserID, "EXPORT_TAX_REPORT", "PayrollPeriod", period.ID, map[string]interface{}{"rows": len(out)}, r.RemoteAddr)
	writeCSV(w, "pph21_"+period.ID+".csv",
		[]string{"ID Karyawan", "Nama", "NPWP", "PTKP", "Metode", "Kategori TER", "Tarif TER", "Penghasilan Bruto", "PPh 21"}, out)
}

func (s *Server) HandleTaxAnnual(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 2000 || year > 2100 {
		writeError(w, http.StatusBadRequest, "Tahun tidak valid")
		return
	}
	rows, err := s.DB.Query(`
		SELECT es.employee_external_id, es.name, pp.month, pi.gross_income, pi.pph21_amount
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pp.company_id = $1 AND pp.year = $2 AND pp.status IN ('locked', 'paid')
		ORDER BY es.name, pp.month`, claims.CompanyID, year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat rekap tahunan")
		return
	}
	defer rows.Close()

	type annual struct {
		ID, Name string
		Gross    [13]int64
		Tax      [13]int64
	}
	byEmp := map[string]*annual{}
	var order []string
	for rows.Next() {
		var ext, name string
		var month int
		var gross, tax int64
		if err := rows.Scan(&ext, &name, &month, &gross, &tax); err != nil {
			internalError(w, r, err)
			return
		}
		if month < 1 || month > 12 {
			continue
		}
		a, ok := byEmp[ext]
		if !ok {
			a = &annual{ID: ext, Name: name}
			byEmp[ext] = a
			order = append(order, ext)
		}
		a.Gross[month] = gross
		a.Tax[month] = tax
	}
	items := make([]map[string]interface{}, 0, len(order))
	var totalGross, totalTax int64
	for _, ext := range order {
		a := byEmp[ext]
		var g, t int64
		for m := 1; m <= 12; m++ {
			g += a.Gross[m]
			t += a.Tax[m]
		}
		totalGross += g
		totalTax += t
		items = append(items, map[string]interface{}{
			"employee_id": a.ID, "name": a.Name, "gross_by_month": a.Gross[1:], "tax_by_month": a.Tax[1:], "gross_total": g, "tax_total": t,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"year": year, "items": items, "total_gross": totalGross, "total_tax": totalTax})
}

func (s *Server) HandleBPJSReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	period, rows, code, msg := s.loadReportRows(claims.CompanyID, r.URL.Query().Get("period"))
	if code != 0 {
		writeError(w, code, msg)
		return
	}
	totals := map[string]int64{}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, x := range rows {
		b := x.Calc.BPJSResult
		for k, v := range map[string]int64{
			"jht_employee": b.JHTEmployee, "jht_employer": b.JHTEmployer, "jp_employee": b.JPEmployee, "jp_employer": b.JPEmployer,
			"jkm_employer": b.JKMEmployer, "jkk_employer": b.JKKEmployer, "kesehatan_employee": b.KesehatanEmployee, "kesehatan_employer": b.KesehatanEmployer,
		} {
			totals[k] += v
		}
		items = append(items, map[string]interface{}{
			"item_id": x.ItemID, "employee_id": x.Ext, "name": x.Name, "wage_base": b.WageBase,
			"jht_employee": b.JHTEmployee, "jht_employer": b.JHTEmployer, "jp_employee": b.JPEmployee, "jp_employer": b.JPEmployer,
			"jkm_employer": b.JKMEmployer, "jkk_employer": b.JKKEmployer,
			"kesehatan_employee": b.KesehatanEmployee, "kesehatan_employer": b.KesehatanEmployer,
			"total_employee": b.TotalEmployeeDeduction, "total_employer": b.TotalEmployerContribution,
		})
	}
	var totalEmployee, totalEmployer int64
	for _, x := range rows {
		totalEmployee += x.Calc.BPJSResult.TotalEmployeeDeduction
		totalEmployer += x.Calc.BPJSResult.TotalEmployerContribution
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"period": period, "items": items, "totals": totals, "total_employee": totalEmployee, "total_employer": totalEmployer,
		"final": period.Status == "locked" || period.Status == "paid",
	})
}

func (s *Server) HandleBPJSExport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	period, rows, code, msg := s.loadReportRows(claims.CompanyID, r.URL.Query().Get("period"))
	if code != 0 {
		writeError(w, code, msg)
		return
	}
	out := make([][]string, 0, len(rows))
	for _, x := range rows {
		b := x.Calc.BPJSResult
		out = append(out, []string{csvSafe(x.Ext), csvSafe(x.Name), money(b.WageBase),
			money(b.JHTEmployee), money(b.JHTEmployer), money(b.JPEmployee), money(b.JPEmployer),
			money(b.JKMEmployer), money(b.JKKEmployer), money(b.KesehatanEmployee), money(b.KesehatanEmployer),
			money(b.TotalEmployeeDeduction), money(b.TotalEmployerContribution)})
	}
	RecordAuditLog(s.DB, claims.UserID, "EXPORT_BPJS_REPORT", "PayrollPeriod", period.ID, map[string]interface{}{"rows": len(out)}, r.RemoteAddr)
	writeCSV(w, "bpjs_"+period.ID+".csv",
		[]string{"ID Karyawan", "Nama", "Upah Dasar", "JHT Karyawan", "JHT Perusahaan", "JP Karyawan", "JP Perusahaan", "JKM", "JKK",
			"Kesehatan Karyawan", "Kesehatan Perusahaan", "Total Karyawan", "Total Perusahaan"}, out)
}
