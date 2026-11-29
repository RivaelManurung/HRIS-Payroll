package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

type recapRow struct {
	EmployeeID        string  `json:"employee_id"`
	Name              string  `json:"name"`
	Department        string  `json:"department"`
	WorkDays          int     `json:"work_days"`
	PresentDays       int     `json:"present_days"`
	LateCount         int     `json:"late_count"`
	LateMinutes       int     `json:"late_minutes"`
	EarlyLeaveCount   int     `json:"early_leave_count"`
	EarlyLeaveMinutes int     `json:"early_leave_minutes"`
	AbsentDays        int     `json:"absent_days"`
	LeaveDays         int     `json:"leave_days"`
	OvertimeHours     float64 `json:"overtime_hours"`
	FlaggedCount      int     `json:"flagged_count"`
	EstimatedDeduct   *int64  `json:"estimated_deduction"`
	EstimatedAllow    *int64  `json:"estimated_allowance"`
}

type recapData struct {
	Month       string
	Integration bool
	Rows        []recapRow
	Departments []string
}

func (s *Server) countByEmployee(query string, args ...any) (map[string]float64, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var ext string
		var n float64
		if err := rows.Scan(&ext, &n); err != nil {
			return nil, err
		}
		out[ext] = n
	}
	return out, rows.Err()
}

// buildRecap computes the month for every active employee in the company, optionally limited to one department or a
// name/ID search. Every source is read once for the month.
var errBadMonth = errors.New("Bulan tidak valid (gunakan YYYY-MM)")

func (s *Server) buildRecap(companyID, month, department, term string) (recapData, error) {
	out := recapData{Month: month, Rows: []recapRow{}, Departments: []string{}}
	from, to, ok := monthRange(month)
	if !ok {
		return out, errBadMonth
	}
	m, err := s.loadMonthAttendance(companyID, "", from, to, nil)
	if err != nil {
		return out, err
	}
	out.Integration = m.Integration
	people, names, err := s.listActiveEmployees(companyID, to)
	if err != nil {
		return out, err
	}
	flagged, err := s.countByEmployee(`SELECT employee_external_id, COUNT(*)::float8 FROM attendance_records
		WHERE company_id = $1 AND work_date BETWEEN $2 AND $3 AND review_status = 'needs_review' GROUP BY 1`, companyID, from, to)
	if err != nil {
		return out, err
	}
	overtime, err := s.countByEmployee(`SELECT employee_external_id, COALESCE(SUM(hours), 0)::float8 FROM employee_requests
		WHERE company_id = $1 AND type = 'overtime' AND status = 'approved' AND request_date BETWEEN $2 AND $3 GROUP BY 1`, companyID, from, to)
	if err != nil {
		return out, err
	}
	var salaries map[string]int64
	if m.Integration {
		if salaries, _, err = salariesAt(s.DB, companyID, to, names); err != nil {
			return out, err
		}
	}
	seen := map[string]bool{}
	term = strings.ToLower(strings.TrimSpace(term))
	for _, p := range people {
		if p.Department != "" && !seen[p.Department] {
			seen[p.Department] = true
			out.Departments = append(out.Departments, p.Department)
		}
		if department != "" && p.Department != department {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(p.Name), term) && !strings.Contains(strings.ToLower(p.ID), term) {
			continue
		}
		sum := m.Summaries[p.ID]
		row := recapRow{EmployeeID: p.ID, Name: p.Name, Department: p.Department, WorkDays: sum.WorkDays, PresentDays: sum.PresentDays,
			LateCount: sum.LateCount, LateMinutes: sum.LateMinutes, EarlyLeaveCount: sum.EarlyCount, EarlyLeaveMinutes: sum.EarlyMinutes,
			AbsentDays: sum.AbsentDays, LeaveDays: sum.LeaveDays, OvertimeHours: overtime[p.ID], FlaggedCount: int(flagged[p.ID])}
		if m.Integration {
			snap := m.estimate(p.ID, salaries[p.ID])
			row.EstimatedDeduct, row.EstimatedAllow = &snap.DeductionTotal, &snap.AllowanceTotal
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

func (s *Server) recapMonth(r *http.Request, companyID string) string {
	if m := r.URL.Query().Get("month"); m != "" {
		return m
	}
	return businessDate(s.now(), s.companyZone(companyID)).Format("2006-01")
}

// HandleAttendanceRecap is HR's monthly view of everyone's attendance, paginated in memory because every row needs
// the month-wide counts anyway.
func (s *Server) HandleAttendanceRecap(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	q := r.URL.Query()
	data, err := s.buildRecap(claims.CompanyID, s.recapMonth(r, claims.CompanyID), q.Get("department"), q.Get("q"))
	if recapFailed(w, r, err) {
		return
	}
	page := pageOf(r, maxPageLimit)
	w.Header().Set("X-Total-Count", strconv.Itoa(len(data.Rows)))
	var totals recapRow
	for _, x := range data.Rows {
		totals.LateCount += x.LateCount
		totals.LateMinutes += x.LateMinutes
		totals.EarlyLeaveCount += x.EarlyLeaveCount
		totals.AbsentDays += x.AbsentDays
		totals.FlaggedCount += x.FlaggedCount
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"month": data.Month, "integration": data.Integration, "departments": data.Departments, "total": len(data.Rows),
		"totals": map[string]int{"late_count": totals.LateCount, "late_minutes": totals.LateMinutes, "early_leave_count": totals.EarlyLeaveCount,
			"absent_days": totals.AbsentDays, "flagged_count": totals.FlaggedCount},
		"items": pageSlice(data.Rows, page),
	})
}

func recapFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, errBadMonth):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		internalError(w, r, err)
	}
	return true
}

