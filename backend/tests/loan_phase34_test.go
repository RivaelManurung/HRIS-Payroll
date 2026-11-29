package tests

import (
	"net/http"
	"strings"
	"testing"
)

const reasonText = "Alasan uji coba yang jelas"

func TestLoanRequestApprovalFlow(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	purgeLoans(t, e, "EMP-001")
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0})
	req := map[string]interface{}{"product_id": pid, "principal": 2000000, "tenor_months": 4, "start_month": "2031-11-01"}

	code, out := e.call(employee, "POST", "/api/portal/loans", req)
	if code != http.StatusCreated {
		t.Fatalf("request: %d %v", code, out)
	}
	id := out["id"].(string)
	if code, _ := e.call(employee, "POST", "/api/portal/loans", req); code != http.StatusConflict {
		t.Errorf("second open request: want 409 got %d", code)
	}
	if n := installmentStatuses(e, id); len(n) != 0 {
		t.Errorf("a request must not have a schedule yet: %v", n)
	}
	if code, _ := e.call(employee, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("employee approving: want 403 got %d", code)
	}
	if code, out := e.call(hr, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, out)
	}
	if n := installmentStatuses(e, id); n["scheduled"] != 4 {
		t.Errorf("approved schedule = %v", n)
	}
	if got := ledgerSum(e, id, "disbursement", "principal"); got != 2000000 {
		t.Errorf("disbursement = %d", got)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusConflict {
		t.Errorf("approve twice: want 409 got %d", code)
	}
	code, mine := e.call(employee, "GET", "/api/portal/loans/"+id, nil)
	if code != http.StatusOK || mine["loan"] == nil {
		t.Errorf("owner detail: %d", code)
	}
	if code, _ := e.call(finance, "GET", "/api/portal/loans/"+id, nil); code != http.StatusNotFound {
		t.Errorf("someone else's loan on the portal: want 404 got %d", code)
	}
}

func TestLoanRequestRejectAndSelfApproval(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0})
	var id string
	e.db.QueryRow(`INSERT INTO loans (id, company_id, employee_external_id, principal, tenor_months, start_month, created_by, product_id, status)
		VALUES (uuid_generate_v4(), $1, 'I-001', 1000000, 2, '2031-11-01', $2, $3, 'requested') RETURNING id::text`, companyID, hr.userID, pid).Scan(&id)
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("self approval: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/reject", map[string]interface{}{"reason": "x"}); code != http.StatusBadRequest {
		t.Errorf("reject without a real reason: want 400 got %d", code)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/reject", map[string]interface{}{"reason": reasonText}); code != http.StatusOK {
		t.Errorf("reject: got %d", code)
	}
	var st string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&st)
	if st != "rejected" {
		t.Errorf("status = %q", st)
	}
}

