package tests

import (
	"encoding/base64"
	"net/http"
	"testing"
)

func TestLeaveTypeSettings(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE leave_type_id IN (SELECT id FROM leave_types WHERE code = 'UJICUTI')`)
	e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id IN (SELECT id FROM leave_types WHERE code = 'UJICUTI')`)
	e.db.Exec(`DELETE FROM leave_types WHERE code = 'UJICUTI'`)

	if code, _ := e.call(employee, "GET", "/api/admin/leave-types", nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	body := map[string]interface{}{"code": "ujicuti", "name": "Cuti Uji", "is_paid": false, "max_consecutive_days": 2, "gender": "all", "half_day_allowed": false}
	if code, _ := e.call(finance, "POST", "/api/admin/leave-types", body); code != http.StatusForbidden {
		t.Errorf("finance writes: want 403 got %d", code)
	}
	if code, _ := e.call(admin, "POST", "/api/admin/leave-types", map[string]interface{}{"code": "X", "name": "", "max_consecutive_days": 0, "gender": "x"}); code != http.StatusBadRequest {
		t.Errorf("invalid: want 400 got %d", code)
	}
	code, out := e.call(admin, "POST", "/api/admin/leave-types", body)
	if code != http.StatusOK {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	if code, _ := e.call(admin, "POST", "/api/admin/leave-types", body); code != http.StatusConflict {
		t.Errorf("duplicate code: want 409 got %d", code)
	}

	submit := func(start, end string) int {
		c, _ := e.call(employee, "POST", "/api/portal/leave/requests", map[string]interface{}{"leave_type_id": id, "start_date": start, "end_date": end, "reason": "Uji jenis cuti"})
		return c
	}
	t.Run("the day limit is enforced", func(t *testing.T) {
		if submit("2031-03-03", "2031-03-07") != http.StatusBadRequest {
			t.Error("5 days against a limit of 2: want 400")
		}
	})
	t.Run("half days and gender-specific types follow the setting", func(t *testing.T) {
		half := func(start string) int {
			c, _ := e.call(employee, "POST", "/api/portal/leave/requests", map[string]interface{}{"leave_type_id": id, "start_date": start, "end_date": start, "is_half_day": true, "half_day_portion": "morning", "reason": "Uji setengah hari"})
			return c
		}
		if half("2031-05-05") != http.StatusBadRequest {
			t.Error("half day on a type that forbids it: want 400")
		}
		e.db.Exec(`DELETE FROM employee_profiles WHERE employee_external_id = 'EMP-001'`)
		e.db.Exec(`UPDATE leave_types SET gender_specific = 'female' WHERE id = $1::uuid`, id)
		if submit("2031-06-02", "2031-06-03") != http.StatusBadRequest {
			t.Error("gender unknown for a gender-specific type: want 400")
		}
		e.db.Exec(`INSERT INTO employee_profiles (company_id, employee_external_id, gender) VALUES ($1, 'EMP-001', 'male')`, companyID)
		if submit("2031-06-02", "2031-06-03") != http.StatusBadRequest {
			t.Error("male employee on a female-only type: want 400")
		}
		e.db.Exec(`DELETE FROM employee_profiles WHERE employee_external_id = 'EMP-001'`)
		e.db.Exec(`UPDATE leave_types SET gender_specific = 'all' WHERE id = $1::uuid`, id)
	})
	t.Run("an inactive type cannot be requested", func(t *testing.T) {
		if code, _ := e.call(admin, "PUT", "/api/admin/leave-types/"+id, map[string]interface{}{"name": "Cuti Uji", "max_consecutive_days": 2, "gender": "all", "is_active": false}); code != http.StatusOK {
			t.Fatalf("deactivate: %d", code)
		}
		if submit("2031-04-07", "2031-04-08") != http.StatusBadRequest {
			t.Error("inactive type: want 400")
		}
	})
}

func TestLeaveAttachments(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM leave_requests WHERE employee_external_id IN ('EMP-001', 'EMP-002') AND start_date >= '2032-01-01'`)
	var typeID string
	e.db.QueryRow(`SELECT id::text FROM leave_types WHERE code = 'SICK' AND company_id = $1`, companyID).Scan(&typeID) // requires an attachment by default
	if typeID == "" {
		t.Skip("no SICK type")
	}
	e.db.Exec(`UPDATE leave_types SET requires_attachment = TRUE, is_active = TRUE, max_consecutive_days = 14 WHERE id = $1::uuid`, typeID)
	e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE employee_external_id = 'EMP-001' AND notes = 'Saldo uji lampiran'`)
	e.db.Exec(`INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes)
		VALUES (uuid_generate_v4(), $1, 'EMP-001', $2::uuid, 'accrual', 10, 'Saldo uji lampiran')`, companyID, typeID)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE notes = 'Saldo uji lampiran'`) })
	submit := func(a actor, start, end, attachment string) (int, map[string]interface{}) {
		body := map[string]interface{}{"leave_type_id": typeID, "start_date": start, "end_date": end, "reason": "Sakit dan istirahat"}
		if attachment != "" {
			body["attachment_id"] = attachment
		}
		return e.call(a, "POST", "/api/portal/leave/requests", body)
	}
	upload := func(a actor, data []byte, ctype string) (int, map[string]interface{}) {
		return e.call(a, "POST", "/api/portal/leave/attachments", map[string]interface{}{"filename": "surat-dokter.pdf", "content_type": ctype, "data_base64": base64.StdEncoding.EncodeToString(data)})
	}

	if code, _ := submit(employee, "2032-02-02", "2032-02-03", ""); code != http.StatusBadRequest {
		t.Errorf("a type that needs an attachment: want 400 got %d", code)
	}
	if code, _ := upload(employee, []byte("bukan pdf"), "application/pdf"); code != http.StatusBadRequest {
		t.Errorf("content that is not a PDF: want 400 got %d", code)
	}
	code, up := upload(employee, []byte("%PDF-1.4 surat dokter"), "application/pdf")
	if code != http.StatusCreated {
		t.Fatalf("upload: %d", code)
	}
	attachment := up["id"].(string)
	if code, _ := submit(otherEmp, "2032-02-02", "2032-02-03", attachment); code != http.StatusBadRequest {
		t.Errorf("someone else's attachment: want 400 got %d", code)
	}
	code, req := submit(employee, "2032-02-02", "2032-02-03", attachment)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("submit: %d %v", code, req)
	}
	if code, _ := submit(employee, "2032-03-02", "2032-03-03", attachment); code != http.StatusBadRequest {
		t.Errorf("reusing an attachment: want 400 got %d", code)
	}
	reqID, _ := req["id"].(string)
	if reqID == "" {
		e.db.QueryRow(`SELECT id::text FROM leave_requests WHERE attachment_id = $1::uuid`, attachment).Scan(&reqID)
	}
	var before, after int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_LEAVE_ATTACHMENT'`).Scan(&before)
	if code, _ := e.call(employee, "GET", "/api/requests/leave/"+reqID+"/attachment", nil); code != http.StatusOK {
		t.Errorf("owner download: %d", code)
	}
	if code, _ := e.call(hr, "GET", "/api/requests/leave/"+reqID+"/attachment", nil); code != http.StatusOK {
		t.Errorf("an approver may download: %d", code)
	}
	if code, _ := e.call(otherEmp, "GET", "/api/requests/leave/"+reqID+"/attachment", nil); code != http.StatusNotFound {
		t.Errorf("an unrelated employee: want 404 got %d", code)
	}
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_LEAVE_ATTACHMENT'`).Scan(&after)
	if after != before+2 {
		t.Errorf("downloads are audited: %d -> %d", before, after)
	}
}
