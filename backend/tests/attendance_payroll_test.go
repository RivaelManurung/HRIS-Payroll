package tests

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"testing"

	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
)

const attVersion = "2025-01-01"

type payrollRow struct {
	Gross, OtherDed, Variable, Net, Tax int64
	Snapshot                            map[string]interface{}
}

// setupAttendancePayroll builds a Mon-Fri week (2025-03-03..07) for I-001: day 1 on time, day 2 late 25 min,
// day 3 late 8 min (inside a 10 min grace), day 4 on time but leaves 30 min early, day 5 on approved leave.
func setupAttendancePayroll(t *testing.T, e *env) {
	t.Helper()
	setupInputs(t, e)
	e.db.Exec(`UPDATE employee_snapshots SET is_active = FALSE WHERE employee_external_id = 'I-002' AND period_id IS NULL`)
	clearAttendanceRules(t, e)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE employee_snapshots SET is_active = TRUE WHERE employee_external_id = 'I-002' AND period_id IS NULL`)
		clearAttendanceRules(t, e)
		e.db.Exec(`DELETE FROM holidays WHERE year = 2025`)
		e.db.Exec(`DELETE FROM company_settings WHERE key IN ('attendance.payroll_integration', 'attendance.absence_deduction_enabled')`)
	})
	for _, q := range []string{
		`UPDATE payroll_periods SET year = 2025, month = 3, start_date = '2025-03-03', end_date = '2025-03-07' WHERE id = '` + inputPeriod + `'`,
		`DELETE FROM attendance_records WHERE employee_external_id = 'I-001'`,
		`DELETE FROM holidays WHERE year = 2025`,
		`INSERT INTO holidays (company_id, date, name, kind, year) VALUES ('` + companyID + `', '2025-03-31', 'Libur Uji', 'company', 2025)`,
		`DELETE FROM leave_requests WHERE employee_external_id = 'I-001'`,
		`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes, early_leave_minutes) VALUES
			('` + companyID + `', 'I-001', '2025-03-03', '2025-03-03 01:00+00', '2025-03-03 10:00+00', 0, 0),
			('` + companyID + `', 'I-001', '2025-03-04', '2025-03-04 01:25+00', '2025-03-04 10:00+00', 25, 0),
			('` + companyID + `', 'I-001', '2025-03-05', '2025-03-05 01:08+00', '2025-03-05 10:00+00', 8, 0),
			('` + companyID + `', 'I-001', '2025-03-06', '2025-03-06 01:00+00', '2025-03-06 09:30+00', 0, 30)`,
		`INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
			VALUES (uuid_generate_v4(), '` + companyID + `', 'I-001', '50000000-0000-0000-0000-000000000001', '2025-03-07', '2025-03-07', 1, 'x', 'approved')`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
}

func clearAttendanceRules(t *testing.T, e *env) {
	t.Helper()
	tx, err := e.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	for _, q := range []string{`DELETE FROM attendance_deduction_rules`, `DELETE FROM attendance_allowance_rules`, `DELETE FROM attendance_rule_versions`} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func addAttRules(t *testing.T, e *env, version string, ded [][]interface{}, allow [][]interface{}) {
	t.Helper()
	e.db.Exec(`INSERT INTO attendance_rule_versions (company_id, effective_start) VALUES ($1, $2) ON CONFLICT DO NOTHING`, companyID, version)
	for _, d := range ded {
		if _, err := e.db.Exec(`INSERT INTO attendance_deduction_rules (company_id, effective_start, kind, method, value, grace_minutes, monthly_cap)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, companyID, version, d[0], d[1], d[2], d[3], d[4]); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range allow {
		if _, err := e.db.Exec(`INSERT INTO attendance_allowance_rules (company_id, effective_start, name, amount, applies_to) VALUES ($1, $2, $3, $4, $5)`,
			companyID, version, a[0], a[1], a[2]); err != nil {
			t.Fatal(err)
		}
	}
}

func setAttendanceSettings(t *testing.T, e *env, values map[string]interface{}) {
	t.Helper()
	if code, out := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": values}); code != http.StatusOK {
		t.Fatalf("settings: %d %v", code, out)
	}
}

