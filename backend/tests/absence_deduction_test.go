package tests

import (
	"net/http"
	"testing"
)

func TestAbsenceDeduction(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	// Mon-Fri 2025-03-03..07, no national holiday. I-002 is hired later, so its first salary starts after this period.
	e.db.Exec(`UPDATE employee_snapshots SET is_active = FALSE WHERE employee_external_id = 'I-002' AND period_id IS NULL`)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE employee_snapshots SET is_active = TRUE WHERE employee_external_id = 'I-002' AND period_id IS NULL`)
	})
	for _, q := range []string{
		`UPDATE payroll_periods SET year = 2025, month = 3, start_date = '2025-03-03', end_date = '2025-03-07' WHERE id = '` + inputPeriod + `'`,
		`DELETE FROM attendance_records WHERE employee_external_id = 'I-001'`,
		// The guard refuses a deduction run when the year has no calendar; this row sits outside the period.
		`DELETE FROM holidays WHERE year = 2025`,
		`INSERT INTO holidays (company_id, date, name, kind, year) VALUES ('` + companyID + `', '2025-03-31', 'Libur Uji', 'company', 2025)`,
		`DELETE FROM leave_requests WHERE employee_external_id = 'I-001'`,
		`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in) VALUES
			('` + companyID + `', 'I-001', '2025-03-03', '2025-03-03 01:00+00'),
			('` + companyID + `', 'I-001', '2025-03-04', '2025-03-04 01:00+00'),
			('` + companyID + `', 'I-001', '2025-03-05', '2025-03-05 01:00+00')`,
		`INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
			VALUES (uuid_generate_v4(), '` + companyID + `', 'I-001', '50000000-0000-0000-0000-000000000001', '2025-03-06', '2025-03-06', 1, 'x', 'approved')`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	path := "/api/admin/payroll/periods/" + inputPeriod + "/calculate"
	deduction := func() int64 {
		var d int64
		e.db.QueryRow(`SELECT pi.unpaid_leave_deduction FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001' ORDER BY pr.created_at DESC LIMIT 1`, inputPeriod).Scan(&d)
		return d
	}
	set := func(enabled bool) {
		if code, out := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"attendance.absence_deduction_enabled": enabled, "payroll.unpaid_leave_divisor": 20}}); code != http.StatusOK {
			t.Fatalf("settings: %d %v", code, out)
		}
	}
	t.Cleanup(func() { set(false); e.db.Exec(`DELETE FROM holidays WHERE year = 2025`) })

	set(false)
	if code, out := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	if d := deduction(); d != 0 {
		t.Errorf("switch off: no deduction expected, got %d", d)
	}

	set(true)
	if code, _ := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Fatalf("calculate: %d", code)
	}
	// 3 clocked in, 1 on approved leave, 1 absent: 17.300.000 / 20 * 1
	if d := deduction(); d != 865000 {
		t.Errorf("deduction = %d want 865000", d)
	}
}

func TestAbsenceDeductionRefusesAnEmptyHolidayCalendar(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`UPDATE payroll_periods SET year = 2037, month = 3, start_date = '2037-03-02', end_date = '2037-03-06' WHERE id = '` + inputPeriod + `'`)
	e.db.Exec(`DELETE FROM holidays WHERE year = 2037`)
	set := func(enabled bool) {
		if code, out := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"attendance.absence_deduction_enabled": enabled}}); code != http.StatusOK {
			t.Fatalf("settings: %d %v", code, out)
		}
	}
	t.Cleanup(func() { set(false); e.db.Exec(`DELETE FROM holidays WHERE year = 2037`) })
	path := "/api/admin/payroll/periods/" + inputPeriod + "/calculate"

	set(true)
	code, out := e.call(hr, "POST", path, nil)
	if code != http.StatusUnprocessableEntity || out["error"] == nil {
		t.Fatalf("empty calendar with deduction on: want 422 got %d %v", code, out)
	}
	set(false)
	if code, out := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Errorf("with the deduction off the calculation is not blocked: %d %v", code, out)
	}
	set(true)
	e.db.Exec(`INSERT INTO holidays (company_id, date, name, kind, year) VALUES ($1, '2037-12-25', 'Libur Uji', 'company', 2037)`, companyID)
	if code, out := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Errorf("a filled calendar lets the calculation run: %d %v", code, out)
	}
}
