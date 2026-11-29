package tests

import (
	"net/http"
	"testing"
)

func startOffboarding(e *env, ext string) (int, map[string]interface{}) {
	return e.call(hr, "POST", "/api/admin/offboardings", map[string]interface{}{
		"employee_external_id": ext, "kind": "resign", "last_working_date": dayOffset(7), "reason": "Pindah kota",
	})
}

func TestOffboardingLifecycle(t *testing.T) {
	e := newEnv(t)
	setupContracts(t, e)
	purgeLoans(t, e, "I-002")
	for _, q := range []string{
		`DELETE FROM offboarding_tasks WHERE offboarding_id IN (SELECT id FROM offboardings WHERE employee_external_id = 'I-002')`,
		`DELETE FROM offboardings WHERE employee_external_id = 'I-002'`,
		`UPDATE employee_snapshots SET is_active = TRUE WHERE employee_external_id = 'I-002'`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	newContract(e, hr, "I-002", "pkwtt", dayOffset(-100), "")

	t.Run("permissions", func(t *testing.T) {
		if code, _ := startOffboarding(e, "I-002"); code != http.StatusCreated {
			t.Fatalf("hr create: %d", code)
		}
		if code, _ := e.call(finance, "GET", "/api/admin/offboardings", nil); code != http.StatusForbidden {
			t.Errorf("finance read: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/offboardings", nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
	})

	var id string
	e.db.QueryRow(`SELECT id::text FROM offboardings WHERE employee_external_id = 'I-002' AND status = 'in_progress'`).Scan(&id)

	t.Run("one open case per employee and valid input", func(t *testing.T) {
		if code, _ := startOffboarding(e, "I-002"); code != http.StatusConflict {
			t.Errorf("duplicate: want 409 got %d", code)
		}
		if code, _ := startOffboarding(e, "NOPE"); code != http.StatusBadRequest {
			t.Errorf("unknown employee: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/offboardings", map[string]interface{}{"employee_external_id": "I-001", "kind": "weird", "last_working_date": dayOffset(1)}); code != http.StatusBadRequest {
			t.Errorf("bad kind: want 400 got %d", code)
		}
	})

	t.Run("checklist is copied and completion is gated", func(t *testing.T) {
		_, d := e.call(hr, "GET", "/api/admin/offboardings/"+id, nil)
		tasks := d["tasks"].([]interface{})
		if len(tasks) != 6 {
			t.Fatalf("tasks = %d", len(tasks))
		}
		if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/complete", nil); code != http.StatusConflict {
			t.Errorf("open tasks: want 409 got %d", code)
		}
		for _, tk := range tasks {
			if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/tasks/"+tk.(map[string]interface{})["id"].(string), map[string]interface{}{"done": true}); code != http.StatusOK {
				t.Fatalf("toggle: %d", code)
			}
		}
	})

	t.Run("an active loan blocks completion", func(t *testing.T) {
		code, out := e.createLoan(map[string]interface{}{"employee_external_id": "I-002", "product_id": defaultProductID(t, e), "principal": 1200000, "tenor_months": 4, "start_month": dayOffset(0)})
		if code != http.StatusCreated {
			t.Fatalf("loan: %d %v", code, out)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/complete", nil); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
		e.call(finance, "POST", "/api/admin/loans/"+out["id"].(string)+"/write-off", map[string]interface{}{"reason": "Dihapuskan untuk uji offboarding"})
	})

	t.Run("completion deactivates and ends the contract", func(t *testing.T) {
		if code, out := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/complete", nil); code != http.StatusOK {
			t.Fatalf("complete: %d %v", code, out)
		}
		var active bool
		var end string
		e.db.QueryRow(`SELECT is_active FROM employee_snapshots WHERE employee_external_id = 'I-002' AND period_id IS NULL`).Scan(&active)
		e.db.QueryRow(`SELECT COALESCE(end_date::text, '') FROM employment_contracts WHERE employee_external_id = 'I-002'`).Scan(&end)
		if active || end != dayOffset(7) {
			t.Errorf("active=%v contract end=%q", active, end)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/complete", nil); code != http.StatusConflict {
			t.Errorf("complete twice: want 409 got %d", code)
		}
	})
}

func TestOffboardingDeactivatesTheAccountButNotTheLastAdmin(t *testing.T) {
	e := newEnv(t)
	// The employee behind the only Super Admin account must not be offboardable to completion.
	e.db.Exec(`DELETE FROM offboardings WHERE employee_external_id = 'EMP-ADM-01'`)
	e.db.Exec(`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		SELECT uuid_generate_v4(), $1, NULL, 'EMP-ADM-01', 'Budi Administrator', '2019-03-01', 'permanent', 'K/2', TRUE
		WHERE NOT EXISTS (SELECT 1 FROM employee_snapshots WHERE employee_external_id = 'EMP-ADM-01' AND period_id IS NULL)`, companyID)
	e.db.Exec(`UPDATE employee_snapshots SET is_active = TRUE WHERE employee_external_id = 'EMP-ADM-01'`)
	code, out := startOffboarding(e, "EMP-ADM-01")
	if code != http.StatusCreated {
		t.Fatalf("start: %d %v", code, out)
	}
	id := out["id"].(string)
	_, d := e.call(hr, "GET", "/api/admin/offboardings/"+id, nil)
	for _, tk := range d["tasks"].([]interface{}) {
		e.call(hr, "POST", "/api/admin/offboardings/"+id+"/tasks/"+tk.(map[string]interface{})["id"].(string), map[string]interface{}{"done": true})
	}
	if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/complete", nil); code != http.StatusConflict {
		t.Errorf("last super admin: want 409 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/cancel", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusOK {
		t.Errorf("cancel: want 200 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/offboardings/"+id+"/cancel", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusConflict {
		t.Errorf("cancel twice: want 409 got %d", code)
	}
}
