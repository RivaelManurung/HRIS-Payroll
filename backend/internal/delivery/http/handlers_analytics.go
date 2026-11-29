package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/pdf"
)

type reportTable struct {
	Title   string          `json:"title"`
	Columns []string        `json:"columns"`
	Numeric []bool          `json:"numeric"`
	Rows    [][]string      `json:"rows"`
	Filter  map[string]bool `json:"-"`
}

// runReport executes a query whose columns are all scanned as text; numericCols marks right-aligned money/count columns.
func (s *Server) runReport(title string, columns []string, numeric []bool, query string, args ...any) (reportTable, error) {
	t := reportTable{Title: title, Columns: columns, Numeric: numeric, Rows: [][]string{}}
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		cells := make([]string, len(columns))
		ptrs := make([]any, len(columns))
		for i := range cells {
			ptrs[i] = &cells[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return t, err
		}
		t.Rows = append(t.Rows, cells)
	}
	return t, rows.Err()
}

// reportScreenRows caps the on-screen report when the client sends no limit.
const reportScreenRows = 1000

var reportKinds = map[string]bool{"headcount": true, "turnover": true, "payroll-cost": true, "leave": true, "contracts": true, "attendance": true}

// HandleReport serves one report as JSON, or as an audited CSV/XLSX/PDF with ?format=csv|xlsx|pdf.
func (s *Server) HandleReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	pr := principalFrom(r.Context())
	kind := chi.URLParam(r, "kind")
	if !reportKinds[kind] {
		writeError(w, http.StatusNotFound, "Laporan tidak dikenal")
		return
	}
	format := r.URL.Query().Get("format")
	asCSV := format == "csv"
	asXLSX := format == "xlsx"
	asPDF := format == "pdf"
	if (asCSV || asXLSX || asPDF) && !pr.Has(rbac.ReportsExport) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak mengekspor laporan")
		return
	}
	if kind == "payroll-cost" && !pr.Has(rbac.PayrollView) {
		writeError(w, http.StatusForbidden, "Laporan biaya tenaga kerja memerlukan akses payroll")
		return
	}

	company := claims.CompanyID
	now := businessDate(s.now(), s.companyZone(claims.CompanyID))
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 2000 || year > 2100 {
		year = now.Year()
	}
	var t reportTable
	switch kind {
	case "headcount":
		t, err = s.runReport("Headcount per departemen", []string{"Departemen", "Aktif", "Tetap", "Kontrak", "Lainnya"}, []bool{false, true, true, true, true},
			`SELECT COALESCE(NULLIF(department, ''), 'Tanpa departemen'), COUNT(*)::text,
			        COUNT(*) FILTER (WHERE employment_status = 'permanent')::text,
			        COUNT(*) FILTER (WHERE employment_status = 'contract')::text,
			        COUNT(*) FILTER (WHERE employment_status NOT IN ('permanent', 'contract'))::text
			 FROM employee_snapshots WHERE company_id = $1 AND period_id IS NULL AND is_active
			 GROUP BY 1 ORDER BY COUNT(*) DESC, 1`, company)
	case "turnover":
		t, err = s.runReport("Karyawan masuk dan keluar per bulan "+strconv.Itoa(year), []string{"Bulan", "Masuk", "Keluar"}, []bool{false, true, true},
			`SELECT to_char(m, 'YYYY-MM'),
			        (SELECT COUNT(*) FROM employee_snapshots e WHERE e.company_id = $1 AND e.period_id IS NULL AND date_trunc('month', e.join_date) = m)::text,
			        (SELECT COUNT(*) FROM offboardings o WHERE o.company_id = $1 AND o.status = 'completed' AND date_trunc('month', o.last_working_date) = m)::text
			 FROM generate_series(make_date($2, 1, 1), make_date($2, 12, 1), interval '1 month') m ORDER BY m`, company, year)
	case "payroll-cost":
		period := r.URL.Query().Get("period")
		t, err = s.runReport("Biaya tenaga kerja per departemen", []string{"Departemen", "Karyawan", "Bruto", "BPJS perusahaan", "PPh 21", "Gaji bersih"}, []bool{false, true, true, true, true, true},
			`SELECT COALESCE(NULLIF(es.department, ''), 'Tanpa departemen'), COUNT(*)::text, SUM(pi.gross_income)::text,
			        SUM(pi.bpjs_employer)::text, SUM(pi.pph21_amount)::text, SUM(pi.net_income)::text
			 FROM payroll_items pi
			 JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			 JOIN payroll_runs pr ON pr.id = pi.run_id
			 JOIN payroll_periods pp ON pp.id = pr.period_id
			 WHERE pp.company_id = $1 AND pp.id = $2::uuid
			 GROUP BY 1 ORDER BY SUM(pi.gross_income) DESC`, company, period)
	case "leave":
		t, err = s.runReport("Pemakaian cuti "+strconv.Itoa(year), []string{"Karyawan", "Jenis cuti", "Pengajuan", "Hari"}, []bool{false, false, true, true},
			`SELECT COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = l.company_id AND es.employee_external_id = l.employee_external_id AND es.period_id IS NULL), l.employee_external_id),
			        lt.name, COUNT(*)::text, SUM(l.total_days)::text
			 FROM leave_requests l JOIN leave_types lt ON lt.id = l.leave_type_id
			 WHERE l.company_id = $1 AND l.status = 'approved' AND EXTRACT(YEAR FROM l.start_date) = $2
			 GROUP BY 1, 2 ORDER BY SUM(l.total_days) DESC, 1`, company, year)
	case "contracts":
		t, err = s.runReport("Kontrak berakhir dalam 90 hari", []string{"Karyawan", "Jenis", "Berakhir", "Sisa hari"}, []bool{false, false, false, true},
			`SELECT COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = c.company_id AND es.employee_external_id = c.employee_external_id AND es.period_id IS NULL), c.employee_external_id),
			        upper(c.contract_type), c.end_date::text, (c.end_date - $2::date)::text
			 FROM employment_contracts c
			 WHERE c.company_id = $1 AND c.end_date IS NOT NULL AND c.end_date BETWEEN $2::date AND $2::date + 90
			   AND NOT EXISTS (SELECT 1 FROM employment_contracts n WHERE n.company_id = c.company_id AND n.employee_external_id = c.employee_external_id AND n.start_date > c.start_date)
			 ORDER BY c.end_date`, company, now)
	case "attendance":
		month := r.URL.Query().Get("month")
		from, to, ok := monthRange(month)
		if !ok {
			from, to, _ = monthRange(now.Format("2006-01"))
		}
		t, err = s.runReport("Rekap kehadiran "+from.Format("2006-01"), []string{"Karyawan", "Hari hadir", "Hari terlambat", "Menit terlambat"}, []bool{false, true, true, true},
			`SELECT COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = a.company_id AND es.employee_external_id = a.employee_external_id AND es.period_id IS NULL), a.employee_external_id),
			        COUNT(*) FILTER (WHERE a.clock_in IS NOT NULL)::text, COUNT(*) FILTER (WHERE a.late_minutes > 0)::text, COALESCE(SUM(a.late_minutes), 0)::text
			 FROM attendance_records a WHERE a.company_id = $1 AND a.work_date BETWEEN $2 AND $3
			 GROUP BY a.company_id, a.employee_external_id ORDER BY 1`, company, from, to)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Parameter laporan tidak valid")
		return
	}
	if asPDF {
		comp, _ := s.loadCompany(company)
		cName := comp.LegalName
		if cName == "" {
			cName = comp.Name
		}
		pdfBytes, err := pdf.GenerateReportPDF(t.Title, cName, t.Columns, t.Rows)
		if err != nil {
			internalError(w, r, err)
			return
		}
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_REPORT", "Report", kind, map[string]any{"rows": len(t.Rows), "format": "pdf"}, r.RemoteAddr)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"laporan-%s.pdf\"", kind))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdfBytes)
		return
	}
	if asXLSX {
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_REPORT", "Report", kind, map[string]any{"rows": len(t.Rows), "format": "xlsx"}, r.RemoteAddr)
		if err := writeXLSX(w, "laporan-"+kind+".xlsx", t.Title, t.Columns, t.Numeric, t.Rows); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal membuat berkas")
		}
		return
	}
	if asCSV {
		out := make([][]string, len(t.Rows))
		for i, row := range t.Rows {
			out[i] = make([]string, len(row))
			for j, c := range row {
				out[i][j] = csvSafe(c)
			}
		}
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_REPORT", "Report", kind, map[string]any{"rows": len(t.Rows)}, r.RemoteAddr)
		writeCSV(w, "laporan-"+kind+".csv", t.Columns, out)
		return
	}
	// Exports above stay complete and audited; only the on-screen JSON is windowed.
	page := pageOf(r, reportScreenRows)
	if page.explicit {
		w.Header().Set("X-Total-Count", strconv.Itoa(len(t.Rows)))
	}
	t.Rows = windowRows(t.Rows, page)
	writeJSON(w, http.StatusOK, t)
}

