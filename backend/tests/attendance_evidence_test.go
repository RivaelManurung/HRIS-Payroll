package tests

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

type evidenceFixture struct {
	*env
	wed time.Time
}

// newEvidenceEnv gives a clean slate for the evidence tables, a private storage folder and a fixed Wednesday.
func newEvidenceEnv(t *testing.T) *evidenceFixture {
	e := newEnv(t)
	e.resetAttendance(t)
	e.srv.StorageDir = t.TempDir()
	clean := func() {
		tx, err := e.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		for _, q := range []string{
			`DELETE FROM attendance_events`, `DELETE FROM attendance_selfies`, `DELETE FROM employee_devices`, `DELETE FROM employee_consents`,
			`DELETE FROM employee_work_locations`, `DELETE FROM work_locations`,
			`DELETE FROM attendance_records WHERE employee_external_id IN ('EMP-001', 'EMP-002', 'EMP-HR-01')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				t.Fatalf("clean: %v", err)
			}
		}
		tx.Commit()
	}
	clean()
	t.Cleanup(clean)
	return &evidenceFixture{env: e, wed: guardWednesday}
}

func (f *evidenceFixture) policies(t *testing.T, kv map[string]interface{}) {
	t.Helper()
	if code, out := f.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": kv}); code != http.StatusOK {
		t.Fatalf("settings: %d %v", code, out)
	}
}

func (f *evidenceFixture) location(t *testing.T, name string, lat, lng float64, radius int) string {
	t.Helper()
	code, out := f.call(hr, "POST", "/api/admin/work-locations", map[string]interface{}{"name": name, "latitude": lat, "longitude": lng, "radius_m": radius})
	if code != http.StatusCreated {
		t.Fatalf("location: %d %v", code, out)
	}
	return out["id"].(string)
}

func (f *evidenceFixture) consent(t *testing.T, a actor) {
	t.Helper()
	code, out := f.call(a, "GET", "/api/portal/attendance/consent", nil)
	if code != http.StatusOK {
		t.Fatalf("consent get: %d %v", code, out)
	}
	if code, out := f.call(a, "POST", "/api/portal/attendance/consent", map[string]interface{}{"notice_version": out["version"]}); code != http.StatusOK {
		t.Fatalf("consent accept: %d %v", code, out)
	}
}

func (f *evidenceFixture) clockIn(a actor, hour, min int, body map[string]interface{}) (int, map[string]interface{}) {
	f.at("Asia/Jakarta", f.wed, hour, min)
	return f.call(a, "POST", "/api/portal/attendance/clock-in", body)
}

func (f *evidenceFixture) recordState(ext string) (status string, flags string) {
	f.db.QueryRow(`SELECT review_status, array_to_string(flags, ',') FROM attendance_records WHERE employee_external_id = $1 AND work_date = $2`, ext, f.wed).Scan(&status, &flags)
	return
}

func (f *evidenceFixture) events(ext string) (n int, last map[string]string) {
	f.db.QueryRow(`SELECT COUNT(*) FROM attendance_events WHERE employee_external_id = $1`, ext).Scan(&n)
	var kind, code, geo, dev, flags string
	f.db.QueryRow(`SELECT kind, result_code, geofence_status, device_status, array_to_string(flags, ',') FROM attendance_events WHERE employee_external_id = $1 ORDER BY created_at DESC, id LIMIT 1`, ext).Scan(&kind, &code, &geo, &dev, &flags)
	return n, map[string]string{"kind": kind, "code": code, "geo": geo, "device": dev, "flags": flags}
}

func at(lat, lng, acc float64) map[string]interface{} {
	return map[string]interface{}{"latitude": lat, "longitude": lng, "accuracy": acc}
}

const hqLat, hqLng = -6.2, 106.8

func TestGeofenceFlagPolicyMarksInsteadOfRejecting(t *testing.T) {
	f := newEvidenceEnv(t)
	f.location(t, "Kantor Pusat", hqLat, hqLng, 100)

	t.Run("consent is required once evidence is collected", func(t *testing.T) {
		code, out := f.clockIn(employee, 8, 5, at(hqLat, hqLng, 10))
		if code != http.StatusConflict || out["code"] != "CONSENT_REQUIRED" {
			t.Fatalf("%d %v", code, out)
		}
		if n, last := f.events("EMP-001"); n != 1 || last["kind"] != "rejected" || last["code"] != "CONSENT_REQUIRED" {
			t.Errorf("rejected attempt must be recorded: %d %v", n, last)
		}
		var lat *float64
		f.db.QueryRow(`SELECT latitude FROM attendance_events WHERE employee_external_id = 'EMP-001'`).Scan(&lat)
		if lat != nil {
			t.Error("without consent no coordinates may be stored")
		}
	})
	t.Run("a stale notice version is refused", func(t *testing.T) {
		code, out := f.call(employee, "POST", "/api/portal/attendance/consent", map[string]interface{}{"notice_version": "0000000000000000"})
		if code != http.StatusConflict || out["code"] != "NOTICE_CHANGED" {
			t.Errorf("%d %v", code, out)
		}
	})
	f.consent(t, employee)

	t.Run("inside the radius is clean", func(t *testing.T) {
		code, out := f.clockIn(employee, 8, 5, at(hqLat+0.0005, hqLng, 20))
		ev, _ := out["evidence"].(map[string]interface{})
		if code != http.StatusCreated || ev["geofence_status"] != "inside" || ev["location_name"] != "Kantor Pusat" || ev["needs_review"] != false {
			t.Fatalf("%d %v", code, out)
		}
		if st, fl := f.recordState("EMP-001"); st != "ok" || fl != "" {
			t.Errorf("record %q %q", st, fl)
		}
		var lat float64
		var dist int
		f.db.QueryRow(`SELECT latitude, distance_m FROM attendance_events WHERE kind = 'clock_in' AND employee_external_id = 'EMP-001'`).Scan(&lat, &dist)
		if lat != hqLat+0.0005 || dist < 54 || dist > 57 {
			t.Errorf("stored %v %d", lat, dist)
		}
	})
	t.Run("clock out outside is flagged, the day keeps counting", func(t *testing.T) {
		f.at("Asia/Jakarta", f.wed, 17, 5)
		code, out := f.call(employee, "POST", "/api/portal/attendance/clock-out", at(hqLat+0.01, hqLng, 20))
		ev, _ := out["evidence"].(map[string]interface{})
		if code != http.StatusOK || ev["needs_review"] != true {
			t.Fatalf("%d %v", code, out)
		}
		if st, fl := f.recordState("EMP-001"); st != "needs_review" || fl != "outside_geofence" {
			t.Errorf("record %q %q", st, fl)
		}
		var out2 *time.Time
		f.db.QueryRow(`SELECT clock_out FROM attendance_records WHERE employee_external_id = 'EMP-001' AND work_date = $1`, f.wed).Scan(&out2)
		if out2 == nil {
			t.Error("the clock out must still be stored")
		}
	})
	t.Run("a missing or poor position is flagged", func(t *testing.T) {
		code, out := f.clockIn(otherEmp, 8, 5, nil)
		if code != http.StatusConflict {
			t.Fatalf("other employee has no consent yet: %d %v", code, out)
		}
		f.consent(t, otherEmp)
		if code, out := f.clockIn(otherEmp, 8, 5, nil); code != http.StatusCreated {
			t.Fatalf("%d %v", code, out)
		}
		if st, fl := f.recordState("EMP-002"); st != "needs_review" || fl != "no_location" {
			t.Errorf("record %q %q", st, fl)
		}
	})
}

func TestGeofenceRejectPolicy(t *testing.T) {
	f := newEvidenceEnv(t)
	f.location(t, "Kantor Pusat", hqLat, hqLng, 100)
	f.policies(t, map[string]interface{}{"attendance.geofence_policy": "reject"})
	f.consent(t, employee)

	cases := []struct {
		name string
		body map[string]interface{}
		code int
		want string
	}{
		{"outside", at(hqLat+0.01, hqLng, 10), http.StatusUnprocessableEntity, "OUTSIDE_GEOFENCE"},
		{"no location", nil, http.StatusUnprocessableEntity, "LOCATION_REQUIRED"},
		{"poor accuracy", at(hqLat, hqLng, 500), http.StatusUnprocessableEntity, "LOCATION_LOW_ACCURACY"},
		{"impossible coordinates", at(95, hqLng, 10), http.StatusUnprocessableEntity, "INVALID_LOCATION"},
		{"only half a position", map[string]interface{}{"latitude": hqLat}, http.StatusUnprocessableEntity, "INVALID_LOCATION"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := f.clockIn(employee, 8, 5, c.body)
			if code != c.code || out["code"] != c.want || out["error"] == "" {
				t.Fatalf("%d %v", code, out)
			}
			if _, last := f.events("EMP-001"); last["kind"] != "rejected" || last["code"] != c.want {
				t.Errorf("event %v", last)
			}
			if st, _ := f.recordState("EMP-001"); st != "" {
				t.Error("a rejected attempt must not create a record")
			}
		})
	}
	if code, out := f.clockIn(employee, 8, 5, at(hqLat, hqLng, 10)); code != http.StatusCreated {
		t.Errorf("inside still works: %d %v", code, out)
	}
}

func TestAssignedLocationsRestrictWhereAnEmployeeMayClock(t *testing.T) {
	f := newEvidenceEnv(t)
	hq := f.location(t, "Kantor Pusat", hqLat, hqLng, 100)
	f.location(t, "Cabang", hqLat+0.1, hqLng, 100)
	f.policies(t, map[string]interface{}{"attendance.geofence_policy": "reject"})
	f.consent(t, employee)
	if code, out := f.call(hr, "PUT", "/api/admin/work-locations/"+hq+"/employees", map[string]interface{}{"employee_external_ids": []string{"EMP-001"}}); code != http.StatusOK {
		t.Fatalf("assign: %d %v", code, out)
	}
	if code, out := f.clockIn(employee, 8, 5, at(hqLat+0.1, hqLng, 10)); code != http.StatusUnprocessableEntity || out["code"] != "OUTSIDE_GEOFENCE" {
		t.Errorf("the branch is not assigned: %d %v", code, out)
	}
	if code, out := f.clockIn(employee, 8, 5, at(hqLat, hqLng, 10)); code != http.StatusCreated {
		t.Errorf("assigned location: %d %v", code, out)
	}
	if code, _ := f.call(hr, "PUT", "/api/admin/work-locations/"+hq+"/employees", map[string]interface{}{"employee_external_ids": []string{"NOBODY"}}); code != http.StatusBadRequest {
		t.Errorf("unknown employee: %d", code)
	}
}

func TestPolicyOffOrNoLocationsNeedsNoConsentAndStoresNoPosition(t *testing.T) {
	f := newEvidenceEnv(t)
	if code, out := f.clockIn(employee, 8, 5, at(hqLat, hqLng, 10)); code != http.StatusCreated {
		t.Fatalf("no locations configured: %d %v", code, out)
	}
	var lat *float64
	var geo string
	f.db.QueryRow(`SELECT latitude, geofence_status FROM attendance_events WHERE employee_external_id = 'EMP-001'`).Scan(&lat, &geo)
	if lat != nil || geo != "disabled" {
		t.Errorf("nothing may be stored when no evidence is collected: %v %s", lat, geo)
	}
}

func TestDeviceBinding(t *testing.T) {
	f := newEvidenceEnv(t)
	f.policies(t, map[string]interface{}{"attendance.device_policy": "flag", "attendance.max_devices": 2})
	f.consent(t, employee)
	f.consent(t, otherEmp)
	day := func(offset int, id string) (int, map[string]interface{}) {
		f.wed = guardWednesday.AddDate(0, 0, offset*7)
		body := map[string]interface{}{}
		if id != "" {
			body["device_id"] = id
		}
		return f.clockIn(employee, 8, 5, body)
	}

	check := func(offset int, id, wantStatus, wantFlags string) {
		t.Helper()
		code, out := day(offset, id)
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, out)
		}
		_, last := f.events("EMP-001")
		if last["device"] != wantStatus || last["flags"] != wantFlags {
			t.Errorf("device %s: got %v want %s/%s", id, last, wantStatus, wantFlags)
		}
	}
	check(0, "device-aaaaaaaa", "bound", "")
	check(1, "device-aaaaaaaa", "bound", "")
	check(2, "device-bbbbbbbb", "new", "device_new")
	check(3, "device-bbbbbbbb", "bound", "")
	check(4, "device-cccccccc", "new", "device_over_limit")
	check(5, "", "missing", "device_missing")

	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM employee_devices WHERE employee_external_id = 'EMP-001'`).Scan(&n)
	if n != 2 {
		t.Errorf("only two devices are registered, got %d", n)
	}
	var stored string
	f.db.QueryRow(`SELECT device_hash FROM employee_devices LIMIT 1`).Scan(&stored)
	if stored == "device-aaaaaaaa" || len(stored) != 64 {
		t.Errorf("only a digest may be stored: %q", stored)
	}

	t.Run("admin lists and revokes a device", func(t *testing.T) {
		if code, _ := f.call(employee, "GET", "/api/admin/attendance/devices?employee_external_id=EMP-001", nil); code != http.StatusForbidden {
			t.Errorf("employee must not list devices: %d", code)
		}
		code, out := f.call(hr, "GET", "/api/admin/attendance/devices?employee_external_id=EMP-001", nil)
		items, _ := out["items"].([]interface{})
		if code != http.StatusOK || len(items) != 2 {
			t.Fatalf("%d %v", code, out)
		}
		id := items[0].(map[string]interface{})["id"].(string)
		if _, has := items[0].(map[string]interface{})["device_hash"]; has {
			t.Error("the digest must not be exposed")
		}
		if code, _ := f.call(auditor, "POST", "/api/admin/attendance/devices/"+id+"/revoke", nil); code != http.StatusForbidden {
			t.Errorf("view-only role: %d", code)
		}
		if code, out := f.call(hr, "POST", "/api/admin/attendance/devices/"+id+"/revoke", nil); code != http.StatusOK {
			t.Fatalf("revoke: %d %v", code, out)
		}
		if f.auditCount("REVOKE_DEVICE", "") == 0 {
			t.Error("revoking must be audited")
		}
		var status string
		f.db.QueryRow(`SELECT status FROM employee_devices WHERE id = $1`, id).Scan(&status)
		if status != "revoked" {
			t.Errorf("status %s", status)
		}
	})
}

func TestRevokedDeviceIsFlaggedHard(t *testing.T) {
	f := newEvidenceEnv(t)
	f.policies(t, map[string]interface{}{"attendance.device_policy": "flag"})
	f.consent(t, employee)
	if code, out := f.clockIn(employee, 8, 5, map[string]interface{}{"device_id": "device-revoked-1"}); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	if _, err := f.db.Exec(`UPDATE employee_devices SET status = 'revoked'`); err != nil {
		t.Fatal(err)
	}
	f.wed = f.wed.AddDate(0, 0, 7)
	if code, out := f.clockIn(employee, 8, 5, map[string]interface{}{"device_id": "device-revoked-1"}); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	if _, last := f.events("EMP-001"); last["device"] != "revoked" || last["flags"] != "device_revoked" {
		t.Errorf("%v", last)
	}
	code, out := f.call(hr, "GET", "/api/admin/attendance/anomalies", nil)
	items, _ := out["items"].([]interface{})
	if code != http.StatusOK || len(items) != 1 || items[0].(map[string]interface{})["severity"] != "high" {
		t.Errorf("anomaly list: %d %v", code, out)
	}
}

func pngBytes(w, h int, noise bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if noise {
				img.Set(x, y, color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255})
			} else {
				img.Set(x, y, color.RGBA{200, 120, 80, 255})
			}
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func (e *env) upload(a actor, path, field, filename string, data []byte) (int, map[string]interface{}) {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile(field, filename)
	part.Write(data)
	mw.Close()
	tok, _ := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) raw(a actor, path string) (int, []byte, http.Header) {
	e.t.Helper()
	tok, _ := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes(), w.Result().Header
}

func TestSelfieEvidence(t *testing.T) {
	f := newEvidenceEnv(t)
	f.policies(t, map[string]interface{}{"attendance.selfie_policy": "required"})

	t.Run("upload needs consent first", func(t *testing.T) {
		if code, out := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", pngBytes(80, 80, false)); code != http.StatusConflict || out["code"] != "CONSENT_REQUIRED" {
			t.Errorf("%d %v", code, out)
		}
	})
	f.consent(t, employee)
	f.consent(t, otherEmp)
	f.at("Asia/Jakarta", f.wed, 8, 0)

	t.Run("a clock without a selfie is rejected when required", func(t *testing.T) {
		if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusUnprocessableEntity || out["code"] != "SELFIE_REQUIRED" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("uploads are validated by their real content", func(t *testing.T) {
		f.at("Asia/Jakarta", f.wed, 8, 0)
		if code, _ := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", []byte("<html>not an image</html>")); code != http.StatusUnprocessableEntity {
			t.Errorf("text renamed to an image: %d", code)
		}
		if code, _ := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", pngBytes(8, 8, false)); code != http.StatusUnprocessableEntity {
			t.Errorf("tiny image: %d", code)
		}
		if code, _ := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", pngBytes(520, 520, true)); code != http.StatusRequestEntityTooLarge {
			t.Errorf("over 500 KB: %d", code)
		}
		if code, _ := f.upload(employee, "/api/portal/attendance/selfie", "wrongfield", "a.png", pngBytes(80, 80, false)); code != http.StatusBadRequest {
			t.Errorf("wrong field: %d", code)
		}
	})

	f.at("Asia/Jakarta", f.wed, 8, 0)
	code, out := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", pngBytes(80, 80, false))
	if code != http.StatusCreated || out["selfie_ref"] == nil {
		t.Fatalf("upload: %d %v", code, out)
	}
	ref := out["selfie_ref"].(string)
	var path string
	f.db.QueryRow(`SELECT storage_path FROM attendance_selfies WHERE id = $1`, ref).Scan(&path)
	if info, err := os.Stat(f.srv.StorageDir + "/" + path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file must exist on the private disk with 0600: %v", err)
	}

	t.Run("another employee cannot use the reference", func(t *testing.T) {
		if code, out := f.clockIn(otherEmp, 8, 5, map[string]interface{}{"selfie_ref": ref}); code != http.StatusUnprocessableEntity || out["code"] != "SELFIE_INVALID" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("a reference older than five minutes is refused", func(t *testing.T) {
		if code, out := f.clockIn(employee, 8, 7, map[string]interface{}{"selfie_ref": ref}); code != http.StatusUnprocessableEntity || out["code"] != "SELFIE_INVALID" {
			t.Errorf("%d %v", code, out)
		}
	})
	t.Run("a fresh reference is accepted once", func(t *testing.T) {
		code, out := f.clockIn(employee, 8, 3, map[string]interface{}{"selfie_ref": ref})
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, out)
		}
		var eventID string
		f.db.QueryRow(`SELECT id::text FROM attendance_events WHERE kind = 'clock_in' AND employee_external_id = 'EMP-001'`).Scan(&eventID)
		f.at("Asia/Jakarta", f.wed, 17, 0)
		if code, out := f.call(employee, "POST", "/api/portal/attendance/clock-out", map[string]interface{}{"selfie_ref": ref}); code != http.StatusUnprocessableEntity {
			t.Errorf("reuse after use: %d %v", code, out)
		}

		t.Run("only a petugas can view it and every view is audited", func(t *testing.T) {
			url := "/api/admin/attendance/evidence/" + eventID + "/selfie"
			if code, _, _ := f.raw(employee, url); code != http.StatusForbidden {
				t.Errorf("employee: %d", code)
			}
			before := f.auditCount("VIEW_ATTENDANCE_SELFIE", "")
			code, data, h := f.raw(hr, url)
			if code != http.StatusOK || h.Get("Content-Type") != "image/png" || !bytes.HasPrefix(data, []byte("\x89PNG")) || h.Get("Cache-Control") != "private, no-store" {
				t.Fatalf("%d %v", code, h)
			}
			if f.auditCount("VIEW_ATTENDANCE_SELFIE", "") != before+1 {
				t.Error("the view must be audited")
			}
			if code, _, _ := f.raw(hr, "/api/admin/attendance/evidence/not-a-uuid/selfie"); code != http.StatusNotFound {
				t.Errorf("bad id: %d", code)
			}
		})
	})
}

