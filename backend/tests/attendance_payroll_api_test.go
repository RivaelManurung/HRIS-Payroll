package tests

import (
	"net/http"
	"strings"
	"testing"
)

func rulesBody(date string, ded []map[string]interface{}, allow []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"effective_start": date, "deductions": ded, "allowances": allow}
}

func lateRule(value int) map[string]interface{} {
	return map[string]interface{}{"kind": "late", "method": "fixed_per_incident", "value": value, "grace_minutes": 10, "monthly_cap": nil}
}

func TestAttendancePayrollRulesAPI(t *testing.T) {
	e := newEnv(t)
	clearAttendanceRules(t, e)
	t.Cleanup(func() {
		clearAttendanceRules(t, e)
		e.db.Exec(`DELETE FROM payroll_periods WHERE year = 2046`)
	})
	const path = "/api/admin/attendance/payroll-rules"

	t.Run("only settings managers may write", func(t *testing.T) {
		for _, a := range []actor{employee, supervisor, auditor, finance} {
			if code, _ := e.call(a, "POST", path, rulesBody("2046-01-01", nil, nil)); code != http.StatusForbidden {
				t.Errorf("%s: want 403 got %d", a.role, code)
			}
		}
		if code, _ := e.call(employee, "GET", path, nil); code != http.StatusForbidden {
			t.Errorf("employee read: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", path, nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
	})

	t.Run("invalid rules are refused with a reason", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"kind": "absent", "method": "fixed_per_incident", "value": 1},
			{"kind": "late", "method": "percent_of_daily_wage", "value": 10001},
			{"kind": "late", "method": "per_minute", "value": -1},
			{"kind": "late", "method": "nope", "value": 1},
			{"kind": "late", "method": "per_minute", "value": 1, "grace_minutes": 500},
		}
		for i, d := range bad {
			if code, out := e.call(admin, "POST", path, rulesBody("2046-01-01", []map[string]interface{}{d}, nil)); code != http.StatusBadRequest || out["error"] == nil {
				t.Errorf("case %d: want 400 with a message, got %d %v", i, code, out)
			}
		}
		dup := rulesBody("2046-01-01", []map[string]interface{}{lateRule(1), lateRule(2)}, nil)
		if code, _ := e.call(admin, "POST", path, dup); code != http.StatusBadRequest {
			t.Errorf("duplicate kind: got %d", code)
		}
		zero := rulesBody("2046-01-01", nil, []map[string]interface{}{{"name": "X", "amount": 0, "applies_to": "present_day"}})
		if code, _ := e.call(admin, "POST", path, zero); code != http.StatusBadRequest {
			t.Errorf("zero allowance: got %d", code)
		}
		if code, _ := e.call(admin, "POST", path, rulesBody("bukan-tanggal", nil, nil)); code != http.StatusBadRequest {
			t.Errorf("bad date: got %d", code)
		}
	})

	t.Run("a valid version is stored, audited, listed and immutable", func(t *testing.T) {
		var auditsBefore int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'CREATE_ATTENDANCE_PAYROLL_RULES'`).Scan(&auditsBefore)
		body := rulesBody("2046-01-01", []map[string]interface{}{lateRule(25000)}, []map[string]interface{}{{"name": "Tunjangan Hadir", "amount": 5000, "applies_to": "present_day"}})
		if code, out := e.call(admin, "POST", path, body); code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		var audits int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'CREATE_ATTENDANCE_PAYROLL_RULES'`).Scan(&audits)
		if audits != auditsBefore+1 {
			t.Errorf("audit rows = %d", audits)
		}
		code, out := e.call(hr, "GET", path, nil)
		versions, _ := out["versions"].([]interface{})
		if code != http.StatusOK || len(versions) != 1 || out["earliest_effective"] != "2046-01-02" {
			t.Fatalf("list: %d %v", code, out)
		}
		if _, err := e.db.Exec(`UPDATE attendance_deduction_rules SET value = 1 WHERE company_id = $1`, companyID); err == nil {
			t.Error("rule rows must be append-only")
		}
		if _, err := e.db.Exec(`DELETE FROM attendance_rule_versions WHERE company_id = $1`, companyID); err == nil {
			t.Error("version headers must be append-only")
		}
	})

	t.Run("the next version must come after the last one", func(t *testing.T) {
		for _, d := range []string{"2046-01-01", "2045-06-01"} {
			if code, out := e.call(admin, "POST", path, rulesBody(d, nil, nil)); code != http.StatusUnprocessableEntity || out["error"] == nil {
				t.Errorf("%s: want 422 got %d %v", d, code, out)
			}
		}
		if code, out := e.call(admin, "POST", path, rulesBody("2046-03-01", nil, nil)); code != http.StatusCreated {
			t.Errorf("an empty version switches the rules off and is allowed: %d %v", code, out)
		}
	})

	t.Run("a locked period protects its dates", func(t *testing.T) {
		e.db.Exec(`INSERT INTO payroll_periods (company_id, name, year, month, start_date, end_date, status) VALUES ($1, 'Mei 2046', 2046, 5, '2046-05-01', '2046-05-31', 'locked')`, companyID)
		if code, out := e.call(admin, "POST", path, rulesBody("2046-05-15", nil, nil)); code != http.StatusUnprocessableEntity || !strings.Contains(out["error"].(string), "terkunci") {
			t.Errorf("want 422 about the locked period, got %d %v", code, out)
		}
		if code, out := e.call(admin, "POST", path, rulesBody("2046-06-01", nil, nil)); code != http.StatusCreated {
			t.Errorf("after the locked period: %d %v", code, out)
		}
	})
}