func TestLoanManualPayment(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	pay := func(amount int64, key string) (int, map[string]interface{}) {
		return e.call(hr, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": amount, "idempotency_key": key, "channel": "cash"})
	}
	if code, out := pay(1120000, "k1"); code != http.StatusOK {
		t.Fatalf("payment: %d %v", code, out)
	}
	if got := ledgerSum(e, id, "payment", "interest"); got != 240000+1120000 {
		t.Errorf("interest paid = %d (interest settles first)", got)
	}
	if got := ledgerSum(e, id, "payment", "principal"); got != 2000000 {
		t.Errorf("principal paid = %d, must not move", got)
	}
	if code, out := pay(1120000, "k1"); code != http.StatusOK || !strings.Contains(out["message"].(string), "sudah") {
		t.Errorf("same key again: %d %v", code, out)
	}
	if got := ledgerSum(e, id, "payment", "interest"); got != 240000+1120000 {
		t.Errorf("the repeated key paid twice: %d", got)
	}
	if code, _ := pay(99000000, "k2"); code != http.StatusBadRequest {
		t.Errorf("more than is owed: want 400 got %d", code)
	}
	if code, _ := e.call(employee, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": 1000, "idempotency_key": "k3"}); code != http.StatusForbidden {
		t.Errorf("employee recording a payment: want 403 got %d", code)
	}
}

func TestLoanPayoffQuoteAndDiscount(t *testing.T) {
	e := newEnv(t)
	id, pid := pastDueFlatLoan(t, e)
	e.db.Exec(`UPDATE loans SET rules_snapshot = rules_snapshot || '{"payoff_discount_max_pct": 50}' WHERE id = $1`, id)
	_ = pid
	code, q := e.call(hr, "GET", "/api/admin/loans/"+id+"/payoff", nil)
	if code != http.StatusOK || q["principal"].(float64) != 10000000 || q["interest"].(float64) != 1200000 {
		t.Fatalf("quote: %d %v", code, q)
	}
	if q["discount_max"].(float64) != 600000 {
		t.Errorf("discount_max = %v want 600000", q["discount_max"])
	}
	body := func(d int64, key string) map[string]interface{} {
		return map[string]interface{}{"discount": d, "idempotency_key": key}
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/payoff", body(100000, "p1")); code != http.StatusForbidden {
		t.Errorf("discount without waive permission: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", body(700000, "p2")); code != http.StatusBadRequest {
		t.Errorf("discount above the cap: want 400 got %d", code)
	}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", body(600000, "p3")); code != http.StatusOK {
		t.Fatalf("payoff: %d %v", code, out)
	}
	if got := ledgerSum(e, id, "payment", "principal"); got != 12000000 {
		t.Errorf("principal paid = %d want 12000000", got)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "paid_off" {
		t.Errorf("status = %q", status)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", body(0, "p4")); code != http.StatusConflict {
		t.Errorf("paying off twice: want 409 got %d", code)
	}
}

func TestLoanPostpone(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/postpone", map[string]interface{}{"months": 5}); code != http.StatusBadRequest {
		t.Errorf("above the product limit: want 400 got %d", code)
	}
	if code, out := e.call(hr, "POST", "/api/admin/loans/"+id+"/postpone", map[string]interface{}{"months": 2}); code != http.StatusOK {
		t.Fatalf("postpone: %d %v", code, out)
	}
	var first string
	e.db.QueryRow(`SELECT due_month::text FROM loan_installments WHERE loan_id = $1 AND seq = 1`, id).Scan(&first)
	if first != "2032-01-01" {
		t.Errorf("first due = %s want 2032-01-01", first)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/postpone", map[string]interface{}{"months": 2}); code != http.StatusBadRequest {
		t.Errorf("cumulative limit: want 400 got %d", code)
	}
	if code, _ := e.call(employee, "POST", "/api/admin/loans/"+id+"/postpone", map[string]interface{}{"months": 1}); code != http.StatusForbidden {
		t.Errorf("employee postponing: want 403 got %d", code)
	}
}

func TestLoanWaivePenaltyAndWriteOff(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0,
		"penalty_enabled": true, "penalty_kind": "FLAT_PER_MONTH", "penalty_value": 50000})
	_, out := e.createLoan(loanBody(pid, 1200000, 4))
	id := out["id"].(string)
	e.db.Exec(`UPDATE loan_installments SET due_month = '2025-01-01' WHERE loan_id = $1 AND seq = 1`, id)

	owed := func() float64 {
		_, d := e.call(hr, "GET", "/api/admin/loans/"+id, nil)
		return d["summary"].(map[string]interface{})["penalty_owed"].(float64)
	}
	if owed() <= 0 {
		t.Fatalf("a long-late installment must owe a penalty")
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/waive-penalty", map[string]interface{}{"amount": 1000, "reason": reasonText}); code != http.StatusForbidden {
		t.Errorf("hr waiving: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/waive-penalty", map[string]interface{}{"amount": 999999999, "reason": reasonText}); code != http.StatusBadRequest {
		t.Errorf("waiving more than is owed: want 400 got %d", code)
	}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/waive-penalty", map[string]interface{}{"amount": int64(owed()), "reason": reasonText}); code != http.StatusOK {
		t.Fatalf("waive: %d %v", code, out)
	}
	if owed() != 0 {
		t.Errorf("penalty still owed after waiving all of it: %v", owed())
	}

	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/write-off", map[string]interface{}{"reason": reasonText}); code != http.StatusForbidden {
		t.Errorf("hr write-off: want 403 got %d", code)
	}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/write-off", map[string]interface{}{"reason": reasonText}); code != http.StatusOK {
		t.Fatalf("write-off: %d %v", code, out)
	}
	if got := ledgerSum(e, id, "writeoff", "principal"); got != 1200000 {
		t.Errorf("written off = %d want 1200000", got)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "closed" {
		t.Errorf("status = %q", status)
	}
}

