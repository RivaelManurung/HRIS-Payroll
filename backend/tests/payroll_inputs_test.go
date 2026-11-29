package tests

import (
	"net/http"
	"testing"
)

const inputPeriod = "00000000-0000-0000-0000-0000000000b1"

func setupInputs(t *testing.T, e *env) {
	t.Helper()
	purgeLoans(t, e, "I-001")
	purgeLoans(t, e, "I-002")
	purgeRuns(e, inputPeriod)
	for _, q := range []string{
		`DELETE FROM payroll_adjustments WHERE period_id = '` + inputPeriod + `'`,
		`DELETE FROM bonus_runs WHERE period_id = '` + inputPeriod + `'`,
		`DELETE FROM employee_compensations WHERE employee_external_id = 'I-001'`,
		`DELETE FROM variable_inputs WHERE period_id = '` + inputPeriod + `'`,
		// employee_snapshots.period_id has no FK, so deleting the period leaves its snapshots behind; a stale I-002 copy
		// from an earlier run makes the next calculation 422 for lack of a salary structure.
		`DELETE FROM employee_snapshots WHERE period_id = '` + inputPeriod + `'`,
		`DELETE FROM payroll_periods WHERE id = '` + inputPeriod + `'`,
		`DELETE FROM employee_requests WHERE employee_external_id = 'I-001'`,
		`DELETE FROM employee_profiles WHERE employee_external_id = 'I-001'`,
		`DELETE FROM salary_structures WHERE employee_external_id = 'I-001'`,
		`DELETE FROM employee_snapshots WHERE employee_external_id = 'I-001'`,
		`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status)
		 VALUES ('` + inputPeriod + `', '` + companyID + `', 'Payroll Tes', 2031, 11, '2031-11-01', '2031-11-30', 'draft')
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		 VALUES (uuid_generate_v4(), '` + companyID + `', NULL, 'I-001', 'Ina Input', '2020-01-01', 'permanent', 'TK/0', TRUE)`,
		`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
		 VALUES (uuid_generate_v4(), '` + companyID + `', 'I-001', 17300000, '2020-01-01')`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
}

func addRequest(t *testing.T, e *env, kind string, hours float64, amount int64, date, status string) {
	t.Helper()
	_, err := e.db.Exec(`INSERT INTO employee_requests (id, company_id, employee_external_id, type, amount, hours, request_date, reason, status)
		VALUES (uuid_generate_v4(), $1, 'I-001', $2, $3, $4, $5, 'tes', $6)`, companyID, kind, amount, hours, date, status)
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncPeriodInputs(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	addRequest(t, e, "overtime", 3, 0, "2031-11-24", "approved") // Monday: 550.000
	addRequest(t, e, "overtime", 8, 0, "2031-11-29", "approved") // Saturday: 1.600.000
	addRequest(t, e, "reimbursement", 0, 250000, "2031-11-10", "approved")
	addRequest(t, e, "overtime", 2, 0, "2031-11-12", "pending")  // not approved
	addRequest(t, e, "overtime", 2, 0, "2031-12-03", "approved") // outside the period
	path := "/api/admin/payroll/periods/" + inputPeriod + "/sync-inputs"

	if code, _ := e.call(finance, "POST", path, nil); code != http.StatusForbidden {
		t.Errorf("finance: want 403 got %d", code)
	}
	code, out := e.call(hr, "POST", path, nil)
	if code != http.StatusOK || out["synced_count"].(float64) != 3 {
		t.Fatalf("first sync: %d %v", code, out)
	}
	_, again := e.call(hr, "POST", path, nil)
	if again["synced_count"].(float64) != 0 {
		t.Errorf("second sync must add nothing, got %v", again["synced_count"])
	}
	var total int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM variable_inputs WHERE period_id = $1`, inputPeriod).Scan(&total)
	if total != 550000+1600000+250000 {
		t.Errorf("total inputs=%d", total)
	}

	t.Run("a consumed request is not pulled into another period", func(t *testing.T) {
		other := "00000000-0000-0000-0000-0000000000b2"
		purgeRuns(e, other)
		e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, other)
		e.db.Exec(`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status)
			VALUES ($1, $2, 'Payroll Tes 2', 2031, 10, '2031-10-01', '2031-12-31', 'draft')`, other, companyID)
		defer e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, other)
		_, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+other+"/sync-inputs", nil)
		if out["synced_count"].(float64) != 1 {
			t.Errorf("only the December overtime is still unconsumed, got %v", out["synced_count"])
		}
	})
}

func TestManualInputsAndPeriodState(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	base := "/api/admin/payroll/periods/" + inputPeriod + "/inputs"
	valid := map[string]interface{}{"employee_external_id": "I-001", "component_code": "THR", "amount": 5000000, "notes": "THR"}

	t.Run("validation", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"employee_external_id": "I-001", "component_code": "TJ_MAKAN", "amount": 1000},
			{"employee_external_id": "I-001", "component_code": "THR", "amount": 0},
			{"employee_external_id": "I-001", "component_code": "THR", "amount": 1000000000000},
			{"employee_external_id": "NOPE", "component_code": "THR", "amount": 1000},
		}
		for i, b := range bad {
			if code, _ := e.call(hr, "POST", base, b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})
	t.Run("permissions", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", base, valid); code != http.StatusForbidden {
			t.Errorf("finance add: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "GET", base, nil); code != http.StatusOK {
			t.Errorf("auditor read: want 200 got %d", code)
		}
	})

	var id string
	t.Run("add then delete", func(t *testing.T) {
		code, out := e.call(hr, "POST", base, valid)
		if code != http.StatusCreated {
			t.Fatalf("add: %d %v", code, out)
		}
		id = out["id"].(string)
		if code, _ := e.call(hr, "DELETE", base+"/"+id, nil); code != http.StatusOK {
			t.Errorf("delete: want 200 got %d", code)
		}
		if code, _ := e.call(hr, "DELETE", base+"/"+id, nil); code != http.StatusNotFound {
			t.Errorf("delete twice: want 404 got %d", code)
		}
	})
	t.Run("inputs are frozen after review", func(t *testing.T) {
		code, out := e.call(hr, "POST", base, valid)
		if code != http.StatusCreated {
			t.Fatalf("add: %d", code)
		}
		e.db.Exec(`UPDATE payroll_periods SET status = 'reviewed' WHERE id = $1`, inputPeriod)
		if code, _ := e.call(hr, "POST", base, valid); code != http.StatusConflict {
			t.Errorf("add: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "DELETE", base+"/"+out["id"].(string), nil); code != http.StatusConflict {
			t.Errorf("delete: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/sync-inputs", nil); code != http.StatusConflict {
			t.Errorf("sync: want 409 got %d", code)
		}
	})
}

func TestMarkPaid(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	path := "/api/admin/payroll/periods/" + inputPeriod + "/paid"

	if code, _ := e.call(hr, "POST", path, nil); code != http.StatusForbidden {
		t.Errorf("hr: want 403 got %d", code)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
	if code, _ := e.call(finance, "POST", path, nil); code != http.StatusConflict {
		t.Errorf("approved is not paid-able: want 409 got %d", code)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'locked' WHERE id = $1`, inputPeriod)
	if code, _ := e.call(finance, "POST", path, nil); code != http.StatusOK {
		t.Errorf("locked: want 200 got %d", code)
	}
	if code, _ := e.call(finance, "POST", path, nil); code != http.StatusConflict {
		t.Errorf("paid twice: want 409 got %d", code)
	}
}
