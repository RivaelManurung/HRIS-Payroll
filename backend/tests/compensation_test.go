package tests

import (
	"net/http"
	"testing"
)

func cleanCompensation(t *testing.T, e *env) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM employee_compensations WHERE employee_external_id = 'I-001'`,
		`DELETE FROM employee_compensations WHERE pay_component_id IN (SELECT id FROM pay_components WHERE code LIKE 'T\_%')`,
		`DELETE FROM pay_components WHERE code LIKE 'T\_%'`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func itemFor(t *testing.T, e *env) (gross, net, bpjs int64) {
	t.Helper()
	err := e.db.QueryRow(`SELECT pi.gross_income, pi.net_income, pi.bpjs_employee FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id JOIN payroll_runs pr ON pr.id = pi.run_id
		WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&gross, &net, &bpjs)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestComponentsAndCompensation(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	cleanCompensation(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	purgeRuns(e, inputPeriod)

	taxable := map[string]interface{}{"code": "T_ALLOW", "name": "Tunjangan Tes", "type": "fixed_allowance", "is_taxable": true, "is_bpjs_base": true}
	free := map[string]interface{}{"code": "T_FREE", "name": "Tunjangan Bebas Pajak", "type": "fixed_allowance", "is_taxable": false, "is_bpjs_base": false}

	t.Run("permissions and validation", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", "/api/admin/components", taxable); code != http.StatusForbidden {
			t.Errorf("finance create: want 403 got %d", code)
		}
		if code, _ := e.call(finance, "GET", "/api/admin/components", nil); code != http.StatusOK {
			t.Errorf("finance read: want 200 got %d", code)
		}
		if code, _ := e.call(employee, "GET", "/api/admin/components", nil); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
		bad := []map[string]interface{}{
			{"code": "bad code", "name": "x", "type": "fixed_allowance"},
			{"code": "T_X", "name": "", "type": "fixed_allowance"},
			{"code": "T_X", "name": "x", "type": "deduction"},
		}
		for i, b := range bad {
			if code, _ := e.call(hr, "POST", "/api/admin/components", b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})

	var taxableID, freeID string
	t.Run("create and duplicate", func(t *testing.T) {
		code, out := e.call(hr, "POST", "/api/admin/components", taxable)
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		taxableID = out["id"].(string)
		_, out2 := e.call(hr, "POST", "/api/admin/components", free)
		freeID = out2["id"].(string)
		if code, _ := e.call(hr, "POST", "/api/admin/components", taxable); code != http.StatusConflict {
			t.Errorf("duplicate code: want 409 got %d", code)
		}
	})

	assign := func(a actor, comp string, amount int64, from string) int {
		code, _ := e.call(a, "POST", "/api/admin/people/I-001/compensation",
			map[string]interface{}{"component_id": comp, "amount": amount, "effective_start": from})
		return code
	}

	t.Run("assignments feed the calculation by their flags", func(t *testing.T) {
		if code := assign(finance, taxableID, 5000000, "2031-01-01"); code != http.StatusForbidden {
			t.Errorf("finance assign: want 403 got %d", code)
		}
		if code := assign(hr, taxableID, 5000000, "2031-01-01"); code != http.StatusCreated {
			t.Fatalf("assign: %d", code)
		}
		calc := "/api/admin/payroll/periods/" + inputPeriod + "/calculate"
		if code, _ := e.call(hr, "POST", calc, nil); code != http.StatusOK {
			t.Fatalf("calculate: %d", code)
		}
		gross, net, bpjs := itemFor(t, e)
		// 17.300.000 + 5.000.000; JHT 2% of 22.300.000 + JP 100.423 + Kesehatan 120.000
		if gross != 22300000 || bpjs != 446000+100423+120000 {
			t.Errorf("gross=%d bpjs=%d", gross, bpjs)
		}

		if code := assign(hr, freeID, 1000000, "2031-01-01"); code != http.StatusCreated {
			t.Fatalf("assign free: %d", code)
		}
		e.call(hr, "POST", calc, nil)
		gross2, net2, _ := itemFor(t, e)
		if gross2 != gross || net2 != net+1000000 {
			t.Errorf("non-taxable allowance: gross %d->%d net %d->%d", gross, gross2, net, net2)
		}
	})

	t.Run("reassignment keeps history and is not backdated", func(t *testing.T) {
		if code := assign(hr, taxableID, 6000000, "2031-01-01"); code != http.StatusConflict {
			t.Errorf("same start date: want 409 got %d", code)
		}
		if code := assign(hr, taxableID, 6000000, "2031-06-01"); code != http.StatusCreated {
			t.Fatalf("raise: %d", code)
		}
		var closed string
		e.db.QueryRow(`SELECT effective_end::text FROM employee_compensations WHERE employee_external_id = 'I-001'
			AND pay_component_id = $1 AND amount = 5000000`, taxableID).Scan(&closed)
		if closed != "2031-05-31" {
			t.Errorf("previous row closed on %q", closed)
		}
		e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil)
		if gross, _, _ := itemFor(t, e); gross != 17300000+6000000 {
			t.Errorf("period end falls in the new amount, gross=%d", gross)
		}
		_, list := e.callList(hr, "/api/admin/people/I-001/compensation")
		if len(list) != 3 {
			t.Errorf("history rows=%d want 3", len(list))
		}
	})

	t.Run("ending an assignment", func(t *testing.T) {
		var id string
		e.db.QueryRow(`SELECT id::text FROM employee_compensations WHERE employee_external_id = 'I-001' AND pay_component_id = $1 AND effective_end IS NULL`, freeID).Scan(&id)
		path := "/api/admin/people/I-001/compensation/" + id + "/end"
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"effective_end": "2030-01-01"}); code != http.StatusConflict {
			t.Errorf("end before start: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"effective_end": "2031-08-31"}); code != http.StatusOK {
			t.Errorf("end: want 200 got %d", code)
		}
		if code, _ := e.call(hr, "POST", path, map[string]interface{}{"effective_end": "2031-09-30"}); code != http.StatusConflict {
			t.Errorf("end twice: want 409 got %d", code)
		}
	})
}