func TestAttendancePayrollPreviewIsReadOnly(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	var before int
	e.db.QueryRow(`SELECT (SELECT COUNT(*) FROM attendance_rule_versions) + (SELECT COUNT(*) FROM audit_logs)`).Scan(&before)
	e.at("Asia/Jakarta", corrWednesday, 12, 0)
	body := rulesBody("2046-01-01", []map[string]interface{}{lateRule(50000)}, []map[string]interface{}{{"name": "Hadir", "amount": 1000, "applies_to": "present_day"}})
	body["month"] = "2025-03"
	code, out := e.call(admin, "POST", "/api/admin/attendance/payroll-rules/preview", body)
	if code != http.StatusOK {
		t.Fatalf("preview: %d %v", code, out)
	}
	rows, _ := out["rows"].([]interface{})
	var found map[string]interface{}
	for _, r := range rows {
		if m := r.(map[string]interface{}); m["employee_id"] == "I-001" {
			found = m
		}
	}
	if found == nil {
		t.Fatalf("I-001 missing from the preview: %v", out)
	}
	// Late 25 min and 8 min (rule grace 10): one incident at 50,000; 4 present days at 1,000.
	if found["deduction"] != float64(50000) || found["allowance"] != float64(4000) {
		t.Errorf("preview amounts: %v", found)
	}
	var after int
	e.db.QueryRow(`SELECT (SELECT COUNT(*) FROM attendance_rule_versions) + (SELECT COUNT(*) FROM audit_logs)`).Scan(&after)
	if after != before {
		t.Errorf("a preview must write nothing: %d -> %d", before, after)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/attendance/payroll-rules/preview", body); code != http.StatusOK {
		t.Errorf("HR holds settings.manage: %d", code)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/attendance/payroll-rules/preview", body); code != http.StatusForbidden {
		t.Errorf("finance: want 403 got %d", code)
	}
}

