package tests

import (
	"net/http"
	"testing"
	"time"
)

// Fixed far-future dates keep the guard tests independent of today's weekday and of any real calendar rows.
var guardWednesday = func() time.Time {
	d := time.Date(2031, 3, 1, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}()

func (e *env) clockAt(loc string, d time.Time, h, m int) time.Time {
	e.t.Helper()
	l, err := time.LoadLocation(loc)
	if err != nil {
		e.t.Fatal(err)
	}
	at := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, l)
	e.srv.Clock = func() time.Time { return at }
	e.t.Cleanup(func() { e.srv.Clock = nil })
	return at
}

func (e *env) at(loc string, d time.Time, h, m int) { e.clockAt(loc, d, h, m) }

func (e *env) resetAttendance(t *testing.T) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM attendance_records WHERE employee_external_id IN ('EMP-001', 'EMP-002')`,
		`DELETE FROM shift_assignments WHERE employee_external_id IN ('EMP-001', 'EMP-002')`,
		`DELETE FROM holidays WHERE company_id IS NOT NULL OR year >= 2030`,
		`DELETE FROM company_settings WHERE key LIKE 'attendance.%'`,
		`UPDATE companies SET timezone = 'Asia/Jakarta'`,
		`DELETE FROM shift_assignments WHERE shift_id IN (SELECT id FROM shifts WHERE name LIKE 'G-%')`,
		`DELETE FROM shifts WHERE name LIKE 'G-%'`,
		`UPDATE shifts SET is_active = TRUE`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("reset: %v", err)
		}
	}
	t.Cleanup(func() {
		e.db.Exec(`UPDATE companies SET timezone = 'Asia/Jakarta'`)
		e.db.Exec(`DELETE FROM company_settings WHERE key LIKE 'attendance.%'`)
		e.db.Exec(`DELETE FROM shift_assignments WHERE employee_external_id IN ('EMP-001', 'EMP-002')`)
		e.db.Exec(`DELETE FROM shift_assignments WHERE shift_id IN (SELECT id FROM shifts WHERE name LIKE 'G-%')`)
		e.db.Exec(`DELETE FROM shifts WHERE name LIKE 'G-%'`)
	})
}

func (e *env) setSetting(t *testing.T, key string, value interface{}) {
	t.Helper()
	if code, out := e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{key: value}}); code != http.StatusOK {
		t.Fatalf("setting %s: %d %v", key, code, out)
	}
}

func (e *env) auditCount(action, code string) int {
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND ($2 = '' OR changes_json->>'code' = $2)`, action, code).Scan(&n)
	return n
}

func (e *env) newShift(t *testing.T, name, start, end string) string {
	t.Helper()
	code, out := e.call(hr, "POST", "/api/admin/shifts", map[string]interface{}{"name": name, "start": start, "end": end})
	if code != http.StatusOK {
		t.Fatalf("shift %s: %d %v", name, code, out)
	}
	return out["id"].(string)
}

func (e *env) assign(t *testing.T, ext, shiftID, from string) {
	t.Helper()
	if code, out := e.call(hr, "POST", "/api/admin/shifts/assign", map[string]interface{}{"employee_external_id": ext, "shift_id": shiftID, "effective_from": from}); code != http.StatusOK {
		t.Fatalf("assign: %d %v", code, out)
	}
}

