package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// corrWednesday sits in a year no other fixture uses, so the periods created here never collide with theirs.
var corrWednesday = func() time.Time {
	d := time.Date(2047, 3, 10, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}()

func dstr(d time.Time) string { return d.Format("2006-01-02") }

func (e *env) corrSetup(t *testing.T) {
	t.Helper()
	e.resetAttendance(t)
	clean := func() {
		purgeSQL(t, e.db,
			`DELETE FROM attendance_record_history WHERE company_id = '`+companyID+`'`,
			`DELETE FROM attendance_correction_requests WHERE company_id = '`+companyID+`'`,
			`DELETE FROM attendance_records WHERE employee_external_id IN ('EMP-001', 'EMP-002', 'EMP-HR-01') AND work_date >= '2047-01-01'`,
			`DELETE FROM payroll_periods WHERE year = 2047`,
			`DELETE FROM notifications`,
		)
	}
	clean()
	t.Cleanup(clean)
	e.at("Asia/Jakarta", corrWednesday, 12, 0)
}

func (e *env) corrPeriod(t *testing.T, status string) string {
	t.Helper()
	var id string
	if err := e.db.QueryRow(`INSERT INTO payroll_periods (company_id, name, year, month, start_date, end_date, status)
		VALUES ($1, 'Maret 2047', 2047, 3, '2047-03-01', '2047-03-31', $2) RETURNING id::text`, companyID, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) file(a actor, body map[string]interface{}) (int, map[string]interface{}) {
	base := map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -1)), "clock_in": "08:30", "clock_out": "16:00", "reason": "Lupa absen kemarin"}
	for k, v := range body {
		base[k] = v
	}
	return e.call(a, "POST", "/api/portal/attendance/corrections", base)
}

func TestCorrectionRequestSubmission(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)

	t.Run("validation", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"reason": "pendek"}, {"clock_in": "25:00"}, {"clock_in": ""}, {"clock_out": "07:00"},
			{"work_date": dstr(corrWednesday.AddDate(0, 0, 1))}, {"work_date": "bukan tanggal"},
		}
		for i, b := range bad {
			if code, out := e.file(employee, b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d %v", i, code, out)
			}
		}
	})

	t.Run("older than the window is refused with a code", func(t *testing.T) {
		code, out := e.file(employee, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -8))})
		if code != http.StatusUnprocessableEntity || out["code"] != "CORRECTION_WINDOW" {
			t.Errorf("want 422 CORRECTION_WINDOW got %d %v", code, out)
		}
		if code, _ := e.file(employee, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -7))}); code != http.StatusCreated {
			t.Errorf("exactly 7 days back is allowed, got %d", code)
		}
	})

	t.Run("the window is a company setting", func(t *testing.T) {
		for _, bad := range []int{0, 61} {
			if code, _ := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"attendance.correction_max_days_back": bad}}); code != http.StatusBadRequest {
				t.Errorf("max days back %d: want 400 got %d", bad, code)
			}
		}
		if code, out := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"attendance.correction_max_days_back": 2}}); code != http.StatusOK {
			t.Fatalf("settings: %d %v", code, out)
		}
		if code, out := e.file(otherEmp, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -3))}); code != http.StatusUnprocessableEntity || out["code"] != "CORRECTION_WINDOW" {
			t.Errorf("3 days back with a 2 day window: %d %v", code, out)
		}
	})

	t.Run("one pending request per day and employee", func(t *testing.T) {
		day := dstr(corrWednesday.AddDate(0, 0, -2))
		if code, out := e.file(employee, map[string]interface{}{"work_date": day}); code != http.StatusCreated {
			t.Fatalf("first: %d %v", code, out)
		}
		if code, _ := e.file(employee, map[string]interface{}{"work_date": day}); code != http.StatusConflict {
			t.Errorf("second pending: want 409 got %d", code)
		}
	})

	t.Run("a locked or paid period refuses the request and names itself", func(t *testing.T) {
		e.db.Exec(`DELETE FROM company_settings WHERE key = 'attendance.correction_max_days_back'`)
		for _, status := range []string{"locked", "paid"} {
			purgeSQL(t, e.db, `DELETE FROM payroll_periods WHERE year = 2047`)
			e.corrPeriod(t, status)
			code, out := e.file(otherEmp, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -4))})
			msg, _ := out["error"].(string)
			if code != http.StatusUnprocessableEntity || out["code"] != "PERIOD_LOCKED" || !strings.Contains(msg, "Maret 2047") {
				t.Errorf("%s: want 422 PERIOD_LOCKED naming the period, got %d %v", status, code, out)
			}
		}
	})
}

