package tests

import (
	"net/http"
	"testing"
	"time"
)

func dayOffset(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }

func setupContracts(t *testing.T, e *env) {
	t.Helper()
	setupBonus(t, e)
	for _, q := range []string{
		`DELETE FROM employment_contracts WHERE employee_external_id IN ('I-001', 'I-002')`,
		`DELETE FROM employee_movements WHERE employee_external_id IN ('I-001', 'I-002')`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func newContract(e *env, a actor, ext, kind, start, end string) (int, map[string]interface{}) {
	body := map[string]interface{}{"employee_external_id": ext, "contract_type": kind, "start_date": start}
	if end != "" {
		body["end_date"] = end
	}
	return e.call(a, "POST", "/api/admin/contracts", body)
}

func TestContractRulesAndLifecycle(t *testing.T) {
	e := newEnv(t)
	setupContracts(t, e)

	t.Run("permissions", func(t *testing.T) {
		if code, _ := e.call(finance, "GET", "/api/admin/contracts", nil); code != http.StatusForbidden {
			t.Errorf("finance read: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/contracts", nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
		if code, _ := newContract(e, auditor, "I-001", "pkwtt", dayOffset(-10), ""); code != http.StatusForbidden {
			t.Errorf("auditor write: want 403 got %d", code)
		}
	})

	t.Run("validation", func(t *testing.T) {
		cases := [][]string{
			{"I-001", "pkwt", dayOffset(-10), ""},                  // PKWT needs an end
			{"I-001", "pkwtt", dayOffset(-10), dayOffset(100)},     // PKWTT has no end
			{"I-001", "probation", dayOffset(-10), dayOffset(200)}, // longer than 3 months
			{"I-001", "weird", dayOffset(-10), dayOffset(10)},
			{"NOPE", "pkwtt", dayOffset(-10), ""},
		}
		for i, c := range cases {
			if code, _ := newContract(e, hr, c[0], c[1], c[2], c[3]); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})

	var id string
	t.Run("a current contract sets the employment status", func(t *testing.T) {
		code, out := newContract(e, hr, "I-001", "pkwt", dayOffset(-60), dayOffset(10))
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		id = out["id"].(string)
		var status string
		e.db.QueryRow(`SELECT employment_status FROM employee_snapshots WHERE employee_external_id = 'I-001' AND period_id IS NULL`).Scan(&status)
		if status != "contract" {
			t.Errorf("employment status = %q want contract", status)
		}
	})

	t.Run("no overlap", func(t *testing.T) {
		if code, _ := newContract(e, hr, "I-001", "pkwt", dayOffset(5), dayOffset(200)); code != http.StatusConflict {
			t.Errorf("overlapping: want 409 got %d", code)
		}
		if code, _ := newContract(e, hr, "I-001", "pkwtt", dayOffset(11), ""); code != http.StatusCreated {
			t.Errorf("renewal right after: want 201 got %d", code)
		}
	})

	t.Run("expiring list follows the warning parameter", func(t *testing.T) {
		_, out := e.call(hr, "GET", "/api/admin/contracts?state=expiring", nil)
		if len(out["items"].([]interface{})) != 1 || out["expiring_count"].(float64) != 1 {
			t.Fatalf("expiring: %v", out)
		}
		e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"contract.expiry_warning_days": 5}})
		defer e.db.Exec(`DELETE FROM company_settings`)
		_, out = e.call(hr, "GET", "/api/admin/contracts?state=expiring", nil)
		if len(out["items"].([]interface{})) != 0 {
			t.Errorf("with a 5-day window the contract is not expiring yet: %v", out)
		}
		_, upcoming := e.call(hr, "GET", "/api/admin/contracts?state=upcoming", nil)
		if len(upcoming["items"].([]interface{})) != 1 {
			t.Errorf("the renewal is upcoming: %v", upcoming)
		}
	})

	t.Run("ending a contract early", func(t *testing.T) {
		path := "/api/admin/contracts/" + id + "/end"
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"end_date": dayOffset(-1)}); code != http.StatusBadRequest {
			t.Errorf("no reason: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"end_date": dayOffset(30), "reason": "x"}); code != http.StatusConflict {
			t.Errorf("a later end date is not early termination: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"end_date": dayOffset(-1), "reason": "Resign"}); code != http.StatusOK {
			t.Fatalf("end: %d", code)
		}
		_, got := e.call(hr, "GET", "/api/admin/contracts/"+id, nil)
		if got["state"] != "ended" || got["end_reason"] != "Resign" {
			t.Errorf("after ending: %v", got)
		}
	})
}

func TestMovementsApplyAndAreRecorded(t *testing.T) {
	e := newEnv(t)
	setupContracts(t, e)
	e.db.Exec(`DELETE FROM supervisor_mappings WHERE employee_external_id = 'I-001'`)
	_, dep := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Mutasi"})
	depID := dep["id"]
	if depID == nil {
		e.db.QueryRow(`SELECT id::text FROM departments WHERE name = 'N-Mutasi'`).Scan(&depID)
	}
	move := func(a actor, body map[string]interface{}) int {
		base := map[string]interface{}{"employee_external_id": "I-001", "kind": "promotion", "effective_date": dayOffset(0)}
		for k, v := range body {
			base[k] = v
		}
		code, _ := e.call(a, "POST", "/api/admin/movements", base)
		return code
	}

	if code := move(finance, map[string]interface{}{"job_title": "Lead"}); code != http.StatusForbidden {
		t.Errorf("finance: want 403 got %d", code)
	}
	if code := move(hr, map[string]interface{}{"job_title": "Lead", "effective_date": dayOffset(5)}); code != http.StatusBadRequest {
		t.Errorf("future date: want 400 got %d", code)
	}
	if code := move(hr, map[string]interface{}{"kind": "weird", "job_title": "Lead"}); code != http.StatusBadRequest {
		t.Errorf("bad kind: want 400 got %d", code)
	}
	if code := move(hr, map[string]interface{}{"manager_external_id": "I-001"}); code != http.StatusBadRequest {
		t.Errorf("self manager: want 400 got %d", code)
	}
	if code := move(hr, map[string]interface{}{"department_id": "00000000-0000-0000-0000-000000000000"}); code != http.StatusBadRequest {
		t.Errorf("unknown department: want 400 got %d", code)
	}

	if code := move(hr, map[string]interface{}{"job_title": "Engineering Lead", "department_id": depID, "manager_external_id": "I-002"}); code != http.StatusCreated {
		t.Fatalf("movement: %d", code)
	}
	var title, dept, mgr, sup string
	e.db.QueryRow(`SELECT COALESCE(job_title,''), COALESCE(department,''), COALESCE(manager_external_id,'') FROM employee_snapshots
		WHERE employee_external_id = 'I-001' AND period_id IS NULL`).Scan(&title, &dept, &mgr)
	e.db.QueryRow(`SELECT supervisor_external_id FROM supervisor_mappings WHERE employee_external_id = 'I-001'`).Scan(&sup)
	if title != "Engineering Lead" || dept != "N-Mutasi" || mgr != "I-002" || sup != "I-002" {
		t.Errorf("employee after movement: %q %q %q %q", title, dept, mgr, sup)
	}
	if code := move(hr, map[string]interface{}{"job_title": "Engineering Lead"}); code != http.StatusBadRequest {
		t.Errorf("no change: want 400 got %d", code)
	}

	_, list := e.callList(hr, "/api/admin/movements?employee=I-001")
	if len(list) != 1 {
		t.Fatalf("history rows = %d", len(list))
	}
	changes := list[0]["changes"].(map[string]interface{})
	if changes["job_title"].(map[string]interface{})["to"] != "Engineering Lead" {
		t.Errorf("history must keep before and after: %v", changes)
	}
}