// windowRows returns the slice of rows the page asks for without mutating the report.
func windowRows(rows [][]string, p pageWindow) [][]string {
	if p.Offset >= len(rows) {
		return [][]string{}
	}
	return rows[p.Offset:min(p.Offset+p.Limit, len(rows))]
}

// HandleCustomReport provides a dynamic custom report builder
func (s *Server) HandleCustomReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Module     string   `json:"module"` // employees, payroll, attendance, leave
		Dataset    string   `json:"dataset"`
		Columns    []string `json:"columns"`
		Format     string   `json:"format"` // json, csv, xlsx, pdf
		Department string   `json:"department"`
		Year       int      `json:"year"`
	}
	if !decodeBody(w, r, &in) {
		return
	}

	if in.Module == "" && in.Dataset != "" {
		in.Module = in.Dataset
	}
	if in.Module == "" {
		in.Module = "employees"
	}

	var title string
	var cols []string
	var numeric []bool
	var query string
	var args []any

	switch in.Module {
	case "employees":
		title = "Laporan Kustom Karyawan"
		cols = []string{"ID Karyawan", "Nama", "Departemen", "Jabatan", "Status", "Tanggal Masuk", "PTKP"}
		numeric = []bool{false, false, false, false, false, false, false}
		query = `SELECT employee_external_id, name, COALESCE(department, '-'), COALESCE(job_title, '-'),
		                employment_status, join_date::text, ptkp_status
		         FROM employee_snapshots WHERE company_id = $1 AND period_id IS NULL AND is_active`
		args = []any{claims.CompanyID}
		if in.Department != "" && in.Department != "all" {
			query += ` AND department = $2`
			args = append(args, in.Department)
		}
		query += ` ORDER BY name ASC`

	case "payroll":
		title = "Laporan Kustom Payroll"
		cols = []string{"Periode", "ID Karyawan", "Nama", "Departemen", "Gaji Pokok", "Bruto", "PPh 21", "BPJS Karyawan", "Gaji Bersih"}
		numeric = []bool{false, false, false, false, true, true, true, true, true}
		query = `SELECT pp.name, es.employee_external_id, es.name, COALESCE(es.department, '-'),
		                pi.base_salary::text, pi.gross_income::text, pi.pph21_amount::text,
		                pi.bpjs_employee::text, pi.net_income::text
		         FROM payroll_items pi
		         JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		         JOIN payroll_runs pr ON pr.id = pi.run_id
		         JOIN payroll_periods pp ON pp.id = pr.period_id
		         WHERE pp.company_id = $1`
		args = []any{claims.CompanyID}
		if in.Department != "" && in.Department != "all" {
			query += ` AND es.department = $2`
			args = append(args, in.Department)
		}
		query += ` ORDER BY pp.year DESC, pp.month DESC, es.name ASC LIMIT 500`

	case "attendance":
		title = "Laporan Kustom Kehadiran"
		cols = []string{"Tanggal", "ID Karyawan", "Nama", "Jam Masuk", "Jam Keluar", "Terlambat (menit)"}
		numeric = []bool{false, false, false, false, false, true}
		query = `SELECT to_char(a.work_date, 'YYYY-MM-DD'), a.employee_external_id,
		                COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = a.company_id AND es.employee_external_id = a.employee_external_id AND es.period_id IS NULL LIMIT 1), a.employee_external_id),
		                COALESCE(to_char(a.clock_in AT TIME ZONE $2, 'HH24:MI'), '-'),
		                COALESCE(to_char(a.clock_out AT TIME ZONE $2, 'HH24:MI'), '-'),
		                a.late_minutes::text
		         FROM attendance_records a
		         WHERE a.company_id = $1`
		args = []any{claims.CompanyID, s.companyZone(claims.CompanyID).String()}
		query += ` ORDER BY a.work_date DESC, a.employee_external_id ASC LIMIT 500`

	case "leave":
		title = "Laporan Kustom Cuti"
		cols = []string{"ID Karyawan", "Nama", "Jenis Cuti", "Mulai", "Selesai", "Hari", "Status"}
		numeric = []bool{false, false, false, false, false, true, false}
		query = `SELECT lr.employee_external_id,
		                COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = lr.company_id AND es.employee_external_id = lr.employee_external_id AND es.period_id IS NULL LIMIT 1), lr.employee_external_id),
		                lt.name, to_char(lr.start_date, 'YYYY-MM-DD'), to_char(lr.end_date, 'YYYY-MM-DD'),
		                lr.total_days::text, lr.status
		         FROM leave_requests lr
		         JOIN leave_types lt ON lt.id = lr.leave_type_id
		         WHERE lr.company_id = $1`
		args = []any{claims.CompanyID}
		query += ` ORDER BY lr.start_date DESC LIMIT 500`

	default:
		writeError(w, http.StatusBadRequest, "Modul laporan tidak valid")
		return
	}

	t, err := s.runReport(title, cols, numeric, query, args...)
	if err != nil {
		internalError(w, r, err)
		return
	}

	if in.Format == "pdf" {
		comp, _ := s.loadCompany(claims.CompanyID)
		pdfBytes, err := pdf.GenerateReportPDF(t.Title, comp.LegalName, t.Columns, t.Rows)
		if err != nil {
			internalError(w, r, err)
			return
		}
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_CUSTOM_REPORT", "Report", in.Module, map[string]any{"format": "pdf", "rows": len(t.Rows)}, r.RemoteAddr)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "attachment; filename=\"laporan-kustom.pdf\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdfBytes)
		return
	}
	if in.Format == "csv" {
		out := make([][]string, len(t.Rows))
		for i, row := range t.Rows {
			out[i] = make([]string, len(row))
			for j, c := range row {
				out[i][j] = csvSafe(c)
			}
		}
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_CUSTOM_REPORT", "Report", in.Module, map[string]any{"format": "csv", "rows": len(t.Rows)}, r.RemoteAddr)
		writeCSV(w, "laporan-kustom.csv", t.Columns, out)
		return
	}
	if in.Format == "xlsx" {
		RecordAuditLog(s.DB, claims.UserID, "EXPORT_CUSTOM_REPORT", "Report", in.Module, map[string]any{"format": "xlsx", "rows": len(t.Rows)}, r.RemoteAddr)
		_ = writeXLSX(w, "laporan-kustom.xlsx", t.Title, t.Columns, t.Numeric, t.Rows)
		return
	}

	writeJSON(w, http.StatusOK, t)
}