func TestCorrectionListAndCancel(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	_, mine := e.file(employee, nil)
	id, _ := mine["id"].(string)
	if id == "" {
		t.Fatalf("submit: %v", mine)
	}

	code, _ := e.call(employee, "GET", "/api/portal/attendance/corrections", nil)
	if code != http.StatusOK {
		t.Fatalf("list own: %d", code)
	}
	rows := e.getRows(employee, "/api/portal/attendance/corrections")
	if len(rows) != 1 || rows[0]["status"] != "pending" || rows[0]["requested_clock_in"] != "08:30" {
		t.Errorf("own list: %v", rows)
	}
	if other := e.getRows(otherEmp, "/api/portal/attendance/corrections"); len(other) != 0 {
		t.Errorf("someone else's requests leaked: %v", other)
	}

	if code, _ := e.call(otherEmp, "POST", "/api/portal/attendance/corrections/"+id+"/cancel", nil); code != http.StatusNotFound {
		t.Errorf("cancelling another employee's request: want 404 got %d", code)
	}
	if code, out := e.call(employee, "POST", "/api/portal/attendance/corrections/"+id+"/cancel", nil); code != http.StatusOK {
		t.Fatalf("cancel: %d %v", code, out)
	}
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/corrections/"+id+"/cancel", nil); code != http.StatusConflict {
		t.Errorf("second cancel: want 409 got %d", code)
	}
	if code, _ := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusConflict {
		t.Errorf("deciding a cancelled request: want 409 got %d", code)
	}
	if code, _ := e.file(employee, nil); code != http.StatusCreated {
		t.Errorf("a cancelled request frees the day for a new one, got %d", code)
	}
}