func TestClockGuardsOnAnOrdinaryWorkday(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday

	e.at("Asia/Jakarta", wed, 8, 5)
	code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", map[string]interface{}{"clock_in": "01:00"})
	if code != http.StatusCreated {
		t.Fatalf("clock in: %d %v", code, out)
	}
	var startMin, endMin, grace int
	var late int
	e.db.QueryRow(`SELECT shift_start_min, shift_end_min, shift_grace_min, late_minutes FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, wed).Scan(&startMin, &endMin, &grace, &late)
	if startMin != 480 || endMin != 1020 || grace != 10 || late != 0 {
		t.Errorf("shift copy / lateness: %d %d %d late=%d (a client supplied time must be ignored)", startMin, endMin, grace, late)
	}
	if e.auditCount("CLOCK_IN", "") == 0 {
		t.Error("clock in must be audited")
	}

	t.Run("a double click returns the same result", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 8, 5)
		e.srv.Clock = func() time.Time {
			return time.Date(wed.Year(), wed.Month(), wed.Day(), 8, 5, 3, 0, mustLoc(t, "Asia/Jakarta"))
		}
		code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
		if code != http.StatusOK || out["replay"] != true {
			t.Errorf("replay: %d %v", code, out)
		}
	})
	t.Run("a second clock in later is a structured 409 carrying the record", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 10, 0)
		code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
		if code != http.StatusConflict || out["code"] != "ALREADY_CLOCKED_IN" || out["record"] == nil || out["error"] == "" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("clock out right after clock in is too soon", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 8, 20)
		code, out := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil)
		if code != http.StatusUnprocessableEntity || out["code"] != "TOO_SOON" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("clock out at the end of the shift", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 16, 0)
		code, out := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil)
		if code != http.StatusOK {
			t.Fatalf("%d %v", code, out)
		}
		var early int
		e.db.QueryRow(`SELECT early_leave_minutes FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, wed).Scan(&early)
		if early != 60 {
			t.Errorf("early leave = %d", early)
		}
		if e.auditCount("CLOCK_OUT", "") == 0 {
			t.Error("clock out must be audited")
		}
	})
	t.Run("a second clock out is a structured 409", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 17, 0)
		code, out := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil)
		if code != http.StatusConflict || out["code"] != "ALREADY_CLOCKED_OUT" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("clock out without clock in", func(t *testing.T) {
		e.at("Asia/Jakarta", wed, 17, 0)
		code, out := e.call(otherEmp, "POST", "/api/portal/attendance/clock-out", nil)
		if code != http.StatusConflict || out["code"] != "NOT_CLOCKED_IN" {
			t.Errorf("%d %v", code, out)
		}
	})
}