func TestTeamTodayIsScopedToTheSupervisorsTeam(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	day := dstr(corrWednesday)
	e.db.Exec(`DELETE FROM attendance_records WHERE work_date = $1`, day)
	if _, err := e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, late_minutes) VALUES ($1, 'EMP-001', $2, ($2::date + time '01:30') AT TIME ZONE 'UTC', 30)`, companyID, day); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.db.Exec(`DELETE FROM attendance_records WHERE work_date = $1`, day) })

	code, out := e.call(supervisor, "GET", "/api/admin/attendance/team-today", nil)
	if code != http.StatusOK {
		t.Fatalf("supervisor: %d %v", code, out)
	}
	items, _ := out["items"].([]interface{})
	if len(items) != 1 || items[0].(map[string]interface{})["employee_id"] != "EMP-001" || items[0].(map[string]interface{})["status"] != "late" {
		t.Errorf("supervisor must see only EMP-001, late: %v", items)
	}
	if out["scope"] != "team" {
		t.Errorf("scope = %v", out["scope"])
	}

	code, out = e.call(hr, "GET", "/api/admin/attendance/team-today?status=not_yet", nil)
	if code != http.StatusOK || out["scope"] != "company" {
		t.Fatalf("hr: %d %v", code, out)
	}
	for _, it := range out["items"].([]interface{}) {
		if it.(map[string]interface{})["status"] != "not_yet" {
			t.Errorf("status filter ignored: %v", it)
		}
	}
	counts := out["counts"].(map[string]interface{})
	if counts["late"] != float64(1) || counts["total"].(float64) < 2 {
		t.Errorf("counts: %v", counts)
	}
	if code, _ := e.call(employee, "GET", "/api/admin/attendance/team-today", nil); code != http.StatusForbidden {
		t.Errorf("a non-supervisor employee: want 403 got %d", code)
	}
	if code, _ := e.call(hr, "GET", "/api/admin/attendance/team-today?q=zzzz-nobody", nil); code != http.StatusOK {
		t.Errorf("search: %d", code)
	}
}

func TestAttendanceRecapAndExport(t *testing.T) {
	e := newEnv(t)
	setupAttendancePayroll(t, e)
	addAttRules := func() {
		addAttRules(t, e, attVersion, [][]interface{}{{"late", "fixed_per_incident", 50000, 10, nil}}, nil)
	}
	e.at("Asia/Jakarta", corrWednesday, 12, 0)

	code, out := e.call(hr, "GET", "/api/admin/attendance/recap?month=2025-03&q=Ina+Input", nil)
	if code != http.StatusOK || out["integration"] != false {
		t.Fatalf("recap: %d %v", code, out)
	}
	items, _ := out["items"].([]interface{})
	if len(items) != 1 {
		t.Fatalf("search by name: %v", items)
	}
	row := items[0].(map[string]interface{})
	if row["late_count"] != float64(2) || row["late_minutes"] != float64(33) || row["early_leave_count"] != float64(1) ||
		row["present_days"] != float64(4) || row["leave_days"] != float64(1) || row["estimated_deduction"] != nil {
		t.Errorf("recap row (integration off, shift grace only): %v", row)
	}

	setAttendanceSettings(t, e, map[string]interface{}{"attendance.payroll_integration": "rules"})
	addAttRules()
	_, out = e.call(hr, "GET", "/api/admin/attendance/recap?month=2025-03&q=Ina+Input", nil)
	row = out["items"].([]interface{})[0].(map[string]interface{})
	if row["late_count"] != float64(1) || row["estimated_deduction"] != float64(50000) {
		t.Errorf("recap row (rules on): %v", row)
	}

	if code, _ := e.call(hr, "GET", "/api/admin/attendance/recap?month=2025-13", nil); code != http.StatusBadRequest {
		t.Errorf("bad month: %d", code)
	}
	if code, _ := e.call(employee, "GET", "/api/admin/attendance/recap", nil); code != http.StatusForbidden {
		t.Errorf("employee: %d", code)
	}

	code, body, hdr := e.raw(hr, "/api/admin/attendance/recap/export?month=2025-03&q=Ina+Input")
	if code != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") || !strings.Contains(string(body), "Ina Input") {
		t.Fatalf("csv export: %d %s", code, hdr.Get("Content-Type"))
	}
	code, body, hdr = e.raw(hr, "/api/admin/attendance/recap/export?month=2025-03&format=xlsx")
	if code != http.StatusOK || !strings.Contains(hdr.Get("Content-Type"), "spreadsheetml") || len(body) < 100 {
		t.Errorf("xlsx export: %d %s", code, hdr.Get("Content-Type"))
	}
	if code, _, _ := e.raw(auditor, "/api/admin/attendance/recap/export?month=2025-03"); code != http.StatusForbidden {
		t.Errorf("auditor holds attendance.view but not reports.export: got %d", code)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'EXPORT_REPORT' AND entity_id = 'attendance_recap'`).Scan(&n)
	if n < 2 {
		t.Errorf("every export is audited, got %d", n)
	}
}

func TestPortalAttendanceCarriesTheMonthSummary(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date >= '2047-01-01'`)
	if _, err := e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, late_minutes) VALUES ($1, 'EMP-001', '2047-03-04', '2047-03-04 02:00+00', 45)`, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date >= '2047-01-01'`)
	})
	code, out := e.call(employee, "GET", "/api/portal/attendance?month=2047-03", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	sum, _ := out["summary"].(map[string]interface{})
	if sum == nil || sum["present_days"] != float64(1) || sum["late_count"] != float64(1) || sum["integration"] != false {
		t.Errorf("summary: %v", sum)
	}
	if _, has := sum["estimated_deduction"]; has {
		t.Error("no estimate while the integration is off")
	}
}