func TestCorrectionApprovalWritesRecordHistoryEventAndAudit(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	day := dstr(corrWednesday.AddDate(0, 0, -1))
	_, filed := e.file(employee, nil)
	id := filed["id"].(string)

	t.Run("who may decide", func(t *testing.T) {
		if code, _ := e.call(employee, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("the employee approving their own request: want 403 got %d", code)
		}
		if code, _ := e.call(otherEmp, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("an unrelated employee: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("an auditor holds attendance.view only: want 403 got %d", code)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, day).Scan(&n)
		if n != 0 {
			t.Error("a refused decision must not write a record")
		}
	})

	t.Run("the direct supervisor approves", func(t *testing.T) {
		code, out := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+id+"/approve", map[string]interface{}{"note": "Sesuai catatan"})
		if code != http.StatusOK {
			t.Fatalf("approve: %d %v", code, out)
		}
		var late, early int
		var source string
		var recordID string
		e.db.QueryRow(`SELECT id::text, late_minutes, early_leave_minutes, source FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, day).Scan(&recordID, &late, &early, &source)
		// default shift 08:00-17:00, 10 minutes grace: 08:30 is 30 late, 16:00 leaves 60 early
		if late != 30 || early != 60 || source != "correction" {
			t.Errorf("late=%d early=%d source=%s", late, early, source)
		}
		var status string
		var decidedBy *string
		e.db.QueryRow(`SELECT status, decided_by::text FROM attendance_correction_requests WHERE id = $1`, id).Scan(&status, &decidedBy)
		if status != "approved" || decidedBy == nil || *decidedBy != supervisor.userID {
			t.Errorf("request after approval: %s %v", status, decidedBy)
		}
		var kind string
		var before, after *string
		var hist int
		e.db.QueryRow(`SELECT COUNT(*) FROM attendance_record_history WHERE record_id = $1`, recordID).Scan(&hist)
		e.db.QueryRow(`SELECT change_kind, before::text, after::text FROM attendance_record_history WHERE record_id = $1 AND request_id = $2`, recordID, id).Scan(&kind, &before, &after)
		if hist != 1 || kind != "correction" || before != nil || after == nil || !strings.Contains(*after, `"late_minutes": 30`) {
			t.Errorf("history: n=%d kind=%s before=%v after=%v", hist, kind, before, after)
		}
		var events int
		e.db.QueryRow(`SELECT COUNT(*) FROM attendance_events WHERE record_id = $1 AND kind = 'correction'`, recordID).Scan(&events)
		if events != 1 {
			t.Errorf("correction event rows: %d", events)
		}
		if e.auditCount("APPROVE_ATTENDANCE_CORRECTION", "") < 1 {
			t.Error("the approval must be audited")
		}
		var notified int
		e.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND title LIKE '%disetujui%'`, employee.userID).Scan(&notified)
		if notified != 1 {
			t.Errorf("the requester must be notified, got %d", notified)
		}
		if code, _ := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusConflict {
			t.Errorf("deciding twice: want 409 got %d", code)
		}
	})

	t.Run("a second correction keeps the first as the before image", func(t *testing.T) {
		_, second := e.file(employee, map[string]interface{}{"clock_in": "08:05", "clock_out": "17:00", "reason": "Salah catat jam masuk"})
		if code, out := e.call(hr, "POST", "/api/admin/attendance/corrections/"+second["id"].(string)+"/approve", nil); code != http.StatusOK {
			t.Fatalf("hr approve: %d %v", code, out)
		}
		var n int
		var before string
		e.db.QueryRow(`SELECT COUNT(*) FROM attendance_record_history h JOIN attendance_records r ON r.id = h.record_id WHERE r.employee_external_id = 'EMP-001' AND r.work_date = $1`, day).Scan(&n)
		e.db.QueryRow(`SELECT before::text FROM attendance_record_history WHERE request_id = $1`, second["id"]).Scan(&before)
		if n != 2 || !strings.Contains(before, `"late_minutes": 30`) {
			t.Errorf("history rows %d, before image %s", n, before)
		}
	})
}

func TestCorrectionDeciderRules(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)

	t.Run("an attendance.manage holder cannot approve their own request", func(t *testing.T) {
		_, filed := e.file(hr, nil)
		id, _ := filed["id"].(string)
		if id == "" {
			t.Fatalf("hr filing: %v", filed)
		}
		code, out := e.call(hr, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil)
		if msg, _ := out["error"].(string); code != http.StatusForbidden || msg == "" {
			t.Errorf("want 403 with a message, got %d %v", code, out)
		}
		if code, _ := e.call(admin, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusOK {
			t.Errorf("another manager can approve it: %d", code)
		}
	})

	t.Run("reject needs a reason", func(t *testing.T) {
		_, filed := e.file(otherEmp, nil)
		id := filed["id"].(string)
		if code, _ := e.call(hr, "POST", "/api/admin/attendance/corrections/"+id+"/reject", map[string]interface{}{"note": "kurang"}); code != http.StatusBadRequest {
			t.Errorf("short reject reason: want 400 got %d", code)
		}
		if code, out := e.call(hr, "POST", "/api/admin/attendance/corrections/"+id+"/reject", map[string]interface{}{"note": "Tidak ada bukti pendukung"}); code != http.StatusOK {
			t.Fatalf("reject: %d %v", code, out)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM attendance_records WHERE employee_external_id = 'EMP-002'`).Scan(&n)
		if n != 0 {
			t.Error("a rejected request must not write a record")
		}
		var notified int
		e.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND title LIKE '%ditolak%'`, otherEmp.userID).Scan(&notified)
		if notified != 1 {
			t.Errorf("the requester must hear about the rejection, got %d", notified)
		}
	})

	t.Run("the supervisor of another employee cannot decide", func(t *testing.T) {
		_, filed := e.file(otherEmp, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -2))})
		if code, _ := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+filed["id"].(string)+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("EMP-002 is not on the supervisor's team: want 403 got %d", code)
		}
	})
}