func mustLoc(t *testing.T, name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestClockRejectionsAreStructuredAndAudited(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday
	sunday := wed.AddDate(0, 0, 4)
	if sunday.Weekday() != time.Sunday {
		t.Fatal("fixture date")
	}
	reject := func(a actor, want int, code string) map[string]interface{} {
		t.Helper()
		before := e.auditCount("CLOCK_REJECTED", code)
		c, out := e.call(a, "POST", "/api/portal/attendance/clock-in", nil)
		if c != want || out["code"] != code {
			t.Errorf("want %d %s got %d %v", want, code, c, out)
		}
		if msg, _ := out["error"].(string); msg == "" {
			t.Errorf("%s needs an Indonesian message", code)
		}
		if e.auditCount("CLOCK_REJECTED", code) != before+1 {
			t.Errorf("%s rejection not audited", code)
		}
		return out
	}

	t.Run("Sunday is not a workday, unless overtime was approved", func(t *testing.T) {
		e.at("Asia/Jakarta", sunday, 18, 44)
		reject(employee, http.StatusUnprocessableEntity, "NOT_WORKDAY")
		e.db.Exec(`INSERT INTO employee_requests (company_id, employee_external_id, type, hours, request_date, reason, status) VALUES ($1, 'EMP-001', 'overtime', 3, $2, 'Uji', 'approved')`, companyID, sunday)
		t.Cleanup(func() { e.db.Exec(`DELETE FROM employee_requests`) })
		e.at("Asia/Jakarta", sunday, 9, 0)
		if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
			t.Errorf("approved overtime opens the day: %d %v", code, out)
		}
	})
	t.Run("a calendar holiday blocks, the policy can allow it", func(t *testing.T) {
		e.db.Exec(`INSERT INTO holidays (company_id, date, name, year, kind) VALUES ($1, $2, 'Libur Uji', 2031, 'company')`, companyID, wed)
		e.at("Asia/Jakarta", wed, 8, 0)
		reject(employee, http.StatusUnprocessableEntity, "HOLIDAY")
		e.setSetting(t, "attendance.holiday_clock_policy", "allow")
		if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
			t.Errorf("policy allow: %d %v", code, out)
		}
		e.db.Exec(`UPDATE holidays SET is_active = FALSE WHERE name = 'Libur Uji'`)
		e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001'`)
		e.setSetting(t, "attendance.holiday_clock_policy", "reject_unless_overtime_approved")
		if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
			t.Errorf("a deactivated holiday no longer blocks: %d %v", code, out)
		}
	})
	t.Run("approved leave blocks, a half day does not", func(t *testing.T) {
		e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-002'`)
		var leaveType string
		e.db.QueryRow(`SELECT id::text FROM leave_types LIMIT 1`).Scan(&leaveType)
		e.db.Exec(`INSERT INTO leave_requests (company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status) VALUES ($1, 'EMP-002', $2, $3, $3, 1, 'Uji', 'approved')`, companyID, leaveType, wed)
		e.at("Asia/Jakarta", wed, 8, 0)
		reject(otherEmp, http.StatusUnprocessableEntity, "ON_LEAVE")
		e.db.Exec(`UPDATE leave_requests SET is_half_day = TRUE, half_day_portion = 'first_half', total_days = 0.5 WHERE employee_external_id = 'EMP-002'`)
		if code, out := e.call(otherEmp, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
			t.Errorf("half-day leave may clock in for the rest of the day: %d %v", code, out)
		}
	})
	t.Run("outside the window", func(t *testing.T) {
		e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001'`)
		e.db.Exec(`DELETE FROM holidays`)
		e.at("Asia/Jakarta", wed, 5, 0)
		reject(employee, http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
		e.at("Asia/Jakarta", wed, 18, 44)
		reject(employee, http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
		e.setSetting(t, "attendance.clock_in_window_before_min", 0)
		e.at("Asia/Jakarta", wed, 7, 30)
		reject(employee, http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
	})
	t.Run("no shift for the employee", func(t *testing.T) {
		e.db.Exec(`DELETE FROM company_settings WHERE key LIKE 'attendance.%'`)
		id := e.newShift(t, "G-Mati", "09:00", "18:00")
		e.assign(t, "EMP-001", id, dayOffset(-400))
		e.call(hr, "PUT", "/api/admin/shifts/"+id, map[string]interface{}{"name": "G-Mati", "start": "09:00", "end": "18:00", "is_active": false})
		e.at("Asia/Jakarta", wed, 9, 0)
		out := reject(employee, http.StatusUnprocessableEntity, "NO_SHIFT")
		if msg, _ := out["error"].(string); !contains(msg, "HR") {
			t.Errorf("message must tell the employee to contact HR: %q", msg)
		}
	})
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestNightShiftCrossesMidnightEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday
	id := e.newShift(t, "G-Malam", "22:00", "06:00")
	e.assign(t, "EMP-001", id, dayOffset(-400))

	e.at("Asia/Jakarta", wed, 22, 5)
	if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
		t.Fatalf("clock in: %d %v", code, out)
	}
	e.at("Asia/Jakarta", wed.AddDate(0, 0, 1), 5, 0)
	_, today := e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if today["work_date"] != wed.Format("2006-01-02") || today["action"] != "clock_out" {
		t.Errorf("after midnight the open shift still belongs to the day it started: %v", today)
	}
	if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusOK {
		t.Fatalf("clock out after midnight: %d %v", code, out)
	}
	var workDate time.Time
	var late, early int
	e.db.QueryRow(`SELECT work_date, late_minutes, early_leave_minutes FROM attendance_records WHERE employee_external_id = 'EMP-001' ORDER BY work_date DESC LIMIT 1`).Scan(&workDate, &late, &early)
	if workDate.Format("2006-01-02") != wed.Format("2006-01-02") || late != 0 || early != 60 {
		t.Errorf("work date %v late=%d early=%d", workDate, late, early)
	}
	if code, out := e.call(hr, "POST", "/api/admin/shifts", map[string]interface{}{"name": "G-Nol", "start": "08:00", "end": "08:00"}); code != http.StatusBadRequest {
		t.Errorf("a zero length shift is refused: %d %v", code, out)
	}
}

func TestCompanyTimezoneDecidesTheBusinessDate(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday
	e.setSetting(t, "attendance.clock_in_window_before_min", 0)

	// 08:05 local time in each zone, expressed as the UTC instant the server sees.
	for _, c := range []struct {
		zone string
		utc  time.Time
	}{
		{"Asia/Jakarta", time.Date(2031, wed.Month(), wed.Day(), 1, 5, 0, 0, time.UTC)},
		{"Asia/Makassar", time.Date(2031, wed.Month(), wed.Day(), 0, 5, 0, 0, time.UTC)},
		{"Asia/Jayapura", time.Date(2031, wed.Month(), wed.Day()-1, 23, 5, 0, 0, time.UTC)},
	} {
		t.Run(c.zone, func(t *testing.T) {
			e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001'`)
			if _, err := e.db.Exec(`UPDATE companies SET timezone = $1`, c.zone); err != nil {
				t.Fatal(err)
			}
			e.srv.Clock = func() time.Time { return c.utc }
			t.Cleanup(func() { e.srv.Clock = nil })
			code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
			if code != http.StatusCreated {
				t.Fatalf("08:05 local in %s: %d %v", c.zone, code, out)
			}
			var d time.Time
			var late int
			e.db.QueryRow(`SELECT work_date, late_minutes FROM attendance_records WHERE employee_external_id = 'EMP-001'`).Scan(&d, &late)
			if d.Format("2006-01-02") != wed.Format("2006-01-02") || late != 0 {
				t.Errorf("work date %s late %d", d.Format("2006-01-02"), late)
			}
		})
	}

	t.Run("the date flips at local midnight", func(t *testing.T) {
		instant := time.Date(2031, wed.Month(), wed.Day(), 16, 30, 0, 0, time.UTC) // 23:30 WIB, 00:30 WITA, 01:30 WIT
		for zone, want := range map[string]string{"Asia/Jakarta": wed.Format("2006-01-02"), "Asia/Makassar": wed.AddDate(0, 0, 1).Format("2006-01-02"), "Asia/Jayapura": wed.AddDate(0, 0, 1).Format("2006-01-02")} {
			e.db.Exec(`UPDATE companies SET timezone = $1`, zone)
			e.srv.Clock = func() time.Time { return instant }
			_, today := e.call(employee, "GET", "/api/portal/attendance/today", nil)
			if today["work_date"] != want || today["timezone"] != zone {
				t.Errorf("%s: work_date=%v timezone=%v want %s", zone, today["work_date"], today["timezone"], want)
			}
		}
		e.srv.Clock = nil
	})
}

func TestTodayStatusDrivesTheButtons(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday

	e.at("Asia/Jakarta", wed, 7, 0)
	_, s := e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if s["action"] != "clock_in" || s["server_time"] == nil || s["shift"] == nil || s["window"] == nil || s["day"].(map[string]interface{})["kind"] != "workday" {
		t.Errorf("before clocking in: %v", s)
	}
	e.at("Asia/Jakarta", wed, 8, 0)
	e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
	e.at("Asia/Jakarta", wed, 8, 10)
	_, s = e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if s["action"] != "none" || s["reason_code"] != "TOO_SOON" || s["reason"] == "" {
		t.Errorf("ten minutes in: %v", s)
	}
	e.at("Asia/Jakarta", wed, 12, 0)
	_, s = e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if s["action"] != "clock_out" {
		t.Errorf("midday: %v", s)
	}
	e.call(employee, "POST", "/api/portal/attendance/clock-out", nil)
	e.at("Asia/Jakarta", wed, 13, 0)
	_, s = e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if s["action"] != "none" || s["reason_code"] != "ALREADY_CLOCKED_OUT" {
		t.Errorf("done for the day: %v", s)
	}
	e.at("Asia/Jakarta", wed.AddDate(0, 0, 4), 10, 0)
	_, s = e.call(employee, "GET", "/api/portal/attendance/today", nil)
	if s["action"] != "none" || s["reason_code"] != "NOT_WORKDAY" || s["day"].(map[string]interface{})["kind"] != "rest_day" {
		t.Errorf("sunday: %v", s)
	}
}

func TestEditingAShiftNeverRewritesHistory(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday
	id := e.newShift(t, "G-Edit", "08:00", "17:00")
	e.assign(t, "EMP-001", id, dayOffset(-400))
	e.at("Asia/Jakarta", wed, 8, 0)
	e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)

	e.call(hr, "PUT", "/api/admin/shifts/"+id, map[string]interface{}{"name": "G-Edit", "start": "10:00", "end": "19:00"})
	e.at("Asia/Jakarta", wed, 16, 0)
	if code, out := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	var early, startMin int
	e.db.QueryRow(`SELECT early_leave_minutes, shift_start_min FROM attendance_records WHERE employee_external_id = 'EMP-001'`).Scan(&early, &startMin)
	if early != 60 || startMin != 480 {
		t.Errorf("early leave must follow the shift as it was when the day started: early=%d start=%d", early, startMin)
	}
}

func TestShiftToleranceFallsBackToTheCompanySetting(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday
	e.setSetting(t, "attendance.late_grace_min", 20)
	code, out := e.call(hr, "POST", "/api/admin/shifts", map[string]interface{}{"name": "G-Grace", "start": "08:00", "end": "17:00", "grace_minutes": nil})
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	e.assign(t, "EMP-001", out["id"].(string), dayOffset(-400))
	e.at("Asia/Jakarta", wed, 8, 18)
	e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
	var late int
	e.db.QueryRow(`SELECT late_minutes FROM attendance_records WHERE employee_external_id = 'EMP-001'`).Scan(&late)
	if late != 0 {
		t.Errorf("18 minutes is inside the 20 minute company tolerance, late=%d", late)
	}
}