// HandleDashboardMetrics aggregates real KPIs for dashboard widgets
func (s *Server) HandleDashboardMetrics(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	cid := claims.CompanyID
	attendanceToday := businessDate(s.now(), s.companyZone(cid)).Format(dateLayout)

	var totalEmployees int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM employee_snapshots WHERE company_id = $1 AND period_id IS NULL AND is_active = true`, cid), &totalEmployees); err != nil {
		internalError(w, r, err)
		return
	}
	if totalEmployees == 0 {
		totalEmployees = 1
	}

	// 1. Today's attendance
	var presentToday, lateToday int
	if err := scanOptional(s.DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE clock_in IS NOT NULL),
		       COUNT(*) FILTER (WHERE late_minutes > 0)
		FROM attendance_records
		WHERE company_id = $1 AND work_date = $2::date`, cid, attendanceToday), &presentToday, &lateToday); err != nil {
		internalError(w, r, err)
		return
	}

	attRate := float64(presentToday) / float64(totalEmployees) * 100

	// 2. 14-day attendance trend
	type dayStat struct {
		Date    string  `json:"date"`
		Present int     `json:"present"`
		Total   int     `json:"total"`
		Rate    float64 `json:"rate"`
	}
	days := []dayStat{}
	dRows, err := s.DB.Query(`
		SELECT to_char(d.day, 'YYYY-MM-DD'),
		       COUNT(a.id) FILTER (WHERE a.clock_in IS NOT NULL) as present
		FROM generate_series($2::date - 13, $2::date, INTERVAL '1 day') as d(day)
		LEFT JOIN attendance_records a ON a.company_id = $1 AND a.work_date = d.day::date
		GROUP BY d.day ORDER BY d.day ASC`, cid, attendanceToday)
	if err != nil {
		internalError(w, r, err)
		return
	}
	for dRows.Next() {
		var dt string
		var pres int
		if err := dRows.Scan(&dt, &pres); err != nil {
			dRows.Close()
			internalError(w, r, err)
			return
		}
		rate := float64(pres) / float64(totalEmployees) * 100
		days = append(days, dayStat{Date: dt, Present: pres, Total: totalEmployees, Rate: rate})
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	// 3. Demographics: Gender & Age
	genderMap := map[string]int{"male": 0, "female": 0}
	gRows, err := s.DB.Query(`
		SELECT COALESCE(ep.gender, 'male'), COUNT(*)
		FROM employee_snapshots es
		LEFT JOIN employee_profiles ep ON ep.company_id = es.company_id AND ep.employee_external_id = es.employee_external_id
		WHERE es.company_id = $1 AND es.period_id IS NULL AND es.is_active = true
		GROUP BY ep.gender`, cid)
	if err != nil {
		internalError(w, r, err)
		return
	}
	for gRows.Next() {
		var g string
		var cnt int
		if err := gRows.Scan(&g, &cnt); err != nil {
			gRows.Close()
			internalError(w, r, err)
			return
		}
		if g != "female" {
			g = "male"
		}
		genderMap[g] += cnt
	}
	gRows.Close()
	if err := gRows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	var under25, from25, from35, from45 int
	if err := scanOptional(s.DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE age < 25), COUNT(*) FILTER (WHERE age BETWEEN 25 AND 34),
		       COUNT(*) FILTER (WHERE age BETWEEN 35 AND 44), COUNT(*) FILTER (WHERE age >= 45)
		FROM (SELECT EXTRACT(YEAR FROM age(CURRENT_DATE, ep.birth_date))::int AS age
		      FROM employee_profiles ep
		      JOIN employee_snapshots es ON es.company_id = ep.company_id AND es.employee_external_id = ep.employee_external_id AND es.period_id IS NULL AND es.is_active = true
		      WHERE ep.company_id = $1 AND ep.birth_date IS NOT NULL) ages`, cid), &under25, &from25, &from35, &from45); err != nil {
		internalError(w, r, err)
		return
	}
	ageGroups := map[string]int{"under_25": under25, "25_34": from25, "35_44": from35, "45_plus": from45}

	// 4. Turnover 6 months
	type monthTurnover struct {
		Month  string `json:"month"`
		Joined int    `json:"joined"`
		Left   int    `json:"left"`
	}
	turnoverMonths := []monthTurnover{}
	mRows, err := s.DB.Query(`
		SELECT to_char(m, 'YYYY-MM'), COALESCE(j.n, 0), COALESCE(l.n, 0)
		FROM generate_series(date_trunc('month', CURRENT_DATE - INTERVAL '5 months'), date_trunc('month', CURRENT_DATE), INTERVAL '1 month') m
		LEFT JOIN (SELECT date_trunc('month', join_date) AS mm, COUNT(*) AS n FROM employee_snapshots
		           WHERE company_id = $1 AND period_id IS NULL GROUP BY 1) j ON j.mm = m
		LEFT JOIN (SELECT date_trunc('month', last_working_date) AS mm, COUNT(*) AS n FROM offboardings
		           WHERE company_id = $1 AND status = 'completed' GROUP BY 1) l ON l.mm = m
		ORDER BY m ASC`, cid)
	if err != nil {
		internalError(w, r, err)
		return
	}
	totalLeft := 0
	for mRows.Next() {
		var m string
		var j, l int
		if err := mRows.Scan(&m, &j, &l); err != nil {
			mRows.Close()
			internalError(w, r, err)
			return
		}
		turnoverMonths = append(turnoverMonths, monthTurnover{Month: m, Joined: j, Left: l})
		totalLeft += l
	}
	mRows.Close()
	if err := mRows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	turnoverRate := float64(totalLeft) / float64(totalEmployees) * 100

	// 5. Contracts expiring <= 30 and <= 90 days
	var exp30, exp90 int
	if err := scanOptional(s.DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE end_date <= CURRENT_DATE + 30),
		       COUNT(*) FILTER (WHERE end_date <= CURRENT_DATE + 90)
		FROM employment_contracts
		WHERE company_id = $1 AND end_date >= CURRENT_DATE`, cid), &exp30, &exp90); err != nil {
		internalError(w, r, err)
		return
	}

	// 6. Labor Cost from recent period
	var latestPeriodName string
	var grossTotal, bpjsEmployerTotal, netTotal int64
	if err := scanOptional(s.DB.QueryRow(`
		SELECT pp.name, COALESCE(SUM(pi.gross_income), 0), COALESCE(SUM(pi.bpjs_employer), 0), COALESCE(SUM(pi.net_income), 0)
		FROM payroll_periods pp
		LEFT JOIN payroll_runs pr ON pr.period_id = pp.id
		LEFT JOIN payroll_items pi ON pi.run_id = pr.id
		WHERE pp.company_id = $1
		GROUP BY pp.id, pp.name, pp.year, pp.month
		ORDER BY pp.year DESC, pp.month DESC LIMIT 1`, cid), &latestPeriodName, &grossTotal, &bpjsEmployerTotal, &netTotal); err != nil {
		internalError(w, r, err)
		return
	}

	// YTD totals follow the latest run of each period up to the current month.
	var ytdGross, ytdTax, ytdBPJS, avgNet int64
	if err := scanOptional(s.DB.QueryRow(`
		WITH latest AS (
		    SELECT DISTINCT ON (pp.id) pp.id AS period_id, pr.id AS run_id, pp.month
		    FROM payroll_periods pp JOIN payroll_runs pr ON pr.period_id = pp.id
		    WHERE pp.company_id = $1 AND pp.year = EXTRACT(YEAR FROM CURRENT_DATE)::int
		      AND pp.month <= EXTRACT(MONTH FROM CURRENT_DATE)::int
		    ORDER BY pp.id, pr.run_at DESC
		)
		SELECT COALESCE(SUM(pi.gross_income + pi.bpjs_employer), 0)::bigint,
		       COALESCE(SUM(pi.pph21_amount), 0)::bigint,
		       COALESCE(SUM(pi.bpjs_employee + pi.bpjs_employer), 0)::bigint,
		       COALESCE(AVG(pi.net_income) FILTER (WHERE l.month = (SELECT MAX(month) FROM latest)), 0)::bigint
		FROM latest l JOIN payroll_items pi ON pi.run_id = l.run_id`, cid), &ytdGross, &ytdTax, &ytdBPJS, &avgNet); err != nil {
		internalError(w, r, err)
		return
	}

	var attSum float64
	var attDays int
	for _, d := range days {
		if d.Present > 0 {
			attSum += d.Rate
			attDays++
		}
	}
	attendanceRate := 0.0
	if attDays > 0 {
		attendanceRate = attSum / float64(attDays)
	}

	// 7. Recruitment pipeline summary
	var openPostings, activeCandidates, upcomingInterviews int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM job_postings WHERE company_id = $1 AND status = 'open'`, cid), &openPostings); err != nil {
		internalError(w, r, err)
		return
	}
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM candidates WHERE company_id = $1`, cid), &activeCandidates); err != nil {
		internalError(w, r, err)
		return
	}
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM interviews WHERE company_id = $1 AND scheduled_at >= NOW()`, cid), &upcomingInterviews); err != nil {
		internalError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"today_attendance": map[string]any{
			"present":      presentToday,
			"total":        totalEmployees,
			"rate_percent": attRate,
			"late_count":   lateToday,
		},
		"active_employees":   totalEmployees,
		"ytd_payroll_cost":   ytdGross,
		"ytd_tax_paid":       ytdTax,
		"ytd_bpjs_paid":      ytdBPJS,
		"avg_net_salary":     avgNet,
		"attendance_rate":    float64(int(attendanceRate*10+0.5)) / 10,
		"turnover_rate":      turnoverRate,
		"attendance_14_days": days,
		"demographics": map[string]any{
			"gender":     genderMap,
			"age_groups": ageGroups,
		},
		"turnover_6_months": map[string]any{
			"months":                turnoverMonths,
			"turnover_rate_percent": turnoverRate,
		},
		"expiring_contracts": map[string]any{
			"within_30_days": exp30,
			"within_90_days": exp90,
		},
		"labor_cost": map[string]any{
			"latest_period":       latestPeriodName,
			"gross_total":         grossTotal,
			"bpjs_employer_total": bpjsEmployerTotal,
			"net_total":           netTotal,
		},
		"recruitment_summary": map[string]any{
			"open_postings":        openPostings,
			"active_candidates":    activeCandidates,
			"interviews_scheduled": upcomingInterviews,
		},
	})
}

// Scheduled Reports handlers
func (s *Server) HandleListScheduledReports(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT id::text, name, dataset, columns_json, format, frequency, day_of_month,
		       COALESCE(recipients, ''), is_active,
		       COALESCE(to_char(last_run_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), '-'),
		       to_char(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM scheduled_reports
		WHERE company_id = $1
		ORDER BY created_at DESC
	`, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	type Item struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Dataset    string   `json:"dataset"`
		Columns    []string `json:"columns"`
		Format     string   `json:"format"`
		Frequency  string   `json:"frequency"`
		DayOfMonth int      `json:"day_of_month"`
		Recipients string   `json:"recipients"`
		IsActive   bool     `json:"is_active"`
		LastRunAt  string   `json:"last_run_at"`
		CreatedAt  string   `json:"created_at"`
	}
	var out []Item
	for rows.Next() {
		var it Item
		var colsRaw []byte
		if err := rows.Scan(&it.ID, &it.Name, &it.Dataset, &colsRaw, &it.Format, &it.Frequency, &it.DayOfMonth, &it.Recipients, &it.IsActive, &it.LastRunAt, &it.CreatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal(colsRaw, &it.Columns)
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandleCreateScheduledReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Name       string   `json:"name"`
		Dataset    string   `json:"dataset"`
		Columns    []string `json:"columns"`
		Format     string   `json:"format"`
		Frequency  string   `json:"frequency"`
		DayOfMonth int      `json:"day_of_month"`
		Recipients string   `json:"recipients"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "Nama jadwal laporan wajib diisi")
		return
	}
	if in.Dataset == "" {
		in.Dataset = "payroll"
	}
	if in.Format == "" {
		in.Format = "xlsx"
	}
	if in.Frequency == "" {
		in.Frequency = "monthly"
	}
	if in.DayOfMonth <= 0 || in.DayOfMonth > 31 {
		in.DayOfMonth = 1
	}

	colsBytes, _ := json.Marshal(in.Columns)
	var newID string
	err := s.DB.QueryRow(`
		INSERT INTO scheduled_reports (
			company_id, name, dataset, columns_json, format, frequency, day_of_month, recipients, is_active, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, $9)
		RETURNING id::text
	`, claims.CompanyID, in.Name, in.Dataset, colsBytes, in.Format, in.Frequency, in.DayOfMonth, in.Recipients, claims.UserID).Scan(&newID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "CREATE_SCHEDULED_REPORT", "ScheduledReport", newID, map[string]any{
		"name": in.Name, "dataset": in.Dataset, "frequency": in.Frequency, "format": in.Format,
	}, r.RemoteAddr)

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":      newID,
		"message": "Jadwal laporan disimpan, tetapi pengiriman otomatis belum aktif: laporan belum dibuat atau dikirim sampai fitur ini tersedia",
	})
}

func (s *Server) HandleToggleScheduledReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	var active bool
	err := s.DB.QueryRow(`
		UPDATE scheduled_reports
		SET is_active = NOT is_active, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::uuid AND company_id = $2
		RETURNING is_active
	`, id, claims.CompanyID).Scan(&active)
	if err != nil {
		writeError(w, http.StatusNotFound, "Jadwal laporan tidak ditemukan")
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "TOGGLE_SCHEDULED_REPORT", "ScheduledReport", id, map[string]any{"is_active": active}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        id,
		"is_active": active,
		"message":   "Status jadwal berhasil diperbarui",
	})
}

// HandleRunScheduledReport refuses honestly: no worker generates or delivers scheduled reports yet (OPS-09).
func (s *Server) HandleRunScheduledReport(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "Pengiriman laporan terjadwal belum aktif. Gunakan menu ekspor laporan untuk mengunduh sekarang.")
}

func (s *Server) HandleDeleteScheduledReport(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	res, err := s.DB.Exec(`DELETE FROM scheduled_reports WHERE id = $1::uuid AND company_id = $2`, id, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "Jadwal laporan tidak ditemukan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "DELETE_SCHEDULED_REPORT", "ScheduledReport", id, nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"message": "Jadwal laporan berhasil dihapus"})
}