func TestCorrectionListScope(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	e.file(employee, nil)
	e.file(otherEmp, nil)

	if rows := e.getRows(hr, "/api/admin/attendance/corrections"); len(rows) != 2 {
		t.Errorf("attendance.manage sees everyone's: %d", len(rows))
	}
	rows := e.getRows(supervisor, "/api/admin/attendance/corrections")
	if len(rows) != 1 || rows[0]["employee_id"] != "EMP-001" {
		t.Errorf("a supervisor sees only the team: %v", rows)
	}
	if rows := e.getRows(auditor, "/api/admin/attendance/corrections"); len(rows) != 0 {
		t.Errorf("a viewer who manages no one sees nothing: %v", rows)
	}
	if rows := e.getRows(hr, "/api/admin/attendance/corrections?status=approved"); len(rows) != 0 {
		t.Errorf("status filter: %v", rows)
	}
	if rows := e.getRows(hr, "/api/admin/attendance/corrections?employee=EMP-002"); len(rows) != 1 {
		t.Errorf("employee filter: %v", rows)
	}
	if rows := e.getRows(hr, "/api/admin/attendance/corrections?from="+dstr(corrWednesday)+"&to="+dstr(corrWednesday)); len(rows) != 0 {
		t.Errorf("date filter: %v", rows)
	}
	if rows := e.getRows(hr, "/api/admin/attendance/corrections?limit=1&page=2"); len(rows) != 1 {
		t.Errorf("pagination: %v", rows)
	}
}

func TestHRDirectCorrectionRules(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	day := dstr(corrWednesday.AddDate(0, 0, -1))
	put := func(a actor, body map[string]interface{}) (int, map[string]interface{}) {
		base := map[string]interface{}{"employee_external_id": "EMP-001", "work_date": day, "clock_in": "08:30", "clock_out": "16:00", "reason": "Lupa absen kemarin"}
		for k, v := range body {
			base[k] = v
		}
		return e.call(a, "PUT", "/api/admin/attendance/records", base)
	}

	if code, out := put(hr, map[string]interface{}{"reason": "terlalu"}); code != http.StatusBadRequest {
		t.Errorf("a reason under 10 characters: want 400 got %d %v", code, out)
	}
	if code, out := put(hr, map[string]interface{}{"employee_external_id": "EMP-HR-01"}); code != http.StatusForbidden {
		t.Errorf("HR correcting themselves: want 403 got %d %v", code, out)
	}
	if code, out := put(hr, map[string]interface{}{"work_date": dstr(corrWednesday.AddDate(0, 0, -9))}); code != http.StatusUnprocessableEntity || out["code"] != "CORRECTION_WINDOW" {
		t.Errorf("beyond the window: %d %v", code, out)
	}
	auditedBefore := e.auditCount("CORRECT_ATTENDANCE", "")
	if code, out := put(hr, nil); code != http.StatusOK {
		t.Fatalf("correct: %d %v", code, out)
	}
	if code, out := put(hr, map[string]interface{}{"clock_in": "08:00", "clock_out": "17:00", "reason": "Koreksi kedua setelah cek"}); code != http.StatusOK {
		t.Fatalf("second correction: %d %v", code, out)
	}
	var kinds string
	e.db.QueryRow(`SELECT string_agg(h.change_kind || ':' || COALESCE(h.before IS NULL)::text, ',' ORDER BY h.changed_at) FROM attendance_record_history h
		JOIN attendance_records r ON r.id = h.record_id WHERE r.employee_external_id = 'EMP-001' AND r.work_date = $1`, day).Scan(&kinds)
	if kinds != "hr_correction:true,hr_correction:false" {
		t.Errorf("history of direct corrections: %q", kinds)
	}
	if e.auditCount("CORRECT_ATTENDANCE", "") != auditedBefore+2 {
		t.Error("direct corrections stay audited")
	}

	t.Run("a locked period refuses the correction", func(t *testing.T) {
		e.corrPeriod(t, "locked")
		code, out := put(hr, map[string]interface{}{"clock_in": "09:00"})
		msg, _ := out["error"].(string)
		if code != http.StatusUnprocessableEntity || out["code"] != "PERIOD_LOCKED" || !strings.Contains(msg, "Maret 2047") {
			t.Errorf("want 422 PERIOD_LOCKED, got %d %v", code, out)
		}
	})
}

