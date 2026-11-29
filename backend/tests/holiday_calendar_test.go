package tests

import (
	"net/http"
	"testing"
)

func TestHolidayCalendarManagement(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM holidays WHERE company_id IS NOT NULL`) })

	t.Run("permissions", func(t *testing.T) {
		if code, _ := e.call(finance, "GET", "/api/admin/holidays?year=2031", nil); code != http.StatusForbidden {
			t.Errorf("finance read: %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/holidays?year=2031", nil); code != http.StatusOK {
			t.Errorf("auditor may read: %d", code)
		}
		body := map[string]interface{}{"date": "2031-05-01", "name": "Hari Buruh", "kind": "nasional"}
		if code, _ := e.call(auditor, "POST", "/api/admin/holidays", body); code != http.StatusForbidden {
			t.Errorf("auditor must not write: %d", code)
		}
		if code, _ := e.call(employee, "POST", "/api/admin/holidays", body); code != http.StatusForbidden {
			t.Errorf("employee must not write: %d", code)
		}
	})

	var id string
	t.Run("create validates and audits", func(t *testing.T) {
		for i, bad := range []map[string]interface{}{
			{"date": "31-05-2031", "name": "X", "kind": "nasional"}, {"date": "2031-05-01", "name": "", "kind": "nasional"}, {"date": "2031-05-01", "name": "X", "kind": "bogus"},
		} {
			if code, _ := e.call(hr, "POST", "/api/admin/holidays", bad); code != http.StatusBadRequest {
				t.Errorf("bad %d: want 400 got %d", i, code)
			}
		}
		before := e.auditCount("CREATE_HOLIDAY", "")
		code, out := e.call(hr, "POST", "/api/admin/holidays", map[string]interface{}{"date": "2031-05-01", "name": "Libur Uji", "kind": "cuti bersama"})
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		id = out["id"].(string)
		if e.auditCount("CREATE_HOLIDAY", "") != before+1 {
			t.Error("creation must be audited")
		}
		if code, _ := e.call(hr, "POST", "/api/admin/holidays", map[string]interface{}{"date": "2031-05-01", "name": "Lagi", "kind": "perusahaan"}); code != http.StatusConflict {
			t.Errorf("duplicate date: want 409 got %d", code)
		}
	})
	t.Run("list by year, update and deactivate without deleting", func(t *testing.T) {
		_, out := e.call(hr, "GET", "/api/admin/holidays?year=2031", nil)
		items := out["items"].([]interface{})
		if len(items) != 1 || items[0].(map[string]interface{})["kind"] != "joint_leave" {
			t.Fatalf("list: %v", out)
		}
		if code, one := e.call(hr, "GET", "/api/admin/holidays/"+id, nil); code != http.StatusOK || one["date"] != "2031-05-01" {
			t.Errorf("get one: %d %v", code, one)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/holidays/not-a-uuid", nil); code != http.StatusNotFound {
			t.Errorf("malformed id: %d", code)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/holidays/"+id, map[string]interface{}{"date": "2031-05-02", "name": "Libur Uji 2", "kind": "perusahaan"}); code != http.StatusOK {
			t.Errorf("update: %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/holidays/"+id+"/deactivate", nil); code != http.StatusOK {
			t.Errorf("deactivate: %d", code)
		}
		var active bool
		var n int
		e.db.QueryRow(`SELECT is_active FROM holidays WHERE id = $1`, id).Scan(&active)
		e.db.QueryRow(`SELECT COUNT(*) FROM holidays WHERE id = $1`, id).Scan(&n)
		if active || n != 1 {
			t.Errorf("active=%v rows=%d: deactivation keeps the row", active, n)
		}
		if e.auditCount("DEACTIVATE_HOLIDAY", "") == 0 || e.auditCount("UPDATE_HOLIDAY", "") == 0 {
			t.Error("update and deactivation must be audited")
		}
		if code, _ := e.call(hr, "POST", "/api/admin/holidays/"+id+"/activate", nil); code != http.StatusOK {
			t.Errorf("activate: %d", code)
		}
	})
	t.Run("another company's row and the shared national rows are untouchable", func(t *testing.T) {
		var natID string
		e.db.QueryRow(`INSERT INTO holidays (company_id, date, name, kind, year) VALUES (NULL, '2031-08-17', 'Nasional Uji', 'national', 2031) RETURNING id::text`).Scan(&natID)
		t.Cleanup(func() { e.db.Exec(`DELETE FROM holidays WHERE id = $1`, natID) })
		if code, _ := e.call(hr, "PUT", "/api/admin/holidays/"+natID, map[string]interface{}{"date": "2031-08-17", "name": "Ubah", "kind": "nasional"}); code != http.StatusNotFound {
			t.Errorf("national row update: want 404 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/holidays/"+natID+"/deactivate", nil); code != http.StatusNotFound {
			t.Errorf("national row deactivate: want 404 got %d", code)
		}
		var otherCo, otherID string
		e.db.QueryRow(`INSERT INTO companies (code, name) VALUES ('HOL-OTHER', 'Lain') ON CONFLICT (code) DO UPDATE SET name = 'Lain' RETURNING id::text`).Scan(&otherCo)
		e.db.QueryRow(`INSERT INTO holidays (company_id, date, name, kind, year) VALUES ($1, '2031-09-09', 'Milik Lain', 'company', 2031) RETURNING id::text`, otherCo).Scan(&otherID)
		t.Cleanup(func() {
			e.db.Exec(`DELETE FROM holidays WHERE company_id = $1`, otherCo)
			e.db.Exec(`DELETE FROM companies WHERE id = $1`, otherCo)
		})
		if code, _ := e.call(hr, "GET", "/api/admin/holidays/"+otherID, nil); code != http.StatusNotFound {
			t.Errorf("cross-company read: want 404 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/holidays/"+otherID+"/deactivate", nil); code != http.StatusNotFound {
			t.Errorf("cross-company deactivate: want 404 got %d", code)
		}
		_, out := e.call(hr, "GET", "/api/admin/holidays?year=2031", nil)
		for _, it := range out["items"].([]interface{}) {
			if it.(map[string]interface{})["name"] == "Milik Lain" {
				t.Error("another company's calendar must not be listed")
			}
		}
		var shared bool
		for _, it := range out["items"].([]interface{}) {
			if m := it.(map[string]interface{}); m["name"] == "Nasional Uji" {
				shared = m["is_shared"] == true
			}
		}
		if !shared {
			t.Error("shared national rows are listed read-only")
		}
	})
}

func TestHolidayCSVImport(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM holidays WHERE company_id IS NOT NULL`) })
	imp := func(csv string) (int, map[string]interface{}) {
		return e.call(hr, "POST", "/api/admin/holidays/import", map[string]interface{}{"csv": csv})
	}

	code, out := imp("tanggal,nama,jenis\n2032-01-01,Tahun Baru Uji,nasional\n2032-01-02,\"Cuti, Uji\",cuti bersama\n")
	if code != http.StatusOK || out["created"] != float64(2) {
		t.Fatalf("import: %d %v", code, out)
	}
	code, out = imp("2032-01-02,Nama Baru,perusahaan\n2032-01-03,Baru,perusahaan")
	if code != http.StatusOK || out["created"] != float64(1) || out["updated"] != float64(1) {
		t.Errorf("re-import updates existing dates: %d %v", code, out)
	}
	var name string
	e.db.QueryRow(`SELECT name FROM holidays WHERE date = '2032-01-02' AND company_id = $1`, companyID).Scan(&name)
	if name != "Nama Baru" {
		t.Errorf("name = %q", name)
	}
	before := 0
	e.db.QueryRow(`SELECT COUNT(*) FROM holidays WHERE company_id = $1`, companyID).Scan(&before)
	code, out = imp("2032-02-01,Ok,nasional\nbukan-tanggal,Salah,nasional\n2032-02-03,Tanpa jenis")
	if code != http.StatusBadRequest || out["problems"] == nil || len(out["problems"].([]interface{})) != 2 {
		t.Errorf("invalid rows: %d %v", code, out)
	}
	after := 0
	e.db.QueryRow(`SELECT COUNT(*) FROM holidays WHERE company_id = $1`, companyID).Scan(&after)
	if after != before {
		t.Errorf("a file with errors imports nothing: %d -> %d", before, after)
	}
	if code, _ := imp(""); code != http.StatusBadRequest {
		t.Errorf("empty file: %d", code)
	}
	if code, _ := e.call(auditor, "POST", "/api/admin/holidays/import", map[string]interface{}{"csv": "2032-01-01,X,nasional"}); code != http.StatusForbidden {
		t.Errorf("auditor import: %d", code)
	}
	if e.auditCount("IMPORT_HOLIDAYS", "") == 0 {
		t.Error("import must be audited")
	}
}

