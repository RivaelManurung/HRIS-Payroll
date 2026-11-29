package http

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/attendance"
)

const calcCompany = "20000000-0000-0000-0000-000000000001"

func calcTestDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || !strings.Contains(url, "_test") {
		t.Skip("TEST_DATABASE_URL not set to a *_test database")
	}
	db, err := sql.Open("postgres", url)
	if err != nil || db.Ping() != nil {
		t.Skip("test database unavailable")
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func calcPurge(t *testing.T, db *sql.DB) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range []string{
		`SET LOCAL session_replication_role = replica`,
		`DELETE FROM payroll_items WHERE run_id IN (SELECT r.id FROM payroll_runs r JOIN payroll_periods p ON p.id = r.period_id WHERE p.year = 2044)`,
		`DELETE FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE year = 2044)`,
		`DELETE FROM variable_inputs WHERE period_id IN (SELECT id FROM payroll_periods WHERE year = 2044)`,
		`DELETE FROM payroll_adjustments WHERE period_id IN (SELECT id FROM payroll_periods WHERE year = 2044)`,
		`DELETE FROM payroll_periods WHERE year = 2044`,
		`DELETE FROM leave_requests WHERE employee_external_id LIKE 'CD-%'`,
		`DELETE FROM attendance_records WHERE employee_external_id LIKE 'CD-%'`,
		`DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'CD-%'`,
		`DELETE FROM holidays WHERE year = 2044`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("purge %q: %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func day(s string) time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return d
}

// TestBulkPeriodInputsMatchPerEmployeeQueries is the equivalence proof for the bulk loaders: every per-employee
// figure must equal what the old one-query-per-employee code produced.
func TestBulkPeriodInputsMatchPerEmployeeQueries(t *testing.T) {
	db := calcTestDB(t)
	calcPurge(t, db)
	t.Cleanup(func() { calcPurge(t, db) })
	s := &Server{DB: db}
	exec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%q: %v", q, err)
		}
	}
	var periodID, octID string
	exec(`INSERT INTO payroll_periods (company_id, name, year, month, start_date, end_date, status) VALUES ($1, 'Nov 2044', 2044, 11, '2044-11-01', '2044-11-30', 'draft')`, calcCompany)
	db.QueryRow(`SELECT id FROM payroll_periods WHERE year = 2044 AND month = 11`).Scan(&periodID)
	exec(`INSERT INTO payroll_periods (company_id, name, year, month, start_date, end_date, status) VALUES ($1, 'Okt 2044', 2044, 10, '2044-10-01', '2044-10-31', 'draft')`, calcCompany)
	db.QueryRow(`SELECT id FROM payroll_periods WHERE year = 2044 AND month = 10`).Scan(&octID)

	for _, e := range []struct{ ext, join string }{{"CD-001", "2020-01-01"}, {"CD-002", "2044-11-10"}, {"CD-003", "2020-01-01"}} {
		exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status) VALUES ($1, $2, $2, $3, 'PERMANENT', 'TK/0')`, calcCompany, e.ext, e.join)
	}
	var snapOct string
	db.QueryRow(`INSERT INTO employee_snapshots (company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status) VALUES ($1, $2, 'CD-001', 'CD-001', '2020-01-01', 'PERMANENT', 'TK/0') RETURNING id`, calcCompany, octID).Scan(&snapOct)
	exec(`INSERT INTO payroll_runs (period_id) VALUES ($1)`, octID)
	exec(`INSERT INTO payroll_items (run_id, employee_snapshot_id, base_salary, gross_income, net_income, pph21_amount, unpaid_leave_deduction, result_snapshot)
		SELECT r.id, $2, 10000000, 10000000, 9000000, 400000, 100000, '{"bpjs_result":{"deductible_pension":200000}}' FROM payroll_runs r WHERE r.period_id = $1`, octID, snapOct)
	exec(`UPDATE payroll_periods SET status = 'locked', locked_at = now() WHERE id = $1`, octID)

	// 2044-11-01 is a Tuesday. Nov 3 holiday, one unpaid span crossing the period start, one half day, one paid leave.
	exec(`INSERT INTO holidays (company_id, date, name, year) VALUES ($1, '2044-11-03', 'Libur Uji', 2044)`, calcCompany)
	unpaid, paid := "50000000-0000-0000-0000-000000000004", "50000000-0000-0000-0000-000000000001"
	leave := func(ext, typ, from, to string, half bool) {
		exec(`INSERT INTO leave_requests (company_id, employee_external_id, leave_type_id, start_date, end_date, is_half_day, total_days, reason, status)
			VALUES ($1, $2, $3, $4, $5, $6, 1, 'uji', 'approved')`, calcCompany, ext, typ, from, to, half)
	}
	leave("CD-001", unpaid, "2044-10-28", "2044-11-04", false)
	leave("CD-001", unpaid, "2044-11-08", "2044-11-08", true)
	leave("CD-003", paid, "2044-11-14", "2044-11-16", false)
	leave("CD-003", unpaid, "2044-11-21", "2044-12-05", false)
	exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in) VALUES ($1, 'CD-001', '2044-11-02', '2044-11-02 01:00+00')`, calcCompany)

	w := periodWindow{CompanyID: calcCompany, PeriodID: periodID, Start: day("2044-11-01"), End: day("2044-11-30"), Year: 2044, Month: 11}
	cfg := s.loadSettings(calcCompany)
	in, err := loadPeriodInputs(db, w, cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	periodDays := s.legacyWorkdaysBetween(calcCompany, w.Start, w.End)
	for _, ext := range []string{"CD-001", "CD-002", "CD-003"} {
		if want := s.legacyUnpaidLeaveDaysInPeriod(calcCompany, ext, w.Start, w.End); in.UnpaidLeave[ext] != want {
			t.Errorf("%s unpaid leave: bulk %v legacy %v", ext, in.UnpaidLeave[ext], want)
		}
		if want := s.legacyAbsentDaysInPeriod(calcCompany, ext, w.Start, w.End, periodDays); in.Absent[ext] != want {
			t.Errorf("%s absent: bulk %v legacy %v", ext, in.Absent[ext], want)
		}
	}
	if in.UnpaidLeave["CD-001"] == 0 || in.UnpaidLeave["CD-003"] == 0 {
		t.Errorf("fixture must exercise unpaid leave, got %v", in.UnpaidLeave)
	}

	prev, err := loadPreviousTotals(db, calcCompany, 2044, 12)
	if err != nil {
		t.Fatal(err)
	}
	g, tax, pen, err := s.previousMonths(calcCompany, "CD-001", 2044, 12)
	if err != nil {
		t.Fatal(err)
	}
	got := prev["CD-001"]
	if got.Gross != g || got.Tax != tax || got.Pension != pen || got.Months != s.legacyPreviousMonthCount(calcCompany, "CD-001", 2044, 12) {
		t.Errorf("previous totals: bulk %+v legacy %d/%d/%d", got, g, tax, pen)
	}
	if got.Months != 1 || got.Tax != 400000 {
		t.Errorf("fixture must feed the December totals, got %+v", got)
	}
	if _, ok := prev["CD-002"]; ok {
		t.Error("an employee without history must have no previous totals")
	}
}