func TestInactiveComponentCannotBeAssigned(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM employee_compensations WHERE pay_component_id IN (SELECT id FROM pay_components WHERE code = 'TJ_NONAKTIF')`)
	e.db.Exec(`DELETE FROM pay_components WHERE code = 'TJ_NONAKTIF'`)
	code, out := e.call(hr, "POST", "/api/admin/components", map[string]interface{}{"code": "TJ_NONAKTIF", "name": "Uji nonaktif", "type": "fixed_allowance", "default_amount": 100000})
	if code != http.StatusCreated {
		t.Fatalf("create: %d", code)
	}
	id := out["id"].(string)
	assign := func() int {
		c, _ := e.call(hr, "POST", "/api/admin/people/I-001/compensation", map[string]interface{}{"component_id": id, "amount": 100000, "effective_start": "2025-01-01"})
		return c
	}
	if assign() != http.StatusCreated && assign() != http.StatusOK {
		t.Fatal("an active component can be assigned")
	}
	if c, _ := e.call(hr, "PUT", "/api/admin/components/"+id, map[string]interface{}{"name": "Uji nonaktif", "is_taxable": true, "default_amount": 100000, "is_active": false}); c != http.StatusOK {
		t.Fatalf("deactivate: %d", c)
	}
	if c, _ := e.call(hr, "POST", "/api/admin/people/I-001/compensation", map[string]interface{}{"component_id": id, "amount": 200000, "effective_start": "2025-02-01"}); c == http.StatusCreated || c == http.StatusOK {
		t.Errorf("an inactive component must not be assigned, got %d", c)
	}
	var creator string
	e.db.QueryRow(`SELECT COALESCE(created_by::text, '') FROM pay_components WHERE id = $1::uuid`, id).Scan(&creator)
	if creator == "" {
		t.Error("created_by must be recorded")
	}
}
