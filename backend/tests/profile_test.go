package tests

import (
	"net/http"
	"strings"
	"testing"
)

func setupProfiles(t *testing.T, e *env) {
	t.Helper()
	setupBonus(t, e)
	for _, q := range []string{
		`DELETE FROM employee_profiles WHERE employee_external_id IN ('I-001', 'I-002')`,
		`DELETE FROM custom_field_defs WHERE key LIKE 't\_%'`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func putProfile(e *env, a actor, ext string, profile, custom map[string]interface{}) (int, map[string]interface{}) {
	return e.call(a, "PUT", "/api/admin/people/"+ext+"/profile", map[string]interface{}{"profile": profile, "custom": custom})
}

func TestEmployeeProfile(t *testing.T) {
	e := newEnv(t)
	setupProfiles(t, e)

	t.Run("permissions", func(t *testing.T) {
		if code, _ := e.call(employee, "GET", "/api/admin/people/I-001/profile", nil); code != http.StatusForbidden {
			t.Errorf("employee read: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/people/I-001/profile", nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
		if code, _ := putProfile(e, auditor, "I-001", map[string]interface{}{"city": "Bandung"}, nil); code != http.StatusForbidden {
			t.Errorf("auditor write: want 403 got %d", code)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/people/NOPE/profile", nil); code != http.StatusNotFound {
			t.Errorf("unknown employee: want 404 got %d", code)
		}
	})

	t.Run("validation", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"nik": "123"},
			{"nik": "00000000000000ab"},
			{"gender": "x"},
			{"religion": "x"},
			{"marital_status": "x"},
			{"birth_date": "2999-01-01"},
			{"birth_date": "2015-01-01"},
			{"birth_date": "01-01-1990"},
			{"phone": "12345"},
			{"postal_code": "123"},
			{"personal_email": "nope"},
			{"education_level": "x"},
			{"unknown_field": "x"},
		}
		for i, b := range bad {
			if code, _ := putProfile(e, hr, "I-001", b, nil); code != http.StatusBadRequest {
				t.Errorf("case %d %v: want 400 got %d", i, b, code)
			}
		}
	})

	t.Run("save, normalise and encrypt", func(t *testing.T) {
		code, out := putProfile(e, hr, "I-001", map[string]interface{}{
			"nik": "3174051234560001", "kk_number": "3174051234560002", "gender": "female", "birth_date": "1992-04-17", "birth_place": "Bandung",
			"religion": "islam", "marital_status": "married", "phone": "0812-3456-7890", "postal_code": "40115", "city": "Bandung",
			"emergency_name": "Budi", "emergency_phone": "+62 811 2222 3333", "education_level": "s1",
		}, nil)
		if code != http.StatusOK {
			t.Fatalf("save: %d %v", code, out)
		}
		var phone, nikEnc string
		e.db.QueryRow(`SELECT phone, nik_enc FROM employee_profiles WHERE employee_external_id = 'I-001'`).Scan(&phone, &nikEnc)
		if phone != "6281234567890" || nikEnc == "" || strings.Contains(nikEnc, "3174051234560001") {
			t.Errorf("phone=%q nik stored as %q", phone, nikEnc)
		}
		_, got := e.call(hr, "GET", "/api/admin/people/I-001/profile", nil)
		p := got["profile"].(map[string]interface{})
		if p["nik"] != "3174051234560001" || p["gender"] != "female" || p["birth_date"] != "1992-04-17" {
			t.Errorf("hr view: %v", p)
		}
		_, masked := e.call(finance, "GET", "/api/admin/people/I-001/profile", nil)
		if mp := masked["profile"].(map[string]interface{}); !strings.Contains(mp["nik"].(string), "•") || strings.Contains(mp["nik"].(string), "31740512") {
			t.Errorf("finance must see a masked NIK: %v", mp["nik"])
		}
	})

	t.Run("NIK is unique", func(t *testing.T) {
		if code, _ := putProfile(e, hr, "I-002", map[string]interface{}{"nik": "3174051234560001"}, nil); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
	})

	t.Run("a manager without employees.sensitive cannot touch NIK", func(t *testing.T) {
		e.grant("Auditor", "employees.manage")
		if code, _ := putProfile(e, auditor, "I-002", map[string]interface{}{"nik": "3174051234569999"}, nil); code != http.StatusForbidden {
			t.Errorf("nik: want 403 got %d", code)
		}
		if code, _ := putProfile(e, auditor, "I-002", map[string]interface{}{"city": "Medan"}, nil); code != http.StatusOK {
			t.Errorf("city: want 200 got %d", code)
		}
	})
}

func TestCustomFields(t *testing.T) {
	e := newEnv(t)
	setupProfiles(t, e)
	field := func(key, typ string, extra map[string]interface{}) map[string]interface{} {
		m := map[string]interface{}{"key": key, "label": "Label " + key, "field_type": typ}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	t.Run("definitions need fields.manage and valid input", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", "/api/admin/custom-fields", field("t_hobby", "text", nil)); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		bad := []map[string]interface{}{
			field("Bad Key", "text", nil), field("nik", "text", nil), field("t_x", "blob", nil), field("t_pick", "select", nil),
		}
		for i, b := range bad {
			if code, _ := e.call(hr, "POST", "/api/admin/custom-fields", b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
		if code, _ := e.call(hr, "POST", "/api/admin/custom-fields", field("t_hobby", "text", nil)); code != http.StatusCreated {
			t.Fatalf("create: %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/custom-fields", field("t_hobby", "text", nil)); code != http.StatusConflict {
			t.Errorf("duplicate key: want 409 got %d", code)
		}
	})

	e.call(hr, "POST", "/api/admin/custom-fields", field("t_size", "select", map[string]interface{}{"options": []string{"S", "M", "L"}}))
	e.call(hr, "POST", "/api/admin/custom-fields", field("t_secret", "text", map[string]interface{}{"is_sensitive": true}))
	e.call(hr, "POST", "/api/admin/custom-fields", field("t_must", "text", map[string]interface{}{"is_required": true}))

	t.Run("values are validated against their definitions", func(t *testing.T) {
		if code, _ := putProfile(e, hr, "I-001", nil, map[string]interface{}{"t_size": "XL", "t_must": "ok"}); code != http.StatusBadRequest {
			t.Errorf("option outside the list: want 400 got %d", code)
		}
		if code, _ := putProfile(e, hr, "I-001", nil, map[string]interface{}{"t_nope": "x", "t_must": "ok"}); code != http.StatusBadRequest {
			t.Errorf("unknown custom key: want 400 got %d", code)
		}
		if code, _ := putProfile(e, hr, "I-001", nil, map[string]interface{}{"t_size": "M"}); code != http.StatusBadRequest {
			t.Errorf("missing required field: want 400 got %d", code)
		}
		if code, out := putProfile(e, hr, "I-001", nil, map[string]interface{}{"t_size": "M", "t_must": "ok", "t_hobby": "Membaca", "t_secret": "rahasia-123"}); code != http.StatusOK {
			t.Fatalf("valid: %d %v", code, out)
		}
	})

	t.Run("sensitive custom values are masked and write-protected", func(t *testing.T) {
		_, hrView := e.call(hr, "GET", "/api/admin/people/I-001/profile", nil)
		if hrView["custom"].(map[string]interface{})["t_secret"] != "rahasia-123" {
			t.Errorf("hr view: %v", hrView["custom"])
		}
		_, fin := e.call(finance, "GET", "/api/admin/people/I-001/profile", nil)
		if v := fin["custom"].(map[string]interface{})["t_secret"].(string); strings.Contains(v, "rahasia") {
			t.Errorf("finance must not see the sensitive value: %q", v)
		}
		e.grant("Auditor", "employees.manage")
		if code, _ := putProfile(e, auditor, "I-001", nil, map[string]interface{}{"t_secret": "x"}); code != http.StatusForbidden {
			t.Errorf("sensitive write without permission: want 403 got %d", code)
		}
	})

	t.Run("deactivating a field hides it but keeps the stored value", func(t *testing.T) {
		var id string
		e.db.QueryRow(`SELECT id::text FROM custom_field_defs WHERE key = 't_hobby'`).Scan(&id)
		if code, _ := e.call(hr, "PUT", "/api/admin/custom-fields/"+id, map[string]interface{}{"label": "Hobi", "field_type": "number", "is_active": false}); code != http.StatusOK {
			t.Fatalf("update: %d", code)
		}
		var typ string
		e.db.QueryRow(`SELECT field_type FROM custom_field_defs WHERE id = $1`, id).Scan(&typ)
		if typ != "text" {
			t.Errorf("the type must not change, got %s", typ)
		}
		_, view := e.call(hr, "GET", "/api/admin/people/I-001/profile", nil)
		for _, d := range view["defs"].([]interface{}) {
			if d.(map[string]interface{})["key"] == "t_hobby" {
				t.Error("an inactive field must not be offered")
			}
		}
		putProfile(e, hr, "I-001", map[string]interface{}{"city": "Bandung"}, map[string]interface{}{"t_must": "ok"})
		var kept string
		e.db.QueryRow(`SELECT custom->>'t_hobby' FROM employee_profiles WHERE employee_external_id = 'I-001'`).Scan(&kept)
		if kept != "Membaca" {
			t.Errorf("stored value lost: %q", kept)
		}
	})
}

func TestNPWPAndBankAreEncryptedAtRest(t *testing.T) {
	e := newEnv(t)
	setupProfiles(t, e)
	code, out := e.call(hr, "PUT", "/api/admin/people/I-001", map[string]interface{}{"npwp": "11.111.111.1-111.111", "bank_account_no": "9876543210", "bank_name": "BCA"})
	if code != http.StatusOK {
		t.Fatalf("update: %d %v", code, out)
	}
	var npwp, acct string
	e.db.QueryRow(`SELECT npwp, bank_account_no FROM employee_snapshots WHERE employee_external_id = 'I-001' AND period_id IS NULL`).Scan(&npwp, &acct)
	if npwp == "11.111.111.1-111.111" || acct == "9876543210" {
		t.Errorf("stored as plaintext: %q %q", npwp, acct)
	}
	_, d := e.call(hr, "GET", "/api/admin/people/I-001", nil)
	if d["npwp"] != "11.111.111.1-111.111" || d["bank_account_no"] != "9876543210" {
		t.Errorf("HR must read the decrypted values: %v %v", d["npwp"], d["bank_account_no"])
	}
}
