package tests

import (
	"net/http"
	"strings"
	"testing"
)

const creditPeriod = "00000000-0000-0000-0000-0000000000b3"

func creditCount(e *env, status string) (n int, sum int64) {
	e.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount), 0) FROM employee_payroll_credits WHERE employee_external_id = 'I-001' AND status = $1`, status).Scan(&n, &sum)
	return
}

func auditCount(e *env, action string) (n int) {
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND entity_id = $2`, action, inputPeriod).Scan(&n)
	return
}

// staleDeductionPeriod leaves period inputPeriod approved with a payroll deduction of 300.000 for a loan that was paid
// ahead after the calculation, so locking finds a deduction no loan can absorb. Returns the loan id.
func staleDeductionPeriod(t *testing.T, e *env, policy string) string {
	t.Helper()
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM company_settings`)
	if policy != "" {
		setStoredSetting(e, "loan.unapplied_deduction_policy", `"`+policy+`"`)
	}
	purgeExec(e, `DELETE FROM audit_logs WHERE entity_id = $1 AND action LIKE 'LOAN_%'`, inputPeriod)
	id := newLoan(t, e, 1200000, 4)
	syncAndCalculate(t, e)
	if code, out := payLoan(e, finance, id, 300000, "ahead-1"); code != http.StatusOK {
		t.Fatalf("payment: %d %v", code, out)
	}
	// Clearing the stamp reproduces a period approved before the stale-calculation gate existed.
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved', inputs_changed_at = NULL WHERE id = $1`, inputPeriod)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM company_settings`)
		purgeExec(e, `DELETE FROM employee_payroll_credits WHERE employee_external_id = 'I-001'`)
	})
	return id
}

func principalPaid(e *env, loanID string) (n int64) {
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND kind = 'payment' AND component = 'principal'`, loanID).Scan(&n)
	return
}

