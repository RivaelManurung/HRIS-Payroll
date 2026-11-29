package tests

import (
	"net/http"
	"testing"
)

func calc(out map[string]interface{}, key string) map[string]interface{} {
	return out[key].(map[string]interface{})
}

func TestSimulationRunsTheRealEngineAndStoresNothing(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	count := func(q string) (n int) { e.db.QueryRow(q).Scan(&n); return }
	itemsBefore, auditBefore := count(`SELECT COUNT(*) FROM payroll_items`), count(`SELECT COUNT(*) FROM audit_logs`)
	sim := func(a actor, body map[string]interface{}) (int, map[string]interface{}) {
		return e.call(a, "POST", "/api/admin/payroll/simulate", body)
	}

	t.Run("permissions", func(t *testing.T) {
		if code, _ := sim(employee, map[string]interface{}{"month": 5, "base_salary": 1000000}); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
		if code, _ := sim(auditor, map[string]interface{}{"month": 5, "base_salary": 1000000, "ptkp_status": "TK/0"}); code != http.StatusOK {
			t.Errorf("auditor: want 200 got %d", code)
		}
	})

	t.Run("hypothetical employee", func(t *testing.T) {
		code, out := sim(hr, map[string]interface{}{"month": 5, "base_salary": 10000000, "ptkp_status": "TK/0", "has_npwp": true})
		if code != http.StatusOK {
			t.Fatalf("got %d", code)
		}
		c := calc(out, "calculation")
		bp := c["bpjs_result"].(map[string]interface{})
		if c["gross_income"].(float64) != 10000000 || bp["jht_employee"].(float64) != 200000 {
			t.Errorf("calculation: %v", c)
		}
		want := c["gross_income"].(float64) - c["total_employee_deductions"].(float64)
		if c["net_income"].(float64) != want {
			t.Errorf("net %v != gross - deductions %v", c["net_income"], want)
		}
		if out["baseline"] != nil {
			t.Error("no employee means no baseline")
		}
	})

	t.Run("allowance flags", func(t *testing.T) {
		_, base := sim(hr, map[string]interface{}{"month": 5, "base_salary": 10000000, "has_npwp": true, "ptkp_status": "TK/0"})
		_, free := sim(hr, map[string]interface{}{"month": 5, "base_salary": 10000000, "has_npwp": true, "ptkp_status": "TK/0",
			"allowances": []map[string]interface{}{{"name": "Uang makan", "amount": 1000000, "taxable": false, "bpjs_base": false}}})
		b, f := calc(base, "calculation"), calc(free, "calculation")
		if f["gross_income"] != b["gross_income"] || f["net_income"].(float64) != b["net_income"].(float64)+1000000 {
			t.Errorf("non-taxable allowance: base %v free %v", b, f)
		}
	})

	t.Run("existing employee compared with the current state", func(t *testing.T) {
		code, out := sim(hr, map[string]interface{}{"employee_external_id": "I-001", "month": 5, "base_salary": 20000000})
		if code != http.StatusOK {
			t.Fatalf("got %d", code)
		}
		if calc(out, "calculation")["gross_income"].(float64) != 20000000 || calc(out, "baseline")["gross_income"].(float64) != 17300000 {
			t.Errorf("scenario vs baseline: %v / %v", calc(out, "calculation")["gross_income"], calc(out, "baseline")["gross_income"])
		}
		if code, _ := sim(hr, map[string]interface{}{"employee_external_id": "NOPE", "month": 5}); code != http.StatusNotFound {
			t.Errorf("unknown employee: want 404 got %d", code)
		}
	})

	t.Run("follows tenant parameters", func(t *testing.T) {
		e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"bpjs.jkk_risk_class": 3}})
		defer e.db.Exec(`DELETE FROM company_settings`)
		_, out := sim(hr, map[string]interface{}{"month": 5, "base_salary": 10000000, "ptkp_status": "TK/0"})
		// JKK class 3 = 0.89% of 10.000.000
		if calc(calc(out, "calculation"), "bpjs_result")["jkk_employer"].(float64) != 89000 {
			t.Errorf("JKK must follow the company risk class: %v", calc(out, "calculation")["bpjs_result"])
		}
	})

	t.Run("validation", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"month": 13},
			{"month": 0},
			{"month": 5, "base_salary": -1},
			{"month": 5, "overtime_amount": 1000000000000},
			{"month": 5, "ptkp_status": "XX/9"},
			{"month": 5, "ptkp_status": "K/I/1", "base_salary": 1000000},
			{"month": 5, "base_salary": 1000000},
			{"month": 5, "unpaid_leave_days": 40},
			{"month": 5, "allowances": make([]map[string]interface{}, 21)},
		}
		for i, b := range bad {
			if code, _ := sim(hr, b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})

	if got := count(`SELECT COUNT(*) FROM payroll_items`); got != itemsBefore {
		t.Errorf("simulation wrote payroll items: %d -> %d", itemsBefore, got)
	}
	// Only the explicit settings update may have added audit rows, never the simulations.
	if got := count(`SELECT COUNT(*) FROM audit_logs WHERE action LIKE '%SIMULAT%'`); got != 0 {
		t.Errorf("simulations must not be audited as writes, got %d", got)
	}
	_ = auditBefore
}

func TestDecemberUsesPriorMonthsOfTheYear(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	const earlier = "00000000-0000-0000-0000-0000000000b3"
	clean := func() {
		purgeRuns(e, earlier)
		e.db.Exec(`DELETE FROM employee_snapshots WHERE period_id = $1`, earlier)
		e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, earlier)
	}
	clean()
	defer clean()
	stmts := []string{
		`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status)
		 VALUES ('` + earlier + `', '` + companyID + `', 'Januari 2032', 2032, 1, '2032-01-01', '2032-01-31', 'locked')`,
		`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		 VALUES ('00000000-0000-0000-0000-0000000000c1', '` + companyID + `', '` + earlier + `', 'I-001', 'Ina Input', '2020-01-01', 'permanent', 'TK/0', TRUE)`,
		`INSERT INTO payroll_runs (id, period_id) VALUES ('00000000-0000-0000-0000-0000000000d1', '` + earlier + `')`,
		`INSERT INTO payroll_items (id, run_id, employee_snapshot_id, base_salary, gross_income, pph21_amount, net_income, result_snapshot)
		 VALUES (uuid_generate_v4(), '00000000-0000-0000-0000-0000000000d1', '00000000-0000-0000-0000-0000000000c1',
		         10000000, 10000000, 500000, 9000000, '{"bpjs_result":{"deductible_pension":300000}}')`,
	}
	for _, q := range stmts {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	code, out := e.call(hr, "POST", "/api/admin/payroll/simulate", map[string]interface{}{"employee_external_id": "I-001", "year": 2032, "month": 12})
	if code != http.StatusOK {
		t.Fatalf("got %d", code)
	}
	tax := calc(calc(out, "calculation"), "tax_result")
	if tax["tax_withheld_previous_months"].(float64) != 500000 {
		t.Errorf("previous withholding not carried into December: %v", tax)
	}
	if tax["method"] != "DECEMBER_RECONCILIATION" {
		t.Errorf("method = %v", tax["method"])
	}
}