func TestCompanyTimezoneSetting(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	_, c := e.call(hr, "GET", "/api/admin/company", nil)
	if c["timezone"] != "Asia/Jakarta" {
		t.Errorf("default timezone: %v", c["timezone"])
	}
	put := func(a actor, zone string) int {
		body := map[string]interface{}{"name": c["name"], "timezone": zone}
		code, _ := e.call(a, "PUT", "/api/admin/company", body)
		return code
	}
	for _, bad := range []string{"WIB", "Mars/Olympus", "../etc/passwd", "Local"} {
		if code := put(hr, bad); code != http.StatusBadRequest {
			t.Errorf("%q: want 400 got %d", bad, code)
		}
	}
	if code := put(finance, "Asia/Makassar"); code != http.StatusForbidden {
		t.Errorf("finance: want 403 got %d", code)
	}
	if code := put(hr, "Asia/Makassar"); code != http.StatusOK {
		t.Fatalf("valid zone: %d", code)
	}
	_, c = e.call(hr, "GET", "/api/admin/company", nil)
	if c["timezone"] != "Asia/Makassar" {
		t.Errorf("zone not stored: %v", c["timezone"])
	}
	// A profile edit that does not send the zone keeps it.
	e.call(hr, "PUT", "/api/admin/company", map[string]interface{}{"name": c["name"]})
	_, c = e.call(hr, "GET", "/api/admin/company", nil)
	if c["timezone"] != "Asia/Makassar" {
		t.Errorf("zone lost on an unrelated edit: %v", c["timezone"])
	}
	if _, err := e.db.Exec(`UPDATE companies SET timezone = 'x'`); err == nil {
		t.Error("the CHECK bounds the stored length")
	}
}