func TestApprovalInLockedPeriodIsRefused(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	_, filed := e.file(employee, nil)
	e.corrPeriod(t, "locked")
	code, out := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+filed["id"].(string)+"/approve", nil)
	if code != http.StatusUnprocessableEntity || out["code"] != "PERIOD_LOCKED" {
		t.Errorf("approval after the period was locked: %d %v", code, out)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date >= '2047-01-01'`).Scan(&n)
	if n != 0 {
		t.Error("nothing may be written for a locked period")
	}
}

func TestClockIsRefusedInALockedPeriod(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	e.at("Asia/Jakarta", corrWednesday, 8, 0)
	e.corrPeriod(t, "locked")
	code, out := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
	if code != http.StatusUnprocessableEntity || out["code"] != "PERIOD_LOCKED" {
		t.Errorf("want 422 PERIOD_LOCKED got %d %v", code, out)
	}
}

func TestDatabaseGuardsAttendanceOfLockedPeriods(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	d := dstr(corrWednesday)
	insert := func(date string) error {
		_, err := e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in) VALUES ($1, 'EMP-001', $2, $2::date + time '01:00')`, companyID, date)
		return err
	}
	if err := insert(d); err != nil {
		t.Fatalf("an open period accepts records: %v", err)
	}
	e.corrPeriod(t, "locked")

	if err := insert(dstr(corrWednesday.AddDate(0, 0, 1))); err == nil || !strings.Contains(err.Error(), "PERIOD_LOCKED") {
		t.Errorf("insert into a locked period: %v", err)
	}
	for _, q := range []string{
		`UPDATE attendance_records SET clock_in = clock_in + interval '1 hour' WHERE employee_external_id = 'EMP-001' AND work_date = '` + d + `'`,
		`UPDATE attendance_records SET late_minutes = 5 WHERE employee_external_id = 'EMP-001' AND work_date = '` + d + `'`,
		`UPDATE attendance_records SET work_date = work_date + 1 WHERE employee_external_id = 'EMP-001' AND work_date = '` + d + `'`,
		`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = '` + d + `'`,
	} {
		if _, err := e.db.Exec(q); err == nil || !strings.Contains(err.Error(), "PERIOD_LOCKED") {
			t.Errorf("%s: want PERIOD_LOCKED, got %v", q, err)
		}
	}
	if _, err := e.db.Exec(`UPDATE attendance_records SET review_status = 'reviewed', flags = '{x}', review_reason = 'cek' WHERE employee_external_id = 'EMP-001' AND work_date = $1`, d); err != nil {
		t.Errorf("anomaly review stays possible in a locked period: %v", err)
	}
	var paid string
	e.db.Exec(`UPDATE payroll_periods SET status = 'paid' WHERE year = 2047`)
	e.db.QueryRow(`SELECT status FROM payroll_periods WHERE year = 2047`).Scan(&paid)
	if _, err := e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, d); err == nil {
		t.Errorf("a %s period freezes attendance too", paid)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE year = 2047`)
	if _, err := e.db.Exec(`UPDATE attendance_records SET late_minutes = 5 WHERE employee_external_id = 'EMP-001' AND work_date = $1`, d); err != nil {
		t.Errorf("an approved period is not frozen yet: %v", err)
	}
}

func TestNewAttendanceMakesACalculatedPeriodStale(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.at("Asia/Jakarta", time.Date(2031, 11, 12, 0, 0, 0, 0, time.UTC), 12, 0)
	t.Cleanup(func() {
		purgeSQL(t, e.db, `DELETE FROM attendance_record_history WHERE company_id = '`+companyID+`'`,
			`DELETE FROM attendance_correction_requests WHERE company_id = '`+companyID+`'`,
			`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date >= '2031-11-01'`)
	})
	purgeSQL(t, e.db, `DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date >= '2031-11-01'`,
		`DELETE FROM attendance_correction_requests WHERE company_id = '`+companyID+`'`)
	period := "/api/admin/payroll/periods/" + inputPeriod
	if code, out := e.call(hr, "POST", period+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	stale := func(label string) {
		t.Helper()
		code, out := e.call(hr, "POST", period+"/review", nil)
		msg, _ := out["error"].(string)
		if code != http.StatusConflict || !strings.Contains(strings.ToLower(msg), "hitung ulang") {
			t.Errorf("%s: review must be refused as stale, got %d %v", label, code, out)
		}
	}

	if _, err := e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in) VALUES ($1, 'EMP-001', '2031-11-10', '2031-11-10 01:00+00')`, companyID); err != nil {
		t.Fatal(err)
	}
	stale("a new record inside the period")
	if code, _ := e.call(hr, "POST", period+"/calculate", nil); code != http.StatusOK {
		t.Fatal("recalculate")
	}

	e.db.Exec(`UPDATE attendance_records SET review_status = 'reviewed' WHERE employee_external_id = 'EMP-001' AND work_date = '2031-11-10'`)
	if code, out := e.call(hr, "POST", period+"/review", nil); code != http.StatusOK {
		t.Errorf("a review-only change must not stale the run: %d %v", code, out)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'calculated' WHERE id = $1`, inputPeriod)

	e.db.Exec(`UPDATE attendance_records SET clock_in = clock_in + interval '30 minutes', late_minutes = 30 WHERE employee_external_id = 'EMP-001' AND work_date = '2031-11-10'`)
	stale("a changed record")
	if code, _ := e.call(hr, "POST", period+"/calculate", nil); code != http.StatusOK {
		t.Fatal("recalculate")
	}

	e.db.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in) VALUES ($1, 'EMP-001', '2031-12-10', '2031-12-10 01:00+00')`, companyID)
	e.db.Exec(`UPDATE attendance_records SET late_minutes = 3 WHERE employee_external_id = 'EMP-001' AND work_date = '2031-12-10'`)
	if code, out := e.call(hr, "POST", period+"/review", nil); code != http.StatusOK {
		t.Errorf("a record outside the period must not stale it: %d %v", code, out)
	}
	e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = '2031-12-10'`)
	e.db.Exec(`UPDATE payroll_periods SET status = 'calculated' WHERE id = $1`, inputPeriod)

	// An approved correction inside a reviewed period is allowed and stales the calculation.
	e.db.Exec(`UPDATE payroll_periods SET status = 'reviewed' WHERE id = $1`, inputPeriod)
	_, filed := e.file(employee, map[string]interface{}{"work_date": "2031-11-11"})
	id, _ := filed["id"].(string)
	if id == "" {
		t.Fatalf("filing in a reviewed period: %v", filed)
	}
	if code, out := e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+id+"/approve", nil); code != http.StatusOK {
		t.Fatalf("approval in a reviewed period: %d %v", code, out)
	}
	var stamped, ranAt *time.Time
	e.db.QueryRow(`SELECT inputs_changed_at FROM payroll_periods WHERE id = $1`, inputPeriod).Scan(&stamped)
	e.db.QueryRow(`SELECT MAX(run_at) FROM payroll_runs WHERE period_id = $1`, inputPeriod).Scan(&ranAt)
	if stamped == nil || ranAt == nil || !stamped.After(*ranAt) {
		t.Errorf("the approval must stamp the period after its last run: stamped=%v run=%v", stamped, ranAt)
	}
}

func TestAttendanceHistoryEndpoints(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	day := dstr(corrWednesday.AddDate(0, 0, -1))
	_, filed := e.file(employee, nil)
	e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+filed["id"].(string)+"/approve", nil)
	var recordID string
	e.db.QueryRow(`SELECT id::text FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, day).Scan(&recordID)

	for _, tc := range []struct {
		name string
		a    actor
		path string
		want int
	}{
		{"hr admin history", hr, "/api/admin/attendance/records/" + recordID + "/history", http.StatusOK},
		{"auditor reads", auditor, "/api/admin/attendance/records/" + recordID + "/history", http.StatusOK},
		{"direct supervisor reads", supervisor, "/api/admin/attendance/records/" + recordID + "/history", http.StatusOK},
		{"finance may not", finance, "/api/admin/attendance/records/" + recordID + "/history", http.StatusForbidden},
		{"owner portal history", employee, "/api/portal/attendance/records/" + recordID + "/history", http.StatusOK},
		{"another employee", otherEmp, "/api/portal/attendance/records/" + recordID + "/history", http.StatusNotFound},
		{"unknown record", hr, "/api/admin/attendance/records/00000000-0000-0000-0000-000000000099/history", http.StatusNotFound},
	} {
		if code, _ := e.call(tc.a, "GET", tc.path, nil); code != tc.want {
			t.Errorf("%s: want %d got %d", tc.name, tc.want, code)
		}
	}
	rows := e.getRows(hr, "/api/admin/attendance/records/"+recordID+"/history")
	if len(rows) != 1 || rows[0]["change_kind"] != "correction" || rows[0]["after"] == nil {
		t.Errorf("history rows: %v", rows)
	}
}