// legacy oracle: is how many finished months of the year feed the employee's December reconciliation.
func (s *Server) legacyPreviousMonthCount(companyID, ext string, year, month int) int {
	var n int
	_ = s.DB.QueryRow(`
		SELECT COUNT(DISTINCT pp.id) FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pp.company_id = $1 AND pp.year = $2 AND pp.month < $3 AND pp.status IN ('locked', 'paid')
		  AND es.employee_external_id = $4`, companyID, year, month, ext).Scan(&n)
	return n
}

// legacy oracle: sums company workdays of approved leave whose type is unpaid, clipped to the period.
// Half-day single-day requests count 0.5.
func (s *Server) legacyUnpaidLeaveDaysInPeriod(companyID, ext string, from, to time.Time) float64 {
	rows, err := s.DB.Query(`
		SELECT lr.start_date, lr.end_date, COALESCE(lr.is_half_day, FALSE)
		FROM leave_requests lr JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.company_id = $1 AND lr.employee_external_id = $2 AND lr.status = 'approved'
		  AND lt.is_paid = FALSE AND lr.end_date >= $3 AND lr.start_date <= $4`, companyID, ext, from, to)
	if err != nil {
		return 0
	}
	type span struct {
		from, to time.Time
		half     bool
	}
	var spans []span
	for rows.Next() {
		var sp span
		if rows.Scan(&sp.from, &sp.to, &sp.half) == nil {
			spans = append(spans, sp)
		}
	}
	rows.Close()

	var days float64
	for _, sp := range spans {
		start, end := sp.from, sp.to
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if wd, err := s.isWorkday(companyID, d); err != nil || !wd {
				continue
			}
			if sp.half && sp.from.Equal(sp.to) {
				days += 0.5
			} else {
				days++
			}
		}
	}
	return days
}

// legacy oracle: counts unexcused absences of one employee between the period start and yesterday.
func (s *Server) legacyAbsentDaysInPeriod(companyID, ext string, from, to time.Time, workdays []time.Time) float64 {
	var joined time.Time
	if err := s.DB.QueryRow(`SELECT join_date FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`, companyID, ext).Scan(&joined); err != nil {
		return 0
	}
	clocked := map[string]bool{}
	if rows, err := s.DB.Query(`SELECT work_date FROM attendance_records WHERE company_id = $1 AND employee_external_id = $2 AND work_date BETWEEN $3 AND $4 AND clock_in IS NOT NULL`, companyID, ext, from, to); err == nil {
		for rows.Next() {
			var d time.Time
			if rows.Scan(&d) == nil {
				clocked[d.Format(dateLayout)] = true
			}
		}
		rows.Close()
	}
	type span struct{ from, to time.Time }
	var leaves []span
	if rows, err := s.DB.Query(`SELECT start_date, end_date FROM leave_requests WHERE company_id = $1 AND employee_external_id = $2 AND status = 'approved' AND end_date >= $3 AND start_date <= $4`, companyID, ext, from, to); err == nil {
		for rows.Next() {
			var sp span
			if rows.Scan(&sp.from, &sp.to) == nil {
				leaves = append(leaves, sp)
			}
		}
		rows.Close()
	}
	onLeave := func(d time.Time) bool {
		for _, sp := range leaves {
			if !d.Before(sp.from) && !d.After(sp.to) {
				return true
			}
		}
		return false
	}
	return float64(attendance.CountAbsent(workdays, joined, clocked, onLeave))
}

// legacy oracle: lists company workdays in a range, ending no later than yesterday.
func (s *Server) legacyWorkdaysBetween(companyID string, from, to time.Time) []time.Time {
	last := localDate(time.Now()).AddDate(0, 0, -1)
	if to.After(last) {
		to = last
	}
	var out []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if wd, err := s.isWorkday(companyID, d); err == nil && wd {
			out = append(out, d)
		}
	}
	return out
}

func TestLocalDateIsTheJakartaBusinessDate(t *testing.T) {
	late := time.Date(2026, 1, 31, 18, 0, 0, 0, time.UTC) // 01:00 WIB on 1 February
	if got := localDate(late).Format(dateLayout); got != "2026-02-01" {
		t.Errorf("business date = %s, want 2026-02-01", got)
	}
}