func TestLoanPaymentQuote(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	code, q := e.call(hr, "GET", "/api/admin/loans/"+id+"/payment-quote", nil)
	if code != http.StatusOK {
		t.Fatalf("quote: %d %v", code, q)
	}
	// Twelve 2025 rows are due: interest 1,440,000 less 240,000 paid; principal 12,000,000 less 2,000,000 paid.
	if q["owed_interest"].(float64) != 1200000 || q["owed_principal"].(float64) != 10000000 || q["owed_total"].(float64) != 11200000 {
		t.Errorf("owed = %v", q)
	}
	if code, _ := e.call(employee, "GET", "/api/admin/loans/"+id+"/payment-quote", nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	setupInputs(t, e)
	future := newLoan(t, e, 1200000, 4)
	_, fq := e.call(hr, "GET", "/api/admin/loans/"+future+"/payment-quote", nil)
	next := fq["next_installment"].(map[string]interface{})
	if fq["owed_total"].(float64) != 0 || next["amount"].(float64) != 300000 || next["due"] != "2031-11-01" {
		t.Errorf("future loan quote = %v", fq)
	}
}

func TestLoanPayAheadReducesPayroll(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4) // 300,000 a month starting Nov 2031
	pay := func(amount int64, key string) int {
		code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": amount, "idempotency_key": key})
		return code
	}
	if code := pay(300000, "a1"); code != http.StatusOK {
		t.Fatalf("paying the next installment early: got %d", code)
	}
	if got := ledgerSum(e, id, "payment", "principal"); got != 300000 {
		t.Errorf("principal paid = %d want 300000", got)
	}
	if st := installmentStatuses(e, id); st["deducted"] != 1 {
		t.Errorf("a fully paid-ahead installment is marked deducted: %v", st)
	}
	if code := pay(900001, "a2"); code != http.StatusBadRequest {
		t.Errorf("more than the whole remaining loan: want 400 got %d", code)
	}
	_, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/sync-inputs", nil)
	if out["synced_count"].(float64) != 0 {
		t.Errorf("payroll must not deduct what was paid ahead: %v", out)
	}
	_, q := e.call(hr, "GET", "/api/admin/loans/"+id+"/payment-quote?amount=400000", nil)
	alloc := q["allocation"].(map[string]interface{})
	if alloc["principal"].(float64) != 400000 || alloc["ahead"].(float64) != 400000 || alloc["excess"].(float64) != 0 {
		t.Errorf("allocation = %v", alloc)
	}
}

func TestLoanPaymentQuoteNamesTheInstallments(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4) // 300,000 a month
	_, q := e.call(hr, "GET", "/api/admin/loans/"+id+"/payment-quote?amount=450000", nil)
	list := q["allocation"].(map[string]interface{})["installments"].([]interface{})
	if len(list) != 2 {
		t.Fatalf("installments = %v", list)
	}
	first, second := list[0].(map[string]interface{}), list[1].(map[string]interface{})
	if first["seq"].(float64) != 1 || first["settled"] != true || first["due"] != "2031-11-01" {
		t.Errorf("first = %v", first)
	}
	if second["seq"].(float64) != 2 || second["settled"] != false || second["paid_now"].(float64) != 150000 {
		t.Errorf("second = %v", second)
	}
}

func TestLoanEarlyRepaymentRecalculatesScheduleWhenPolicySaysSo(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0, "max_tenor_months": 12, "early_repayment": "RECALCULATE"})
	count := func(id, status string) (n int, principal int64) {
		e.db.QueryRow(`SELECT COUNT(*), COALESCE(MIN(principal_amount), 0) FROM loan_installments WHERE loan_id = $1 AND status = $2`, id, status).Scan(&n, &principal)
		return
	}
	pay := func(id string, mode string) (int, map[string]interface{}) {
		return e.call(hr, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": 3000000, "idempotency_key": "r-" + mode + id, "mode": mode})
	}
	_, out := e.createLoan(loanBody(pid, 9000000, 9))
	id := out["id"].(string)
	_, q := e.call(hr, "GET", "/api/admin/loans/"+id+"/payment-quote?amount=3000000&mode=SHORTEN_TENOR", nil)
	rc := q["allocation"].(map[string]interface{})["recalc"].(map[string]interface{})
	if q["policy"] != "RECALCULATE" || rc["new_count"].(float64) != 6 || rc["old_count"].(float64) != 9 {
		t.Errorf("quote = %v", q)
	}
	if code, out := pay(id, "SHORTEN_TENOR"); code != http.StatusOK {
		t.Fatalf("pay: %d %v", code, out)
	}
	if n, p := count(id, "scheduled"); n != 6 || p != 1000000 {
		t.Errorf("shorten tenor: %d scheduled rows of %d, want 6 of 1,000,000", n, p)
	}
	if n, _ := count(id, "cancelled"); n != 9 {
		t.Errorf("replaced rows must stay as cancelled history, got %d", n)
	}
	if got := ledgerSum(e, id, "prepayment", "principal"); got != 3000000 {
		t.Errorf("prepaid principal = %d want 3000000", got)
	}
	_, d := e.call(hr, "GET", "/api/admin/loans/"+id, nil)
	sum := d["summary"].(map[string]interface{})
	if sum["outstanding_principal"].(float64) != 6000000 || sum["prepaid_principal"].(float64) != 3000000 {
		t.Errorf("summary after the prepayment = %v", sum)
	}

	_, out2 := e.createLoan(loanBody(pid, 9000000, 9))
	id2 := out2["id"].(string)
	if code, out := pay(id2, "REDUCE_INSTALLMENT"); code != http.StatusOK {
		t.Fatalf("pay reduce: %d %v", code, out)
	}
	if n, p := count(id2, "scheduled"); n != 9 || p != 666666 {
		t.Errorf("reduce installment: %d rows with min principal %d, want 9 of 666,666", n, p)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id2+"/payments", map[string]interface{}{"amount": 1000, "idempotency_key": "bad", "mode": "NOPE"}); code != http.StatusBadRequest {
		t.Errorf("unknown mode: want 400 got %d", code)
	}
}