var recapColumns = []string{"ID Karyawan", "Nama", "Departemen", "Hari kerja", "Hadir", "Terlambat (kali)", "Terlambat (menit)", "Pulang cepat (kali)",
	"Pulang cepat (menit)", "Alpa", "Cuti", "Lembur (jam)", "Perlu ditinjau"}

func recapExportRows(data recapRow, integration bool) []string {
	row := []string{data.EmployeeID, data.Name, data.Department, strconv.Itoa(data.WorkDays), strconv.Itoa(data.PresentDays),
		strconv.Itoa(data.LateCount), strconv.Itoa(data.LateMinutes), strconv.Itoa(data.EarlyLeaveCount), strconv.Itoa(data.EarlyLeaveMinutes),
		strconv.Itoa(data.AbsentDays), strconv.Itoa(data.LeaveDays), strconv.FormatFloat(data.OvertimeHours, 'f', -1, 64), strconv.Itoa(data.FlaggedCount)}
	if integration && data.EstimatedDeduct != nil && data.EstimatedAllow != nil {
		row = append(row, strconv.FormatInt(*data.EstimatedDeduct, 10), strconv.FormatInt(*data.EstimatedAllow, 10))
	}
	return row
}

// HandleAttendanceRecapExport downloads the whole filtered month as CSV (default) or XLSX. It is audited like every
// report export; names and IDs are neutralised against spreadsheet formulas in CSV, and XLSX stores them as strings.
func (s *Server) HandleAttendanceRecapExport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	q := r.URL.Query()
	month := s.recapMonth(r, claims.CompanyID)
	data, err := s.buildRecap(claims.CompanyID, month, q.Get("department"), q.Get("q"))
	if recapFailed(w, r, err) {
		return
	}
	columns := append([]string{}, recapColumns...)
	numeric := []bool{false, false, false, true, true, true, true, true, true, true, true, true, true}
	if data.Integration {
		columns = append(columns, "Estimasi potongan (Rp)", "Estimasi tunjangan (Rp)")
		numeric = append(numeric, true, true)
	}
	format := strings.ToLower(q.Get("format"))
	rows := make([][]string, 0, len(data.Rows))
	for _, x := range data.Rows {
		row := recapExportRows(x, data.Integration)
		if format != "xlsx" {
			for i := 0; i < 3; i++ {
				row[i] = csvSafe(row[i])
			}
		}
		rows = append(rows, row)
	}
	RecordAuditLog(s.DB, claims.UserID, "EXPORT_REPORT", "Report", "attendance_recap", map[string]any{"rows": len(rows), "month": month, "format": map[bool]string{true: "xlsx", false: "csv"}[format == "xlsx"]}, r.RemoteAddr)
	if format == "xlsx" {
		if err := writeXLSX(w, "rekap-kehadiran-"+month+".xlsx", "Rekap kehadiran "+month, columns, numeric, rows); err != nil {
			internalError(w, r, err)
		}
		return
	}
	writeCSV(w, "rekap-kehadiran-"+month+".csv", columns, rows)
}

// portalMonthSummary is the employee's own month. The estimate is shown only when the integration is on.
func (s *Server) portalMonthSummary(claims *auth.Claims, from, to time.Time) (map[string]any, error) {
	if claims.EmployeeExternalID == "" {
		return nil, nil // an empty id would mean "everyone" to the loaders
	}
	m, err := s.loadMonthAttendance(claims.CompanyID, claims.EmployeeExternalID, from, to, nil)
	if err != nil {
		return nil, err
	}
	sum := m.Summaries[claims.EmployeeExternalID]
	out := map[string]any{"work_days": sum.WorkDays, "present_days": sum.PresentDays, "late_count": sum.LateCount, "late_minutes": sum.LateMinutes,
		"early_leave_count": sum.EarlyCount, "early_leave_minutes": sum.EarlyMinutes, "absent_days": sum.AbsentDays, "leave_days": sum.LeaveDays,
		"integration": m.Integration}
	if m.Integration {
		var salary int64
		if err := scanOptional(s.DB.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2
			AND effective_start_date <= $3 ORDER BY effective_start_date DESC LIMIT 1`, claims.CompanyID, claims.EmployeeExternalID, to), &salary); err != nil {
			return nil, err
		}
		snap := m.estimate(claims.EmployeeExternalID, salary)
		out["estimated_deduction"], out["estimated_allowance"] = snap.DeductionTotal, snap.AllowanceTotal
	}
	return out, nil
}