func calcI001(t *testing.T, e *env) payrollRow {
	t.Helper()
	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	var row payrollRow
	var raw []byte
	err := e.db.QueryRow(`SELECT pi.gross_income, pi.other_deductions, pi.variable_allowances, pi.net_income, pi.pph21_amount, pi.result_snapshot
		FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id JOIN payroll_runs pr ON pr.id = pi.run_id
		WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&row.Gross, &row.OtherDed, &row.Variable, &row.Net, &row.Tax, &raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &row.Snapshot); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestAttendanceIntegrationOffLeavesPayrollUntouched(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	addAttRules(t, e, attVersion,
		[][]interface{}{{"late", "fixed_per_incident", 50000, 10, nil}},
		[][]interface{}{{"Tunjangan Kehadiran", 20000, "present_day"}})
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "off"})

	off := calcI001(t, e)
	if _, has := off.Snapshot["attendance"]; has {
		t.Errorf("integration off must not write an attendance block: %v", off.Snapshot["attendance"])
	}
	if off.OtherDed != 0 || off.Variable != 0 {
		t.Errorf("off: other deductions %d variable %d, want 0/0", off.OtherDed, off.Variable)
	}
	// Frozen from the calculation before the integration existed: base 17,300,000, no other pay components.
	if off.Gross != 17300000 {
		t.Errorf("off: gross = %d, want 17300000", off.Gross)
	}

	// With the switch on but no rule version in force the numbers must not move either.
	clearAttendanceRules(t, e)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	on := calcI001(t, e)
	if on.Gross != off.Gross || on.Net != off.Net || on.Tax != off.Tax || on.OtherDed != 0 {
		t.Errorf("no rules in force: pay must be identical, off %+v on %+v", off, on)
	}
	if on.Snapshot["attendance"] == nil {
		t.Error("integration on still reports the month's counts")
	}
}

func TestAttendanceRulesDeductAfterTaxAndAddTaxableAllowance(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "off"})
	base := calcI001(t, e)

	cap := 60000
	addAttRules(t, e, attVersion,
		[][]interface{}{
			{"late", "fixed_per_incident", 50000, 10, nil},
			{"early_leave", "per_minute", 2000, 0, cap},
		},
		[][]interface{}{
			{"Tunjangan Hadir", 15000, "present_day"},
			{"Tunjangan Tepat Waktu", 10000, "on_time_day"},
		})
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	got := calcI001(t, e)

	// Late: only the 25 min day exceeds the 10 min rule grace. Early: 30 min * 2,000 = 60,000 (at the cap).
	// Allowances: 4 present days * 15,000 + 2 on-time days * 10,000 (day 3 is 8 min late, so not on time).
	if got.OtherDed != 50000+60000 {
		t.Errorf("other deductions = %d, want 110000", got.OtherDed)
	}
	if got.Variable != 80000 {
		t.Errorf("variable allowances = %d, want 80000", got.Variable)
	}
	if got.Gross != base.Gross+80000 {
		t.Errorf("the allowance joins gross: %d want %d", got.Gross, base.Gross+80000)
	}
	if got.Tax == base.Tax {
		t.Error("the taxable allowance must raise the PPh 21 base")
	}
	// The deduction is withheld after tax: tax on (gross) is unaffected by the 110,000 withheld.
	att, _ := got.Snapshot["attendance"].(map[string]interface{})
	if att == nil {
		t.Fatal("snapshot.attendance missing")
	}
	for k, want := range map[string]float64{"work_days": 4, "present_days": 4, "on_time_days": 2, "late_count": 1, "late_minutes": 25, "early_leave_count": 1, "early_leave_minutes": 30, "deduction_total": 110000, "allowance_total": 80000} {
		if v, _ := att[k].(float64); v != want {
			t.Errorf("attendance.%s = %v, want %v", k, att[k], want)
		}
	}
	if att["rules_version"] != attVersion {
		t.Errorf("rules_version = %v", att["rules_version"])
	}
	if ds, _ := att["deductions"].([]interface{}); len(ds) != 2 {
		t.Errorf("deduction lines = %v", att["deductions"])
	}
	wantNet := base.Net + 80000 - (got.Tax - base.Tax) - 110000
	if got.Net != wantNet {
		t.Errorf("net = %d, want %d", got.Net, wantNet)
	}
}

func TestAttendanceRuleVersionIsPickedByPeriodEnd(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	addAttRules(t, e, "2024-06-01", [][]interface{}{{"late", "fixed_per_incident", 10000, 0, nil}}, nil)
	addAttRules(t, e, "2025-03-07", [][]interface{}{{"late", "fixed_per_incident", 30000, 0, nil}}, nil)
	addAttRules(t, e, "2025-03-08", [][]interface{}{{"late", "fixed_per_incident", 99000, 0, nil}}, nil)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	got := calcI001(t, e)
	// Period ends 2025-03-07: the 03-07 version applies, the later one does not. Two lates (25 and 8 min) at 30,000.
	if got.OtherDed != 60000 {
		t.Errorf("other deductions = %d, want 60000", got.OtherDed)
	}
	att, _ := got.Snapshot["attendance"].(map[string]interface{})
	if att["rules_version"] != "2025-03-07" {
		t.Errorf("rules_version = %v", att["rules_version"])
	}
}

func TestAttendanceIntegrationRefusesAnEmptyHolidayCalendar(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	e.db.Exec(`DELETE FROM holidays WHERE year = 2025`)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil)
	if code != http.StatusUnprocessableEntity || out["error"] == nil {
		t.Fatalf("want 422 for an empty calendar, got %d %v", code, out)
	}
}

func TestAttendanceAbsenceIsNotDoubledByIntegration(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	e.db.Exec(`DELETE FROM leave_requests WHERE employee_external_id = 'I-001'`) // 03-07 becomes an absence
	addAttRules(t, e, attVersion, [][]interface{}{{"late", "fixed_per_incident", 1, 0, nil}}, nil)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.absence_deduction_enabled": true, "payroll.unpaid_leave_divisor": 20, "attendance.payroll_integration": "off"})
	var unpaidOff int64
	calcI001(t, e)
	e.db.QueryRow(`SELECT pi.unpaid_leave_deduction FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&unpaidOff)
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	got := calcI001(t, e)
	var unpaidOn int64
	e.db.QueryRow(`SELECT pi.unpaid_leave_deduction FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&unpaidOn)
	if unpaidOff == 0 || unpaidOn != unpaidOff {
		t.Errorf("absence deduction must stay %d with the integration on, got %d", unpaidOff, unpaidOn)
	}
	att, _ := got.Snapshot["attendance"].(map[string]interface{})
	if att["absent_days"] != float64(1) || att["absent_deducted"] != true {
		t.Errorf("absent info = %v / %v", att["absent_days"], att["absent_deducted"])
	}
}

func TestAttendanceIntegrationQueryCountDoesNotGrowWithHeadcount(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	clearAttendanceRules(t, e)
	var queries int64
	driverName := "pq-counting-" + t.Name()
	sql.Register(driverName, countingDriver{n: &queries})
	counted, err := sql.Open(driverName, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	e.router = deliveryHttp.NewServer(counted).SetupRouter()
	t.Cleanup(func() {
		counted.Close()
		e.db.Exec(`DELETE FROM salary_structures WHERE employee_external_id LIKE 'I-C%'`)
		purgeRuns(e, inputPeriod)
		purgeExec(e, `DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'I-C%'`)
		e.db.Exec(`DELETE FROM holidays WHERE year = 2031`)
		clearAttendanceRules(t, e)
		e.db.Exec(`DELETE FROM company_settings WHERE key IN ('attendance.payroll_integration', 'attendance.absence_deduction_enabled')`)
	})
	e.db.Exec(`DELETE FROM holidays WHERE year = 2031`)
	e.db.Exec(`INSERT INTO holidays (company_id, date, name, kind, year) VALUES ($1, '2031-12-25', 'Libur Uji', 'company', 2031)`, companyID)
	addAttRules(t, e, "2031-01-01", [][]interface{}{{"late", "fixed_per_incident", 1000, 0, nil}}, [][]interface{}{{"Hadir", 500, "present_day"}})
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules", "attendance.absence_deduction_enabled": true})

	measure := func() int64 {
		queries = 0
		if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("calculate: %d %v", code, out)
		}
		return queries
	}
	add := func(from, to int) {
		for i := from; i < to; i++ {
			ext := "I-C" + strconv.Itoa(1000+i)
			e.db.Exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
				VALUES ($1, $2, $2, '2020-01-01', 'PERMANENT', 'TK/0', TRUE)`, companyID, ext)
			e.db.Exec(`INSERT INTO salary_structures (company_id, employee_external_id, base_salary, effective_start_date) VALUES ($1, $2, 9000000, '2020-01-01')`, companyID, ext)
			e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, late_minutes) VALUES ($1, $2, '2031-11-04', '2031-11-04 02:00+00', 30)`, companyID, ext)
		}
	}
	add(0, 5)
	small := measure()
	add(5, 70)
	large := measure()
	if small != large {
		t.Errorf("statement count grew with headcount: %d -> %d", small, large)
	}
	if large > 55 {
		t.Errorf("a calculation with the integration on should need a fixed handful of statements, used %d", large)
	}
}
