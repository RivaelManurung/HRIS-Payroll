package tests

import (
	"net/http"
	"strings"
	"testing"
)

func overtimeInput(t *testing.T, e *env) (amount int64, note string, n int) {
	t.Helper()
	rows, err := e.db.Query(`SELECT vi.amount, COALESCE(vi.notes, '') FROM variable_inputs vi JOIN pay_components pc ON pc.id = vi.pay_component_id
		WHERE vi.period_id = $1 AND vi.employee_external_id = 'I-001' AND pc.code = 'OVERTIME'`, inputPeriod)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		rows.Scan(&amount, &note)
		n++
	}
	return
}

func resetOvertime(t *testing.T, e *env, clock string) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM variable_inputs WHERE period_id = '` + inputPeriod + `'`,
		`DELETE FROM employee_requests WHERE employee_external_id = 'I-001'`,
		`DELETE FROM attendance_records WHERE employee_external_id = 'I-001'`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if clock != "" {
		if _, err := e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out) VALUES ($1, 'I-001', '2031-11-04', $2, $3)`,
			companyID, "2031-11-04 "+strings.Split(clock, "-")[0]+"+00", "2031-11-04 "+strings.Split(clock, "-")[1]+"+00"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOvertimeVerifyCapsPaidHoursToAttendance(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	t.Cleanup(func() {
		setAttendanceSettings(t, e, map[string]interface{}{"attendance.overtime_verify": "off"})
		e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'I-001'`)
	})
	path := "/api/admin/payroll/periods/" + inputPeriod + "/sync-inputs"
	// Default shift is 08:00-17:00 WIB (01:00-10:00 UTC). 2031-11-04 is a Tuesday.
	const clock = "01:00-12:00" // worked until 19:00 WIB: 2 h outside the shift

	setAttendanceSettings(t, e, map[string]interface{}{"attendance.overtime_verify": "off"})
	resetOvertime(t, e, clock)
	addRequest(t, e, "overtime", 2, 0, "2031-11-04", "approved")
	if code, out := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Fatalf("sync: %d %v", code, out)
	}
	want, _, _ := overtimeInput(t, e)
	if want <= 0 {
		t.Fatal("2 h overtime should pay something")
	}

	setAttendanceSettings(t, e, map[string]interface{}{"attendance.overtime_verify": "cap_to_attendance"})
	resetOvertime(t, e, clock)
	addRequest(t, e, "overtime", 3, 0, "2031-11-04", "approved")
	if code, out := e.call(hr, "POST", path, nil); code != http.StatusOK {
		t.Fatalf("sync: %d %v", code, out)
	}
	got, note, n := overtimeInput(t, e)
	if n != 1 || got != want {
		t.Errorf("capped amount = %d (n=%d), want the 2 h amount %d", got, n, want)
	}
	if !strings.Contains(note, "dibatasi") {
		t.Errorf("the difference must be written on the input: %q", note)
	}

	// Approved hours below what attendance shows are paid in full.
	resetOvertime(t, e, clock)
	addRequest(t, e, "overtime", 1, 0, "2031-11-04", "approved")
	e.call(hr, "POST", path, nil)
	if got, note, _ := overtimeInput(t, e); got >= want || got <= 0 || strings.Contains(note, "dibatasi") {
		t.Errorf("1 h approved must be paid as 1 h: amount %d note %q", got, note)
	}
}

func TestOvertimeVerifyPaysNothingWithoutAttendanceAndSaysWhy(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	t.Cleanup(func() { setAttendanceSettings(t, e, map[string]interface{}{"attendance.overtime_verify": "off"}) })
	setAttendanceSettings(t, e, map[string]interface{}{"attendance.overtime_verify": "cap_to_attendance"})
	resetOvertime(t, e, "")
	addRequest(t, e, "overtime", 2, 0, "2031-11-04", "approved")
	code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/sync-inputs", nil)
	if code != http.StatusOK {
		t.Fatalf("sync: %d %v", code, out)
	}
	if _, _, n := overtimeInput(t, e); n != 0 {
		t.Errorf("no attendance that day: nothing is paid, got %d inputs", n)
	}
	if out["overtime_unpaid"] != float64(1) {
		t.Errorf("the response reports the unpaid request: %v", out)
	}
	var detail string
	e.db.QueryRow(`SELECT changes_json::text FROM audit_logs WHERE action = 'SYNC_PAYROLL_INPUTS' AND entity_id = $1 ORDER BY created_at DESC LIMIT 1`, inputPeriod).Scan(&detail)
	if !strings.Contains(detail, "tanpa absensi") {
		t.Errorf("audit must record the reason: %s", detail)
	}
}
