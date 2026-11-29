package tests

import (
	"net/http"
	"testing"
	"time"
)

func lastWeekday(e *env) string {
	for i := 3; i < 20; i++ {
		d := time.Now().AddDate(0, 0, -i)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		var holiday bool
		e.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM holidays WHERE date = $1)`, d.Format("2006-01-02")).Scan(&holiday)
		if !holiday {
			return d.Format("2006-01-02")
		}
	}
	return dayOffset(-3)
}

func TestSelfServiceClocking(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	wed := guardWednesday

	e.at("Asia/Jakarta", wed, 8, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusConflict {
		t.Errorf("out before in: want 409 got %d", code)
	}
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
		t.Fatalf("clock in: %d", code)
	}
	e.at("Asia/Jakarta", wed, 9, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusConflict {
		t.Errorf("second clock in: want 409 got %d", code)
	}
	e.at("Asia/Jakarta", wed, 17, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusOK {
		t.Errorf("clock out: want 200 got %d", code)
	}
	e.at("Asia/Jakarta", wed, 18, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusConflict {
		t.Errorf("second clock out: want 409 got %d", code)
	}
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-lunch", nil); code != http.StatusNotFound {
		t.Errorf("unknown action: want 404 got %d", code)
	}
	_, mine := e.call(employee, "GET", "/api/portal/attendance?month="+wed.Format("2006-01"), nil)
	if mine["today"] == nil || len(mine["records"].([]interface{})) != 1 {
		t.Errorf("my attendance: %v", mine)
	}
	// Someone else's records are never part of the response.
	_, other := e.call(otherEmp, "GET", "/api/portal/attendance?month="+wed.Format("2006-01"), nil)
	if len(other["records"].([]interface{})) != 0 {
		t.Errorf("another employee must not see them: %v", other)
	}
}

func TestAttendanceAdminRules(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id IN ('I-001', 'I-002')`)
	e.db.Exec(`DELETE FROM shift_assignments WHERE employee_external_id IN ('I-001', 'I-002')`)
	day := lastWeekday(e)
	correct := func(a actor, body map[string]interface{}) int {
		base := map[string]interface{}{"employee_external_id": "I-001", "work_date": day, "clock_in": "08:30", "clock_out": "16:00", "reason": "Lupa absen"}
		for k, v := range body {
			base[k] = v
		}
		code, _ := e.call(a, "PUT", "/api/admin/attendance/records", base)
		return code
	}

	t.Run("permissions and validation", func(t *testing.T) {
		if code, _ := e.call(finance, "GET", "/api/admin/attendance/daily", nil); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/attendance/daily?date="+day, nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
		if correct(auditor, nil) != http.StatusForbidden {
			t.Error("auditor must not correct records")
		}
		bad := []map[string]interface{}{
			{"reason": ""}, {"clock_in": "25:00"}, {"clock_out": "07:00"}, {"work_date": dayOffset(3)}, {"employee_external_id": "NOPE"},
		}
		for i, b := range bad {
			if code := correct(hr, b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})

	t.Run("a correction computes lateness against the default shift", func(t *testing.T) {
		if code := correct(hr, nil); code != http.StatusOK {
			t.Fatalf("correct: %d", code)
		}
		var late, early int
		e.db.QueryRow(`SELECT late_minutes, early_leave_minutes FROM attendance_records WHERE employee_external_id = 'I-001' AND work_date = $1`, day).Scan(&late, &early)
		// default shift 08:00-17:00 with 10 minutes grace: 08:30 is 30 minutes late, 16:00 leaves 60 minutes early
		if late != 30 || early != 60 {
			t.Errorf("late=%d early=%d", late, early)
		}
		_, daily := e.call(hr, "GET", "/api/admin/attendance/daily?date="+day, nil)
		var status string
		for _, it := range daily["items"].([]interface{}) {
			if m := it.(map[string]interface{}); m["employee_id"] == "I-001" {
				status = m["status"].(string)
			}
		}
		if status != "late" || daily["is_workday"] != true {
			t.Errorf("status=%q workday=%v", status, daily["is_workday"])
		}
		if daily["counts"].(map[string]interface{})["absent"] == nil {
			t.Error("employees without a record on a finished workday are absent")
		}
	})

	t.Run("shifts and assignments", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", "/api/admin/shifts", map[string]interface{}{"name": "N-Siang", "start": "09:00", "end": "18:00"}); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		e.db.Exec(`DELETE FROM shift_assignments WHERE shift_id IN (SELECT id FROM shifts WHERE name LIKE 'N-%')`)
		e.db.Exec(`DELETE FROM shifts WHERE name LIKE 'N-%'`)
		for i, b := range []map[string]interface{}{
			{"name": "N-Bad", "start": "09:00", "end": "09:00"}, {"name": "", "start": "09:00", "end": "18:00"}, {"name": "N-Bad2", "start": "9am", "end": "18:00"},
		} {
			if code, _ := e.call(hr, "POST", "/api/admin/shifts", b); code != http.StatusBadRequest {
				t.Errorf("bad shift %d: want 400 got %d", i, code)
			}
		}
		code, out := e.call(hr, "POST", "/api/admin/shifts", map[string]interface{}{"name": "N-Siang", "start": "09:00", "end": "18:00", "grace_minutes": 5})
		if code != http.StatusOK {
			t.Fatalf("create: %d %v", code, out)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/shifts", map[string]interface{}{"name": "N-Siang", "start": "09:00", "end": "18:00"}); code != http.StatusConflict {
			t.Errorf("duplicate name: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/shifts/assign", map[string]interface{}{"employee_external_id": "I-001", "shift_id": out["id"], "effective_from": dayOffset(-60)}); code != http.StatusOK {
			t.Fatalf("assign: %d", code)
		}
		correct(hr, map[string]interface{}{"clock_in": "09:04", "clock_out": "18:00"})
		var late int
		e.db.QueryRow(`SELECT late_minutes FROM attendance_records WHERE employee_external_id = 'I-001' AND work_date = $1`, day).Scan(&late)
		if late != 0 {
			t.Errorf("09:04 is inside the 5 minute grace of the assigned shift, late=%d", late)
		}
		var defaults int
		e.db.QueryRow(`SELECT COUNT(*) FROM shifts WHERE company_id = $1 AND is_default`, companyID).Scan(&defaults)
		if defaults != 1 {
			t.Errorf("exactly one default shift, got %d", defaults)
		}
	})

	t.Run("trend", func(t *testing.T) {
		_, trend := e.callList(hr, "/api/admin/attendance/trend?days=14")
		if len(trend) == 0 {
			t.Error("a 14 day window contains workdays")
		}
		for _, d := range trend {
			if r := d["rate"].(float64); r < 0 || r > 100 {
				t.Errorf("rate out of range: %v", d)
			}
		}
	})
}
