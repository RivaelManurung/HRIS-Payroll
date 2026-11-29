package tests

import (
	"net/http"
	"testing"
)

func defaultProductID(t *testing.T, e *env) string {
	t.Helper()
	var id string
	if err := e.db.QueryRow(`SELECT id::text FROM loan_products WHERE company_id = $1 AND name = 'Pinjaman karyawan'`, companyID).Scan(&id); err != nil {
		t.Fatalf("default loan product: %v", err)
	}
	return id
}

// createLoan files a loan as HR and has Finance approve it, the way direct creation now works.
// A failed creation is returned as is.
func (e *env) createLoan(body map[string]interface{}) (int, map[string]interface{}) {
	e.t.Helper()
	code, out := e.call(hr, "POST", "/api/admin/loans", body)
	if code != http.StatusCreated {
		return code, out
	}
	if c, o := e.call(finance, "POST", "/api/admin/loans/"+out["id"].(string)+"/approve", nil); c != http.StatusOK {
		e.t.Fatalf("approve: %d %v", c, o)
	}
	return code, out
}

func newLoan(t *testing.T, e *env, principal int64, tenor int) string {
	t.Helper()
	code, out := e.createLoan(map[string]interface{}{
		"employee_external_id": "I-001", "product_id": defaultProductID(t, e), "principal": principal, "tenor_months": tenor, "start_month": "2031-11-01",
	})
	if code != http.StatusCreated {
		t.Fatalf("create loan: %d %v", code, out)
	}
	return out["id"].(string)
}

func installmentStatuses(e *env, loanID string) map[string]int {
	got := map[string]int{}
	rows, _ := e.db.Query(`SELECT status FROM loan_installments WHERE loan_id = $1`, loanID)
	defer rows.Close()
	for rows.Next() {
		var s string
		rows.Scan(&s)
		got[s]++
	}
	return got
}

func TestLoanCreationRules(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	body := func(m map[string]interface{}) map[string]interface{} {
		base := map[string]interface{}{"employee_external_id": "I-001", "product_id": defaultProductID(t, e), "principal": 6000000, "tenor_months": 6, "start_month": "2031-11-01"}
		for k, v := range m {
			base[k] = v
		}
		return base
	}

	if code, _ := e.call(finance, "POST", "/api/admin/loans", body(nil)); code != http.StatusForbidden {
		t.Errorf("finance create: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "GET", "/api/admin/loans", nil); code != http.StatusOK {
		t.Errorf("finance read: want 200 got %d", code)
	}
	if code, _ := e.call(employee, "GET", "/api/admin/loans", nil); code != http.StatusForbidden {
		t.Errorf("employee read: want 403 got %d", code)
	}
	bad := []map[string]interface{}{
		{"principal": 60000000}, // above 3 x 17.300.000
		{"tenor_months": 25},    // above default 24
		{"principal": 0},
		{"employee_external_id": "NOPE"},
		{"start_month": "11/2031"},
		{"start_month": "2020-01-01"}, // a month that has already passed
	}
	for i, b := range bad {
		if code, _ := e.createLoan(body(b)); code != http.StatusBadRequest {
			t.Errorf("case %d: want 400 got %d", i, code)
		}
	}

	t.Run("limits are product parameters", func(t *testing.T) {
		pid := defaultProductID(t, e)
		e.db.Exec(`UPDATE loan_products SET max_tenor_months = 36, max_salary_multiple = 0 WHERE id = $1`, pid)
		defer e.db.Exec(`UPDATE loan_products SET max_tenor_months = 24, max_salary_multiple = 3 WHERE id = $1`, pid)
		if code, _ := e.createLoan(body(map[string]interface{}{"principal": 60000000, "tenor_months": 30})); code != http.StatusCreated {
			t.Errorf("raised limits should allow: got %d", code)
		}
	})
}

func TestLoanLifecycleThroughPayroll(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	id := newLoan(t, e, 1200000, 4)
	periodPath := "/api/admin/payroll/periods/" + inputPeriod

	t.Run("schedule is created", func(t *testing.T) {
		code, out := e.call(hr, "GET", "/api/admin/loans/"+id, nil)
		inst := out["installments"].([]interface{})
		if code != http.StatusOK || len(inst) != 4 || inst[0].(map[string]interface{})["amount"].(float64) != 300000 {
			t.Fatalf("detail: %d %v", code, out)
		}
	})

	t.Run("sync pulls the due installment once and payroll deducts it", func(t *testing.T) {
		_, out := e.call(hr, "POST", periodPath+"/sync-inputs", nil)
		if out["synced_count"].(float64) != 1 {
			t.Fatalf("first sync: %v", out)
		}
		_, again := e.call(hr, "POST", periodPath+"/sync-inputs", nil)
		if again["synced_count"].(float64) != 0 {
			t.Errorf("second sync must add nothing: %v", again)
		}
		if code, _ := e.call(hr, "POST", periodPath+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("calculate: %d", code)
		}
		var ded int64
		e.db.QueryRow(`SELECT pi.loan_deduction FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&ded)
		if ded != 300000 {
			t.Errorf("loan deduction = %d want 300000", ded)
		}
	})

	t.Run("cannot close while an installment sits in an open period", func(t *testing.T) {
		if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
	})

	t.Run("locking the period settles the installment", func(t *testing.T) {
		e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
		if code, out := e.call(hr, "POST", periodPath+"/lock", nil); code != http.StatusOK {
			t.Fatalf("lock: %d %v", code, out)
		}
		got := installmentStatuses(e, id)
		if got["deducted"] != 1 || got["scheduled"] != 3 {
			t.Errorf("installments: %v", got)
		}
	})

	t.Run("close refuses while principal is outstanding, write-off cancels the rest", func(t *testing.T) {
		if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusConflict {
			t.Fatalf("close with principal left: want 409 got %d", code)
		}
		if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/write-off", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusOK {
			t.Fatalf("write-off: %d", code)
		}
		got := installmentStatuses(e, id)
		if got["deducted"] != 1 || got["cancelled"] != 3 || got["scheduled"] != 0 {
			t.Errorf("installments: %v", got)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": "Alasan uji coba yang jelas"}); code != http.StatusConflict {
			t.Errorf("closing an inactive loan: want 409 got %d", code)
		}
	})
}

func TestLoanPaidOffWhenLastInstallmentDeducted(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	id := newLoan(t, e, 500000, 1)
	periodPath := "/api/admin/payroll/periods/" + inputPeriod
	e.call(hr, "POST", periodPath+"/sync-inputs", nil)
	e.call(hr, "POST", periodPath+"/calculate", nil)
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
	if code, _ := e.call(hr, "POST", periodPath+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d", code)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "paid_off" {
		t.Errorf("status = %q want paid_off", status)
	}
}
