package tests

import (
	"net/http"
	"testing"
)

func newProduct(t *testing.T, e *env, over map[string]interface{}) string {
	t.Helper()
	code, out := e.call(hr, "POST", "/api/admin/loan-products", productBody(over))
	if code != http.StatusCreated {
		t.Fatalf("create product: %d %v", code, out)
	}
	return out["id"].(string)
}

func loanBody(pid string, principal int64, tenor int) map[string]interface{} {
	return map[string]interface{}{"employee_external_id": "I-001", "product_id": pid, "principal": principal, "tenor_months": tenor, "start_month": "2031-11-01"}
}

func TestCreateLoanWithFlatProduct(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "max_tenor_months": 24})
	code, out := e.createLoan(loanBody(pid, 12000000, 12))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	var n int
	var interest, amount int64
	e.db.QueryRow(`SELECT COUNT(*), MIN(interest_amount), MIN(amount) FROM loan_installments WHERE loan_id = $1`, id).Scan(&n, &interest, &amount)
	if n != 12 || interest != 120000 || amount != 1120000 {
		t.Errorf("installments n=%d interest=%d amount=%d", n, interest, amount)
	}
	if got := ledgerSum(e, id, "disbursement", "principal"); got != 12000000 {
		t.Errorf("disbursement = %d", got)
	}
	var bps string
	e.db.QueryRow(`SELECT rules_snapshot->>'rate_bps' FROM loans WHERE id = $1`, id).Scan(&bps)
	if bps != "1200" {
		t.Errorf("snapshot rate_bps = %q", bps)
	}
}

func TestCreateLoanRejectsInactiveProduct(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, nil)
	e.call(hr, "POST", "/api/admin/loan-products/"+pid+"/deactivate", nil)
	if code, _ := e.createLoan(loanBody(pid, 1000000, 6)); code != http.StatusBadRequest {
		t.Errorf("inactive product: want 400 got %d", code)
	}
	if code, _ := e.createLoan(loanBody("", 1000000, 6)); code != http.StatusBadRequest {
		t.Errorf("no product: want 400 got %d", code)
	}
}

func TestLoanKeepsWorkingAfterProductDeactivated(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0})
	_, out := e.createLoan(loanBody(pid, 1200000, 4))
	id := out["id"].(string)
	e.call(hr, "POST", "/api/admin/loan-products/"+pid+"/deactivate", nil)
	if code, _ := e.call(hr, "GET", "/api/admin/loans/"+id, nil); code != http.StatusOK {
		t.Errorf("detail after deactivation: %d", code)
	}
	_, sync := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/sync-inputs", nil)
	if sync["synced_count"].(float64) != 1 {
		t.Errorf("payroll must still pull the installment: %v", sync)
	}
}

func TestCreateLoanRespectsProductLimits(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "max_tenor_months": 6, "max_amount": 5000000, "method": "NONE", "rate_bps": 0})
	if code, _ := e.createLoan(loanBody(pid, 1000000, 7)); code != http.StatusBadRequest {
		t.Errorf("tenor over limit: got %d", code)
	}
	if code, _ := e.createLoan(loanBody(pid, 6000000, 6)); code != http.StatusBadRequest {
		t.Errorf("amount over limit: got %d", code)
	}
	if code, _ := e.createLoan(loanBody(pid, 5000000, 6)); code != http.StatusCreated {
		t.Errorf("within limits: got %d", code)
	}
	pid2 := newProduct(t, e, map[string]interface{}{"name": "Uji Masa Kerja", "min_service_months": 600})
	if code, _ := e.createLoan(loanBody(pid2, 1000000, 6)); code != http.StatusBadRequest {
		t.Errorf("service months: got %d", code)
	}
}

func TestLoanPreviewMatchesCreated(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "ANNUITY"})
	var before int
	e.db.QueryRow(`SELECT COUNT(*) FROM loans`).Scan(&before)
	code, prev := e.call(hr, "POST", "/api/admin/loans/preview", loanBody(pid, 12000000, 12))
	if code != http.StatusOK {
		t.Fatalf("preview: %d %v", code, prev)
	}
	var after int
	e.db.QueryRow(`SELECT COUNT(*) FROM loans`).Scan(&after)
	if before != after {
		t.Errorf("preview wrote a loan")
	}
	_, out := e.createLoan(loanBody(pid, 12000000, 12))
	rows := prev["rows"].([]interface{})
	var stored []int64
	r, _ := e.db.Query(`SELECT interest_amount FROM loan_installments WHERE loan_id = $1 ORDER BY seq`, out["id"])
	defer r.Close()
	for r.Next() {
		var v int64
		r.Scan(&v)
		stored = append(stored, v)
	}
	if len(rows) != 12 || len(stored) != 12 {
		t.Fatalf("rows %d stored %d", len(rows), len(stored))
	}
	for i, row := range rows {
		if int64(row.(map[string]interface{})["interest"].(float64)) != stored[i] {
			t.Errorf("row %d: preview interest differs from stored", i+1)
		}
	}
}
