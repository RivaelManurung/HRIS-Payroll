package http

import (
	"net/http"
	"strings"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

var payrollRegisterColumns = []string{
	"ID Karyawan", "Nama", "Jabatan", "Departemen",
	"Gaji pokok", "Tunjangan tetap", "Tunjangan variabel", "Lembur", "Bonus dan THR", "Bonus KPI", "Penghasilan bruto",
	"BPJS karyawan", "PPh 21", "Cicilan pinjaman", "Cuti tidak berbayar", "Potongan lain", "Reimbursement", "Gaji bersih",
	"BPJS perusahaan",
}

const payrollRegisterTextCols = 4

// HandleExportPayrollRegister exports the latest run of a period, one row per employee plus a totals row.
func (s *Server) HandleExportPayrollRegister(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID, name, _, ok := s.periodGuard(w, r)
	if !ok {
		return
	}
	rows, err := s.DB.Query(`
		SELECT es.employee_external_id, es.name, COALESCE(es.job_title,''), COALESCE(es.department,''),
		       pi.base_salary, pi.fixed_allowances, pi.variable_allowances, pi.overtime_amount, pi.bonus_amount, pi.kpi_bonus_amount, pi.gross_income,
		       pi.bpjs_employee, pi.pph21_amount, pi.loan_deduction, pi.unpaid_leave_deduction, pi.other_deductions, pi.non_taxable_reimbursement, pi.net_income,
		       pi.bpjs_employer
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		WHERE pi.run_id = (SELECT id FROM payroll_runs WHERE period_id = $1::uuid ORDER BY run_at DESC LIMIT 1)
		ORDER BY es.name
		LIMIT $2`, periodID, maxPeriodItems)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	format := strings.ToLower(r.URL.Query().Get("format"))
	nums := len(payrollRegisterColumns) - payrollRegisterTextCols
	totals := make([]int64, nums)
	var out [][]string
	for rows.Next() {
		text := make([]string, payrollRegisterTextCols)
		vals := make([]int64, nums)
		dest := make([]any, 0, len(payrollRegisterColumns))
		for i := range text {
			dest = append(dest, &text[i])
		}
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			internalError(w, r, err)
			return
		}
		row := make([]string, 0, len(payrollRegisterColumns))
		for _, t := range text {
			if format != "xlsx" {
				t = csvSafe(t)
			}
			row = append(row, t)
		}
		for i, v := range vals {
			totals[i] += v
			row = append(row, money(v))
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	total := []string{"", "TOTAL", "", ""}
	for _, v := range totals {
		total = append(total, money(v))
	}
	out = append(out, total)

	RecordAuditLog(s.DB, claims.UserID, "EXPORT_REPORT", "Report", "payroll_register", map[string]any{"period_id": periodID, "rows": len(out) - 1, "format": map[bool]string{true: "xlsx", false: "csv"}[format == "xlsx"]}, r.RemoteAddr)

	file := "rincian-gaji-" + strings.ReplaceAll(strings.ToLower(name), " ", "-")
	if format == "xlsx" {
		numeric := make([]bool, len(payrollRegisterColumns))
		for i := payrollRegisterTextCols; i < len(numeric); i++ {
			numeric[i] = true
		}
		if err := writeXLSX(w, file+".xlsx", name, payrollRegisterColumns, numeric, out); err != nil {
			internalError(w, r, err)
		}
		return
	}
	writeCSV(w, file+".csv", payrollRegisterColumns, out)
}