func TestClockWritesHistory(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	e.at("Asia/Jakarta", corrWednesday, 8, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusCreated {
		t.Fatal("clock in")
	}
	e.at("Asia/Jakarta", corrWednesday, 17, 0)
	if code, _ := e.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusOK {
		t.Fatal("clock out")
	}
	var kinds string
	e.db.QueryRow(`SELECT string_agg(change_kind || ':' || (before IS NULL)::text, ',' ORDER BY changed_at) FROM attendance_record_history WHERE employee_external_id = 'EMP-001' AND work_date = $1`, dstr(corrWednesday)).Scan(&kinds)
	if kinds != "clock:true,clock:false" {
		t.Errorf("clock history: %q", kinds)
	}
}

func TestHistoryIsAppendOnly(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	_, filed := e.file(employee, nil)
	e.call(supervisor, "POST", "/api/admin/attendance/corrections/"+filed["id"].(string)+"/approve", nil)
	for _, q := range []string{
		`UPDATE attendance_record_history SET change_kind = 'clock'`,
		`DELETE FROM attendance_record_history`,
		`TRUNCATE attendance_record_history`,
		`DELETE FROM attendance_correction_requests`,
		`UPDATE attendance_correction_requests SET status = 'pending' WHERE status = 'approved'`,
		`UPDATE attendance_correction_requests SET reason = 'diubah diam-diam sekali' WHERE status = 'approved'`,
	} {
		if _, err := e.db.Exec(q); err == nil {
			t.Errorf("%s must be refused", q)
		}
	}
	_, other := e.file(otherEmp, nil)
	if _, err := e.db.Exec(fmt.Sprintf(`UPDATE attendance_correction_requests SET status = 'cancelled' WHERE id = '%s'`, other["id"])); err != nil {
		t.Errorf("pending -> cancelled is a legal move: %v", err)
	}
}

// getRows is call for endpoints that answer with a JSON array.
func (e *env) getRows(a actor, path string) []map[string]interface{} {
	e.t.Helper()
	_, rows := e.callList(a, path)
	return rows
}

func TestPortalAttendanceExposesRecordIDAndWindow(t *testing.T) {
	e := newEnv(t)
	e.corrSetup(t)
	e.at("Asia/Jakarta", corrWednesday, 8, 0)
	e.call(employee, "POST", "/api/portal/attendance/clock-in", nil)
	_, out := e.call(employee, "GET", "/api/portal/attendance?month="+corrWednesday.Format("2006-01"), nil)
	recs, _ := out["records"].([]interface{})
	if len(recs) != 1 || recs[0].(map[string]interface{})["id"] == nil {
		t.Errorf("each row needs its id for the history link: %v", out["records"])
	}
	if out["correction_max_days_back"] != float64(7) || out["work_date"] != dstr(corrWednesday) {
		t.Errorf("window and server date: %v %v", out["correction_max_days_back"], out["work_date"])
	}
}