func TestRejectLockRefusesAnUnappliedDeduction(t *testing.T) {
	e := newEnv(t)
	id := staleDeductionPeriod(t, e, "")
	lock := "/api/admin/payroll/periods/" + inputPeriod + "/lock"

	code, out := e.call(hr, "POST", lock, nil)
	if code != http.StatusConflict {
		t.Fatalf("want 409 got %d %v", code, out)
	}
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "I-001") || !strings.Contains(msg, "300.000") || !strings.Contains(strings.ToLower(msg), "hitung ulang") {
		t.Errorf("the refusal must name the employee, the amount and the way out: %q", msg)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM payroll_periods WHERE id = $1`, inputPeriod).Scan(&status)
	if status != "approved" || principalPaid(e, id) != 300000 {
		t.Errorf("a refused lock changed something: status %s, paid %d", status, principalPaid(e, id))
	}
	if n, _ := creditCount(e, "open"); n != 0 {
		t.Errorf("reject_lock must create no credit, got %d", n)
	}
	if auditCount(e, "LOAN_DEDUCTION_UNAPPLIED_REJECTED") != 1 {
		t.Error("the refusal must be audited")
	}

	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", map[string]interface{}{"reason": "Hitung ulang setelah pembayaran pinjaman"}); code != http.StatusOK {
		t.Fatalf("recalculate: %d %v", code, out)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
	if code, out := e.call(hr, "POST", lock, nil); code != http.StatusOK {
		t.Errorf("after recalculating the lock must pass: %d %v", code, out)
	}
}

func TestCarryForwardKeepsTheExcessAsACredit(t *testing.T) {
	e := newEnv(t)
	id := staleDeductionPeriod(t, e, "carry_forward")
	lock := "/api/admin/payroll/periods/" + inputPeriod + "/lock"
	if code, out := e.call(hr, "POST", lock, nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
	if n, sum := creditCount(e, "open"); n != 1 || sum != 300000 {
		t.Fatalf("credit rows %d sum %d, want one of 300000", n, sum)
	}
	if principalPaid(e, id) != 300000 {
		t.Errorf("the excess must not be booked against the loan: paid %d", principalPaid(e, id))
	}
	if auditCount(e, "LOAN_DEDUCTION_CARRIED_FORWARD") != 1 {
		t.Error("carrying forward must be audited")
	}

	// The backstop behind the lock's own ON CONFLICT: a period can carry one credit per employee, however often it is settled.
	if _, err := e.db.Exec(`INSERT INTO employee_payroll_credits (company_id, employee_external_id, amount, source_period_id) VALUES ($1, 'I-001', 5, $2)`, companyID, inputPeriod); err == nil {
		t.Error("a second credit for the same period and employee must be refused")
	}
	if n, sum := creditCount(e, "open"); n != 1 || sum != 300000 {
		t.Errorf("credit rows %d sum %d", n, sum)
	}
}

func TestCarriedCreditIsSpentOnTheNextPeriod(t *testing.T) {
	e := newEnv(t)
	id := staleDeductionPeriod(t, e, "carry_forward")
	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
	purgeRuns(e, creditPeriod)
	e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, creditPeriod)
	e.db.Exec(`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status)
		VALUES ($1, $2, 'Payroll Kredit', 2032, 1, '2032-01-01', '2032-01-31', 'draft')`, creditPeriod, companyID)
	t.Cleanup(func() {
		purgeExec(e, `DELETE FROM employee_payroll_credits WHERE employee_external_id = 'I-001'`)
		purgeRuns(e, creditPeriod)
		purgeExec(e, `DELETE FROM variable_inputs WHERE period_id = $1`, creditPeriod)
		purgeExec(e, `DELETE FROM payroll_periods WHERE id = $1`, creditPeriod)
	})
	path := "/api/admin/payroll/periods/" + creditPeriod
	e.call(hr, "POST", path+"/sync-inputs", nil)
	item := func() (deduction, applied, refunded int64) {
		var a, r *int64
		e.db.QueryRow(`SELECT pi.loan_deduction, (pi.result_snapshot->>'loan_credit_applied')::bigint, (pi.result_snapshot->>'loan_credit_refunded')::bigint
			FROM payroll_items pi JOIN payroll_runs pr ON pr.id = pi.run_id JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, creditPeriod).Scan(&deduction, &a, &r)
		if a != nil {
			applied = *a
		}
		if r != nil {
			refunded = *r
		}
		return
	}
	for i := 0; i < 2; i++ {
		if code, out := e.call(hr, "POST", path+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("calculate #%d: %d %v", i+1, code, out)
		}
	}
	// Three installments are due by January and one was paid, so 600.000 is owed; the credit covers half of it.
	if d, a, r := item(); d != 300000 || a != 300000 || r != 0 {
		t.Errorf("deduction %d, credit applied %d, refunded %d; want 300000, 300000, 0", d, a, r)
	}
	if n, _ := creditCount(e, "open"); n != 1 {
		t.Errorf("recalculating must not touch the credit: %d open", n)
	}

	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, creditPeriod)
	if code, out := e.call(hr, "POST", path+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
	var status, appliedTo string
	e.db.QueryRow(`SELECT status, COALESCE(applied_period_id::text, '') FROM employee_payroll_credits WHERE employee_external_id = 'I-001'`).Scan(&status, &appliedTo)
	if status != "applied" || appliedTo != creditPeriod {
		t.Errorf("credit status %q applied to %q", status, appliedTo)
	}
	// 300.000 paid ahead, 300.000 from payroll, 300.000 from the credit.
	if got := principalPaid(e, id); got != 900000 {
		t.Errorf("principal paid = %d want 900000", got)
	}
}

func TestCreditRowsAreAppendOnly(t *testing.T) {
	e := newEnv(t)
	staleDeductionPeriod(t, e, "carry_forward")
	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
	if _, err := e.db.Exec(`DELETE FROM employee_payroll_credits WHERE employee_external_id = 'I-001'`); err == nil {
		t.Error("a credit must not be deletable")
	}
	if _, err := e.db.Exec(`UPDATE employee_payroll_credits SET amount = 1 WHERE employee_external_id = 'I-001'`); err == nil {
		t.Error("a credit amount must not change")
	}
	if _, err := e.db.Exec(`UPDATE employee_payroll_credits SET status = 'void' WHERE employee_external_id = 'I-001'`); err != nil {
		t.Errorf("open to void is the one allowed move: %v", err)
	}
	if _, err := e.db.Exec(`UPDATE employee_payroll_credits SET status = 'open' WHERE employee_external_id = 'I-001'`); err == nil {
		t.Error("a settled credit must not reopen")
	}
}
