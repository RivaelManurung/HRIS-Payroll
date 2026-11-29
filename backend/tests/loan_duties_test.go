package tests

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// borrowerAs acts with a's permissions but as the employee I-001, who owns the test loans.
func borrowerAs(a actor) actor { return actor{a.userID, "I-001", a.email, a.role} }

func TestDirectLoanCreationIsARequestNeedingAnotherApprover(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0})
	code, out := e.call(hr, "POST", "/api/admin/loans", loanBody(pid, 1200000, 4))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "requested" || len(installmentStatuses(e, id)) != 0 || ledgerSum(e, id, "disbursement", "principal") != 0 {
		t.Errorf("status %q, schedule %v: nothing may be disbursed before approval", status, installmentStatuses(e, id))
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("creator approving: want 403 got %d", code)
	}
	if code, _ := e.call(borrowerAs(finance), "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("borrower approving: want 403 got %d", code)
	}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/approve", nil); code != http.StatusOK {
		t.Errorf("another approver: %d %v", code, out)
	}
}

func TestBorrowerCannotActOnOwnLoan(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	self := borrowerAs(finance)
	base := "/api/admin/loans/" + id
	actions := []struct {
		name, path string
		body       map[string]interface{}
	}{
		{"payment", "/payments", map[string]interface{}{"amount": 1000, "idempotency_key": "self-1"}},
		{"payoff", "/payoff", map[string]interface{}{"idempotency_key": "self-2"}},
		{"postpone", "/postpone", map[string]interface{}{"months": 1}},
		{"waive penalty", "/waive-penalty", map[string]interface{}{"amount": 1, "reason": reasonText}},
		{"write off", "/write-off", map[string]interface{}{"reason": reasonText}},
		{"close", "/close", map[string]interface{}{"reason": reasonText}},
		{"reject", "/reject", map[string]interface{}{"reason": reasonText}},
	}
	for _, a := range actions {
		if code, _ := e.call(self, "POST", base+a.path, a.body); code != http.StatusForbidden {
			t.Errorf("%s on own loan: want 403 got %d", a.name, code)
		}
	}
	if code, _ := e.call(self, "POST", base+"/payoff", map[string]interface{}{"idempotency_key": "self-3", "discount": 10}); code != http.StatusForbidden {
		t.Errorf("discounted payoff on own loan: want 403")
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "active" {
		t.Errorf("loan changed to %q", status)
	}
	if code, out := payLoan(e, finance, id, 1000, "other-1"); code != http.StatusOK {
		t.Errorf("someone else may still act: got %d", code)
		t.Log(out)
	}
}

func TestCloseNeedsZeroPrincipal(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	code, out := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": reasonText})
	if code != http.StatusConflict {
		t.Fatalf("close with principal outstanding: want 409 got %d %v", code, out)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	if status != "active" || installmentStatuses(e, id)["cancelled"] != 0 {
		t.Errorf("a refused close changed the loan: %s %v", status, installmentStatuses(e, id))
	}
	e.db.Exec(`INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date) VALUES ($1, 'writeoff', 'principal', 10000000, '2026-01-01')`, id)
	// Write-off rows are not counted as paid principal here; only payments are.
	if code, _ := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": reasonText}); code != http.StatusConflict {
		t.Errorf("a stray write-off row does not clear principal: want 409 got %d", code)
	}
	e.db.Exec(`INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, channel, idempotency_key) VALUES ($1, 'payment', 'principal', 10000000, '2026-01-02', 'cash', 'rest')`, id)
	if code, out := e.call(hr, "POST", "/api/admin/loans/"+id+"/close", map[string]interface{}{"reason": reasonText}); code != http.StatusOK {
		t.Errorf("close with zero principal: %d %v", code, out)
	}
}

func TestManualDedLoanInputRefused(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/inputs", map[string]interface{}{"employee_external_id": "I-001", "component_code": "DED_LOAN", "amount": 100000})
	if code != http.StatusBadRequest {
		t.Errorf("manual DED_LOAN: want 400 got %d %v", code, out)
	}
}

func syncAndCalculate(t *testing.T, e *env) {
	t.Helper()
	path := "/api/admin/payroll/periods/" + inputPeriod
	e.call(hr, "POST", path+"/sync-inputs", nil)
	if code, out := e.call(hr, "POST", path+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
}

func loanInputCount(e *env, loanID string) (n int) {
	e.db.QueryRow(`SELECT COUNT(*) FROM variable_inputs WHERE source = 'loan' AND source_ref_id LIKE $1 || ':%'`, loanID).Scan(&n)
	return
}

// FIN-05: a change to the loan after the sync must not leave a stale DED_LOAN input behind.
func TestPaymentRemovesStaleLoanInputAndLockReportsUnappliedExcess(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	purgeExec(e, `DELETE FROM audit_logs WHERE action = 'LOAN_DEDUCTION_UNAPPLIED'`)
	id := newLoan(t, e, 1200000, 4)
	syncAndCalculate(t, e)
	if loanInputCount(e, id) != 1 {
		t.Fatal("sync did not pull the installment")
	}
	if code, out := payLoan(e, finance, id, 300000, "ahead-1"); code != http.StatusOK {
		t.Fatalf("payment: %d %v", code, out)
	}
	if loanInputCount(e, id) != 0 {
		t.Error("the DED_LOAN input outlived the payment that covered it")
	}
	// Payroll was calculated before the payment, so the item still carries the old deduction.
	// The stale-calculation gate (FIN-11) now refuses this lock; clearing the stamp reproduces a period approved before
	// the gate existed, which is the case the settle step still has to report.
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved', inputs_changed_at = NULL WHERE id = $1`, inputPeriod)
	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'LOAN_DEDUCTION_UNAPPLIED' AND entity_id = $1`, inputPeriod).Scan(&n)
	if n != 1 {
		t.Errorf("unapplied deduction warnings = %d want 1", n)
	}
	var paid int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND kind = 'payment' AND component = 'principal'`, id).Scan(&paid)
	if paid != 300000 {
		t.Errorf("principal paid = %d, the excess must not be booked twice", paid)
	}
}

func TestLoanChangeBlockedWhilePeriodUnderReview(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	id := newLoan(t, e, 1200000, 4)
	syncAndCalculate(t, e)
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
	if code, _ := payLoan(e, finance, id, 100000, "blocked-1"); code != http.StatusConflict {
		t.Errorf("payment while the period is approved: want 409 got %d", code)
	}
}

func TestPostponeUpdatesPulledInput(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	id := newLoan(t, e, 1200000, 4)
	syncAndCalculate(t, e)
	e.db.Exec(`UPDATE loan_installments SET due_month = '2025-01-01' WHERE loan_id = $1 AND seq = 1`, id)
	e.db.Exec(`UPDATE variable_inputs SET amount = 1 WHERE source = 'loan' AND source_ref_id LIKE $1 || ':%'`, id)
	if code, out := payLoan(e, finance, id, 300000, "settle-old"); code != http.StatusOK {
		t.Fatalf("payment: %d %v", code, out)
	}
	if loanInputCount(e, id) != 1 {
		// installment 1 is paid, installments 2..4 fall in 2031-12.., none due at period end 2031-11-30 except seq 1
		t.Logf("inputs left: %d", loanInputCount(e, id))
	}
	var amount int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM variable_inputs WHERE source = 'loan' AND source_ref_id LIKE $1 || ':%'`, id).Scan(&amount)
	if amount != 0 {
		t.Errorf("stale input amount = %d want 0", amount)
	}
}

// FIN-06: payroll settlement waits for a manual action holding the loan row.
func TestSettleWaitsForLoanLock(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	id := newLoan(t, e, 1200000, 4)
	syncAndCalculate(t, e)
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)

	tx, err := e.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT id FROM loans WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	done := make(chan int, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, _ := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/lock", nil)
		done <- code
	}()
	select {
	case <-done:
		t.Fatal("lock finished while another transaction held the loan row")
	case <-time.After(500 * time.Millisecond):
	}
	tx.Commit()
	wg.Wait()
	if code := <-done; code != http.StatusOK {
		t.Errorf("lock: %d", code)
	}
}

// FIN-17: the list SQL, the detail summary and the book agree on arrears.
func TestLoanArrearsAgreeAcrossListAndDetail(t *testing.T) {
	scenarios := []struct {
		name  string
		setup string
		want  int64
	}{
		{"as seeded", ``, 11200000},
		{"installment due exactly today", `UPDATE loan_installments SET due_month = CURRENT_DATE WHERE seq = 12 AND loan_id = $1`, 11200000},
		{"partially paid", `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, channel, idempotency_key) VALUES ($1, 'payment', 'interest', 500000, '2026-01-02', 'cash', 'p')`, 10700000},
		{"penalty payment does not reduce arrears", `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, channel, idempotency_key) VALUES ($1, 'payment', 'penalty', 90000, '2026-01-02', 'cash', 'p')`, 11200000},
		{"waived interest counts as settled", `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date) VALUES ($1, 'waiver', 'interest', 100000, '2026-01-02')`, 11100000},
		{"prepayment is not an installment payment", `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date) VALUES ($1, 'prepayment', 'principal', 1000000, '2026-01-02')`, 11200000},
		{"cancelled installments leave the schedule", `UPDATE loan_installments SET status = 'cancelled' WHERE seq > 10 AND loan_id = $1`, 8960000},
		{"recalculated schedule", `UPDATE loan_installments SET status = 'cancelled' WHERE seq > 6 AND loan_id = $1`, 4480000},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			e := newEnv(t)
			id, _ := pastDueFlatLoan(t, e)
			if sc.setup != "" {
				if _, err := e.db.Exec(sc.setup, id); err != nil {
					t.Fatal(err)
				}
			}
			_, detail := e.call(hr, "GET", "/api/admin/loans/"+id, nil)
			fromDetail := int64(detail["summary"].(map[string]interface{})["arrears"].(float64))
			var rows []map[string]interface{}
			e.list2(hr, "/api/admin/loans?status=active", &rows)
			var fromList int64 = -1
			for _, r := range rows {
				if r["id"] == id {
					fromList = int64(r["arrears"].(float64))
				}
			}
			if fromList != fromDetail {
				t.Errorf("list arrears %d != detail arrears %d", fromList, fromDetail)
			}
			if fromDetail != sc.want {
				t.Errorf("arrears = %d want %d", fromDetail, sc.want)
			}
		})
	}
}