func TestOptionalSelfieIsNotRequired(t *testing.T) {
	f := newEvidenceEnv(t)
	f.policies(t, map[string]interface{}{"attendance.selfie_policy": "optional"})
	f.consent(t, employee)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusCreated {
		t.Errorf("%d %v", code, out)
	}
}

func TestSelfieDisabledRefusesUploads(t *testing.T) {
	f := newEvidenceEnv(t)
	if code, out := f.upload(employee, "/api/portal/attendance/selfie", "photo", "a.png", pngBytes(80, 80, false)); code != http.StatusUnprocessableEntity || out["code"] != "SELFIE_DISABLED" {
		t.Errorf("%d %v", code, out)
	}
}

func TestChangingTheNoticeAsksForConsentAgain(t *testing.T) {
	f := newEvidenceEnv(t)
	f.policies(t, map[string]interface{}{"attendance.selfie_policy": "optional"})
	f.consent(t, employee)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	f.policies(t, map[string]interface{}{"attendance.evidence_notice": "Teks pemberitahuan versi baru yang menjelaskan data, tujuan, retensi, dan hak karyawan dengan lengkap."})
	f.wed = f.wed.AddDate(0, 0, 7)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusConflict || out["code"] != "CONSENT_REQUIRED" {
		t.Errorf("%d %v", code, out)
	}
	code, out := f.call(employee, "GET", "/api/portal/attendance/consent", nil)
	if code != http.StatusOK || out["accepted"] != false || out["required"] != true {
		t.Errorf("%d %v", code, out)
	}
	f.consent(t, employee)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusCreated {
		t.Errorf("%d %v", code, out)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM employee_consents WHERE employee_external_id = 'EMP-001'`).Scan(&n)
	if n != 2 {
		t.Errorf("both consents are kept: %d", n)
	}
}

func TestAnomalyReview(t *testing.T) {
	f := newEvidenceEnv(t)
	f.location(t, "Kantor Pusat", hqLat, hqLng, 100)
	f.consent(t, employee)
	f.consent(t, hr)
	if code, out := f.clockIn(employee, 8, 5, at(hqLat+0.01, hqLng, 10)); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	if code, out := f.clockIn(hr, 8, 5, at(hqLat+0.01, hqLng, 10)); code != http.StatusCreated {
		t.Fatalf("hr clock: %d %v", code, out)
	}

	code, out := f.call(hr, "GET", "/api/admin/attendance/anomalies?status=needs_review&from=2031-01-01&to=2031-12-31&limit=1&page=1", nil)
	items, _ := out["items"].([]interface{})
	if code != http.StatusOK || len(items) != 1 {
		t.Fatalf("list: %d %v", code, out)
	}
	if code, _ := f.call(employee, "GET", "/api/admin/attendance/anomalies", nil); code != http.StatusForbidden {
		t.Errorf("employee: %d", code)
	}
	if code, _ := f.call(hr, "GET", "/api/admin/attendance/anomalies?status=weird", nil); code != http.StatusBadRequest {
		t.Errorf("bad status: %d", code)
	}
	var empRecord, hrRecord string
	f.db.QueryRow(`SELECT id::text FROM attendance_records WHERE employee_external_id = 'EMP-001'`).Scan(&empRecord)
	f.db.QueryRow(`SELECT id::text FROM attendance_records WHERE employee_external_id = 'EMP-HR-01'`).Scan(&hrRecord)
	first := items[0].(map[string]interface{})
	evs, _ := first["events"].([]interface{})
	if len(evs) != 1 || evs[0].(map[string]interface{})["geofence_status"] != "outside" || first["flags"].([]interface{})[0] != "outside_geofence" {
		t.Errorf("summary: %v", first)
	}

	review := func(a actor, rec, reason string) (int, map[string]interface{}) {
		return f.call(a, "POST", "/api/admin/attendance/anomalies/"+rec+"/review", map[string]interface{}{"reason": reason})
	}
	if code, _ := review(hr, empRecord, "pendek"); code != http.StatusBadRequest {
		t.Errorf("short reason: %d", code)
	}
	if code, _ := review(hr, hrRecord, "Saya tinjau absen saya sendiri"); code != http.StatusForbidden {
		t.Errorf("self review: %d", code)
	}
	if code, _ := review(auditor, empRecord, "Auditor tidak berhak meninjau"); code != http.StatusForbidden {
		t.Errorf("view only: %d", code)
	}
	if code, out := review(hr, empRecord, "Karyawan dinas luar, sudah dikonfirmasi atasan"); code != http.StatusOK {
		t.Fatalf("review: %d %v", code, out)
	}
	if code, _ := review(hr, empRecord, "Karyawan dinas luar, sudah dikonfirmasi atasan"); code != http.StatusConflict {
		t.Errorf("second review: %d", code)
	}
	if st, _ := f.recordState("EMP-001"); st != "reviewed" {
		t.Errorf("status %s", st)
	}
	if f.auditCount("REVIEW_ATTENDANCE_ANOMALY", "") == 0 {
		t.Error("review must be audited")
	}
	_, out = f.call(hr, "GET", "/api/admin/attendance/anomalies?status=reviewed", nil)
	if got, _ := out["items"].([]interface{}); len(got) != 1 {
		t.Errorf("reviewed list: %v", out)
	}
}

func TestAttendanceEventsAreAppendOnly(t *testing.T) {
	f := newEvidenceEnv(t)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	for _, q := range []string{
		`UPDATE attendance_events SET result_code = 'X'`,
		`DELETE FROM attendance_events`,
		`TRUNCATE attendance_events`,
	} {
		if _, err := f.db.Exec(q); err == nil {
			t.Errorf("%q must be blocked", q)
		}
	}
}

func TestEveryGuardRejectionLeavesAnEvent(t *testing.T) {
	f := newEvidenceEnv(t)
	if code, out := f.clockIn(employee, 8, 5, nil); code != http.StatusCreated {
		t.Fatalf("%d %v", code, out)
	}
	f.at("Asia/Jakarta", f.wed, 10, 0)
	if code, out := f.call(employee, "POST", "/api/portal/attendance/clock-in", nil); code != http.StatusConflict || out["code"] != "ALREADY_CLOCKED_IN" {
		t.Fatalf("%d %v", code, out)
	}
	if n, last := f.events("EMP-001"); n != 2 || last["kind"] != "rejected" || last["code"] != "ALREADY_CLOCKED_IN" {
		t.Errorf("%d %v", n, last)
	}
}

func TestClockAttemptsAreRateLimitedPerEmployee(t *testing.T) {
	f := newEvidenceEnv(t)
	f.srv.ClockAttemptsPerMinute = 3
	f.at("Asia/Jakarta", f.wed, 10, 0)
	for i := 0; i < 3; i++ {
		if code, _ := f.call(employee, "POST", "/api/portal/attendance/clock-out", nil); code != http.StatusConflict {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	code, out := f.call(employee, "POST", "/api/portal/attendance/clock-out", nil)
	if code != http.StatusTooManyRequests || out["code"] != "RATE_LIMITED" || out["error"] == "" {
		t.Errorf("%d %v", code, out)
	}
	if code, _ := f.call(otherEmp, "POST", "/api/portal/attendance/clock-out", nil); code == http.StatusTooManyRequests {
		t.Error("the limit is per employee")
	}
}

func TestWorkLocationManagement(t *testing.T) {
	f := newEvidenceEnv(t)
	valid := map[string]interface{}{"name": "Gudang", "latitude": -6.1, "longitude": 106.9, "radius_m": 150}
	if code, _ := f.call(employee, "POST", "/api/admin/work-locations", valid); code != http.StatusForbidden {
		t.Errorf("employee: %d", code)
	}
	if code, _ := f.call(auditor, "POST", "/api/admin/work-locations", valid); code != http.StatusForbidden {
		t.Errorf("view only: %d", code)
	}
	for name, mutate := range map[string]func(map[string]interface{}){
		"radius too small": func(m map[string]interface{}) { m["radius_m"] = 5 },
		"radius too large": func(m map[string]interface{}) { m["radius_m"] = 6000 },
		"latitude":         func(m map[string]interface{}) { m["latitude"] = 91 },
		"longitude":        func(m map[string]interface{}) { m["longitude"] = -181 },
		"name":             func(m map[string]interface{}) { m["name"] = "  " },
		"missing latitude": func(m map[string]interface{}) { delete(m, "latitude") },
	} {
		bad := map[string]interface{}{}
		for k, v := range valid {
			bad[k] = v
		}
		mutate(bad)
		if code, out := f.call(hr, "POST", "/api/admin/work-locations", bad); code != http.StatusBadRequest || out["error"] == nil {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	id := f.location(t, "Gudang", -6.1, 106.9, 150)
	if code, _ := f.call(hr, "POST", "/api/admin/work-locations", valid); code != http.StatusConflict {
		t.Errorf("duplicate name: %d", code)
	}
	valid["radius_m"] = 200
	if code, out := f.call(hr, "PUT", "/api/admin/work-locations/"+id, valid); code != http.StatusOK {
		t.Fatalf("update: %d %v", code, out)
	}
	code, out := f.call(hr, "GET", "/api/admin/work-locations/"+id, nil)
	if code != http.StatusOK || out["radius_m"] != float64(200) || out["is_active"] != true {
		t.Errorf("get: %d %v", code, out)
	}
	if code, _ := f.call(hr, "POST", "/api/admin/work-locations/"+id+"/deactivate", nil); code != http.StatusOK {
		t.Errorf("deactivate: %d", code)
	}
	_, out = f.call(hr, "GET", "/api/admin/work-locations", nil)
	if items, _ := out["items"].([]interface{}); len(items) != 1 || items[0].(map[string]interface{})["is_active"] != false {
		t.Errorf("a deactivated location stays listed: %v", out)
	}
	if code, _ := f.call(hr, "GET", "/api/admin/work-locations/not-a-uuid", nil); code != http.StatusNotFound {
		t.Errorf("bad id: %d", code)
	}
	if code, _ := f.call(hr, "GET", "/api/admin/work-locations/00000000-0000-0000-0000-000000000099", nil); code != http.StatusNotFound {
		t.Errorf("unknown id: %d", code)
	}
	if f.auditCount("DEACTIVATE_WORK_LOCATION", "") == 0 || f.auditCount("CREATE_WORK_LOCATION", "") == 0 {
		t.Error("changes must be audited")
	}
	t.Run("a deactivated location no longer enforces the geofence", func(t *testing.T) {
		if code, out := f.clockIn(employee, 8, 5, at(0, 0, 10)); code != http.StatusCreated {
			t.Errorf("%d %v", code, out)
		}
	})
}
