package tests

import (
	"net/http"
	"testing"
)

func TestSettingsAreValidatedAndApplied(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM company_settings`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings`) })

	t.Run("read for staff, write only with settings.manage", func(t *testing.T) {
		if code, _ := e.call(finance, "GET", "/api/admin/settings", nil); code != http.StatusOK {
			t.Errorf("finance read: want 200 got %d", code)
		}
		if code, _ := e.call(finance, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"payroll.unpaid_leave_divisor": 26}}); code != http.StatusForbidden {
			t.Errorf("finance write: want 403 got %d", code)
		}
		if code, _ := e.call(employee, "GET", "/api/admin/settings", nil); code != http.StatusForbidden {
			t.Errorf("employee read: want 403 got %d", code)
		}
	})

	t.Run("validation is all-or-nothing", func(t *testing.T) {
		bad := map[string]interface{}{"values": map[string]interface{}{"payroll.unpaid_leave_divisor": 26, "overtime.rest_9th_hour": 40}}
		if code, _ := e.call(hr, "PUT", "/api/admin/settings", bad); code != http.StatusBadRequest {
			t.Fatalf("want 400 got %d", code)
		}
		_, out := e.call(hr, "GET", "/api/admin/settings", nil)
		if out["values"].(map[string]interface{})["payroll.unpaid_leave_divisor"].(float64) != 21 {
			t.Error("a rejected request must not change anything")
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"unknown.key": 1}}); code != http.StatusBadRequest {
			t.Errorf("unknown key: want 400 got %d", code)
		}
	})

	t.Run("saved values are returned and audited", func(t *testing.T) {
		ok := map[string]interface{}{"values": map[string]interface{}{"payroll.unpaid_leave_divisor": 27, "overtime.saturday_is_rest_day": false}}
		if code, _ := e.call(hr, "PUT", "/api/admin/settings", ok); code != http.StatusOK {
			t.Fatalf("want 200 got %d", code)
		}
		_, out := e.call(hr, "GET", "/api/admin/settings", nil)
		v := out["values"].(map[string]interface{})
		if v["payroll.unpaid_leave_divisor"].(float64) != 27 || v["overtime.saturday_is_rest_day"] != false {
			t.Errorf("unexpected values %v", v)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'UPDATE_SETTINGS'`).Scan(&n)
		if n == 0 {
			t.Error("changes must be audited")
		}
	})

	t.Run("overtime sync follows the saturday setting", func(t *testing.T) {
		setupInputs(t, e)
		addRequest(t, e, "overtime", 8, 0, "2031-11-29", "approved") // Saturday, 8h
		path := "/api/admin/payroll/periods/" + inputPeriod + "/sync-inputs"
		if code, _ := e.call(hr, "POST", path, nil); code != http.StatusOK {
			t.Fatalf("sync: %d", code)
		}
		var amount int64
		e.db.QueryRow(`SELECT amount FROM variable_inputs WHERE period_id = $1`, inputPeriod).Scan(&amount)
		// Saturday as a workday: 1h x1.5 + 7h x2.0 = 15.5 hourly rates of 100.000
		if amount != 1_550_000 {
			t.Errorf("amount=%d want 1550000", amount)
		}
	})
}

func TestCalculationFollowsTenantParameters(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM company_settings`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings`) })
	setupInputs(t, e)
	purgeRuns(e, inputPeriod)
	calc := "/api/admin/payroll/periods/" + inputPeriod + "/calculate"
	employeeBPJS := func() int64 {
		var v int64
		e.db.QueryRow(`SELECT pi.bpjs_employee FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&v)
		return v
	}

	if code, out := e.call(hr, "POST", calc, nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	// 17.300.000: JHT 2% = 346.000, JP 1% of 10.042.300 = 100.423, Kesehatan 1% of 12.000.000 = 120.000
	if got := employeeBPJS(); got != 566423 {
		t.Fatalf("default BPJS = %d want 566423", got)
	}

	addRuleVersion(t, e, "bpjs", map[string]interface{}{"effective_from": "2031-06-01", "rates": map[string]interface{}{
		"jht_employee_rate": 0, "jht_employer_rate": 0.037, "jp_employee_rate": 0.01, "jp_employer_rate": 0.02, "jp_wage_ceiling": 10042300,
		"jkm_employer_rate": 0.003, "jkk_risk_class_rates": []float64{0.0024, 0.0054, 0.0089, 0.0127, 0.0174},
		"kesehatan_employee_rate": 0.01, "kesehatan_employer_rate": 0.04, "kesehatan_wage_ceiling": 5000000}})
	e.call(hr, "POST", calc, nil)
	// JHT off, Kesehatan capped at 5.000.000 -> 100.423 + 50.000
	if got := employeeBPJS(); got != 150423 {
		t.Errorf("tenant BPJS = %d want 150423", got)
	}
}
