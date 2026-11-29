package tests

import (
	"net/http"
	"testing"
)

func setupBonus(t *testing.T, e *env) {
	t.Helper()
	setupInputs(t, e)
	for _, q := range []string{
		`DELETE FROM company_settings`,
		`DELETE FROM salary_structures WHERE employee_external_id = 'I-002'`,
		`DELETE FROM employee_snapshots WHERE employee_external_id = 'I-002'`,
		`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		 VALUES (uuid_generate_v4(), '` + companyID + `', NULL, 'I-002', 'Ino Baru', '2031-08-01', 'permanent', 'TK/0', TRUE)`,
		`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
		 VALUES (uuid_generate_v4(), '` + companyID + `', 'I-002', 12000000, '2031-08-01')`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
}

// parkOtherEmployees deactivates every fixture employee outside I-* until the test ends.
func parkOtherEmployees(t *testing.T, e *env) {
	t.Helper()
	var parked []string
	if rows, err := e.db.Query(`UPDATE employee_snapshots SET is_active = FALSE
		WHERE company_id = $1 AND period_id IS NULL AND is_active AND employee_external_id NOT LIKE 'I-%' RETURNING id::text`, companyID); err == nil {
		for rows.Next() {
			var id string
			rows.Scan(&id)
			parked = append(parked, id)
		}
		rows.Close()
	}
	t.Cleanup(func() {
		for _, id := range parked {
			e.db.Exec(`UPDATE employee_snapshots SET is_active = TRUE WHERE id = $1::uuid`, id)
		}
	})
}

func runItems(t *testing.T, e *env, runID string) map[string]map[string]interface{} {
	t.Helper()
	_, out := e.call(hr, "GET", "/api/admin/bonus-runs/"+runID, nil)
	byEmp := map[string]map[string]interface{}{}
	for _, it := range out["items"].([]interface{}) {
		m := it.(map[string]interface{})
		byEmp[m["employee_id"].(string)] = m
	}
	return byEmp
}

func TestTHRRunLifecycle(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	parkOtherEmployees(t, e)
	create := map[string]interface{}{"kind": "thr", "name": "THR Tes", "period_id": inputPeriod, "reference_date": "2031-11-30"}

	if code, _ := e.call(finance, "POST", "/api/admin/bonus-runs", create); code != http.StatusForbidden {
		t.Errorf("finance create: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "GET", "/api/admin/bonus-runs", nil); code != http.StatusOK {
		t.Errorf("finance read: want 200 got %d", code)
	}

	code, out := e.call(hr, "POST", "/api/admin/bonus-runs", create)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	runID := out["id"].(string)

	t.Run("amounts follow service and basis", func(t *testing.T) {
		items := runItems(t, e, runID)
		if items["I-001"]["amount"].(float64) != 17300000 {
			t.Errorf("full-year THR = %v", items["I-001"]["amount"])
		}
		// 12.000.000 x 3/12 months of service
		if items["I-002"]["amount"].(float64) != 3000000 || items["I-002"]["service_months"].(float64) != 3 {
			t.Errorf("proportional THR = %v (%v months)", items["I-002"]["amount"], items["I-002"]["service_months"])
		}
	})

	t.Run("only one live THR per period", func(t *testing.T) {
		if code, _ := e.call(hr, "POST", "/api/admin/bonus-runs", create); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
	})

	t.Run("draft items can be excluded or overridden", func(t *testing.T) {
		items := runItems(t, e, runID)
		path := "/api/admin/bonus-runs/" + runID + "/items/"
		if code, _ := e.call(hr, "PUT", path+items["I-002"]["id"].(string), map[string]interface{}{"excluded": true}); code != http.StatusOK {
			t.Fatalf("exclude: %d", code)
		}
		if code, _ := e.call(hr, "PUT", path+items["I-001"]["id"].(string), map[string]interface{}{"amount": 10000000}); code != http.StatusOK {
			t.Fatalf("override: %d", code)
		}
		if code, _ := e.call(hr, "PUT", path+items["I-001"]["id"].(string), map[string]interface{}{"amount": -5}); code != http.StatusBadRequest {
			t.Errorf("negative: want 400 got %d", code)
		}
	})

	t.Run("applying feeds payroll once", func(t *testing.T) {
		apply := "/api/admin/bonus-runs/" + runID + "/apply"
		if code, _ := e.call(finance, "POST", apply, nil); code != http.StatusForbidden {
			t.Errorf("finance apply: want 403 got %d", code)
		}
		if code, out := e.call(hr, "POST", apply, nil); code != http.StatusOK || out["applied_count"].(float64) != 1 {
			t.Fatalf("apply: %d %v", code, out)
		}
		if code, _ := e.call(hr, "POST", apply, nil); code != http.StatusConflict {
			t.Errorf("apply twice: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("calculate: %d", code)
		}
		gross, _, _ := itemFor(t, e)
		if gross != 17300000+10000000 {
			t.Errorf("gross = %d want 27300000", gross)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM variable_inputs WHERE period_id = $1 AND source = 'bonus'`, inputPeriod).Scan(&n)
		if n != 1 {
			t.Errorf("bonus inputs = %d want 1", n)
		}
	})

	t.Run("cancelling pulls the inputs back", func(t *testing.T) {
		if code, _ := e.call(hr, "PUT", "/api/admin/bonus-runs/"+runID+"/items/"+runItems(t, e, runID)["I-001"]["id"].(string), map[string]interface{}{"excluded": true}); code != http.StatusConflict {
			t.Errorf("editing an applied run: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/bonus-runs/"+runID+"/cancel", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusOK {
			t.Fatalf("cancel: %d", code)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM variable_inputs WHERE period_id = $1 AND source = 'bonus'`, inputPeriod).Scan(&n)
		if n != 0 {
			t.Errorf("inputs left behind: %d", n)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/bonus-runs/"+runID+"/cancel", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusConflict {
			t.Errorf("cancel twice: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/bonus-runs", create); code != http.StatusCreated {
			t.Errorf("a cancelled run frees the slot: got %d", code)
		}
	})

	t.Run("a period past review is frozen", func(t *testing.T) {
		e.db.Exec(`UPDATE payroll_periods SET status = 'reviewed' WHERE id = $1`, inputPeriod)
		other := map[string]interface{}{"kind": "bonus", "name": "Bonus", "period_id": inputPeriod, "reference_date": "2031-11-30", "multiplier": 1}
		if code, _ := e.call(hr, "POST", "/api/admin/bonus-runs", other); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
	})
}

func TestGeneralBonusRun(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	mk := func(extra map[string]interface{}) (int, map[string]interface{}) {
		body := map[string]interface{}{"kind": "bonus", "name": "Bonus Tahunan", "period_id": inputPeriod, "reference_date": "2031-11-30"}
		for k, v := range extra {
			body[k] = v
		}
		return e.call(hr, "POST", "/api/admin/bonus-runs", body)
	}
	if code, _ := mk(nil); code != http.StatusBadRequest {
		t.Errorf("bonus without multiplier or amount: want 400 got %d", code)
	}
	code, out := mk(map[string]interface{}{"multiplier": 2})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	if got := runItems(t, e, out["id"].(string))["I-001"]["amount"].(float64); got != 34600000 {
		t.Errorf("2 x base = %v", got)
	}
	code, out = mk(map[string]interface{}{"fixed_amount": 1000000})
	if code != http.StatusCreated {
		t.Fatalf("fixed: %d", code)
	}
	if got := runItems(t, e, out["id"].(string))["I-002"]["amount"].(float64); got != 1000000 {
		t.Errorf("fixed bonus = %v", got)
	}
}