func TestHRCorrectionOfANightShiftAndZone(t *testing.T) {
	e := newEnv(t)
	e.resetAttendance(t)
	setupBonus(t, e)
	e.db.Exec(`DELETE FROM attendance_records WHERE employee_external_id = 'I-001'`)
	e.db.Exec(`DELETE FROM shift_assignments WHERE employee_external_id = 'I-001'`)
	id := e.newShift(t, "G-Koreksi", "22:00", "06:00")
	e.assign(t, "I-001", id, "2000-01-01")
	day := lastWeekday(e)
	if code, out := e.call(hr, "PUT", "/api/admin/attendance/records", map[string]interface{}{"employee_external_id": "I-001", "work_date": day, "clock_in": "22:30", "clock_out": "05:00", "reason": "Lupa absen"}); code != http.StatusOK {
		t.Fatalf("overnight correction: %d %v", code, out)
	}
	var late, early int
	var in, out string
	e.db.QueryRow(`SELECT late_minutes, early_leave_minutes, to_char(clock_in AT TIME ZONE 'Asia/Jakarta', 'MM-DD HH24:MI'), to_char(clock_out AT TIME ZONE 'Asia/Jakarta', 'MM-DD HH24:MI') FROM attendance_records WHERE employee_external_id = 'I-001' AND work_date = $1`, day).Scan(&late, &early, &in, &out)
	if late != 30 || early != 60 || in[6:] != "22:30" || out[6:] != "05:00" || in[:5] == out[:5] {
		t.Errorf("late=%d early=%d in=%s out=%s", late, early, in, out)
	}
}
