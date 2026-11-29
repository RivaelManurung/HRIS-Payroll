package tests

import (
	"net/http"
	"testing"
)

func payrollItemFor(e *env, ext string) (gross, ded, net int64) {
	e.db.QueryRow(`SELECT pi.gross_income, pi.loan_deduction, pi.net_income FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = $2`, inputPeriod, ext).Scan(&gross, &ded, &net)
	return
}

func TestLoanDeductionCappedAndShortfallStaysOwed(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0, "max_tenor_months": 3})
	code, out := e.createLoan(loanBody(pid, 30000000, 3)) // 10,000,000 a month
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	lockPeriodWithLoans(t, e)

	gross, ded, net := payrollItemFor(e, "I-001")
	if ded <= 0 || ded >= 10000000 {
		t.Fatalf("deduction %d should be cut below the 10,000,000 installment", ded)
	}
	if ded > gross/2 {
		t.Errorf("deduction %d exceeds 50%% of gross %d", ded, gross)
	}
	if net < 0 {
		t.Errorf("net pay went negative: %d", net)
	}
	if paid := ledgerSum(e, id, "payment", "principal"); paid != ded {
		t.Errorf("ledger paid %d != deducted %d", paid, ded)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loan_installments WHERE loan_id = $1 AND seq = 1`, id).Scan(&status)
	if status != "scheduled" {
		t.Errorf("a part-paid installment must stay scheduled, got %q", status)
	}
}

func TestLoanPenaltyIsCollectedThroughPayroll(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0, "method": "NONE", "rate_bps": 0,
		"penalty_enabled": true, "penalty_kind": "RATE_PER_DAY", "penalty_value": 10, "penalty_grace_days": 0})
	_, out := e.createLoan(loanBody(pid, 1200000, 4)) // 300,000 a month
	id := out["id"].(string)
	// Installments fall due on 1 Oct, 1 Nov, 1 Dec, 1 Jan 2031/32.
	e.db.Exec(`UPDATE loan_installments SET due_month = ('2031-09-01'::date + seq * interval '1 month')::date WHERE loan_id = $1`, id)

	lockPeriodWithLoans(t, e)

	// 1 Oct is 60 days before 30 Nov: 300,000 * 0.10% * 60 = 18,000. 1 Nov is 29 days: 8,700.
	if got := ledgerSum(e, id, "payment", "penalty"); got != 26700 {
		t.Errorf("penalty collected = %d want 26700", got)
	}
	if got := ledgerSum(e, id, "payment", "principal"); got != 600000 {
		t.Errorf("principal collected = %d want 600000", got)
	}
}

func TestLoanResyncUpdatesAmountWithoutDuplicates(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	path := "/api/admin/payroll/periods/" + inputPeriod + "/sync-inputs"
	e.call(hr, "POST", path, nil)
	e.db.Exec(`UPDATE loan_installments SET due_month = '2031-11-01' WHERE loan_id = $1 AND seq = 2`, id) // a second installment is now due
	_, out := e.call(hr, "POST", path, nil)
	if out["synced_count"].(float64) != 1 {
		t.Errorf("an amount change must be picked up once: %v", out)
	}
	var n int
	var amount int64
	e.db.QueryRow(`SELECT COUNT(*), MAX(amount) FROM variable_inputs WHERE source = 'loan' AND source_ref_id LIKE $1`, id+":%").Scan(&n, &amount)
	if n != 1 || amount != 600000 {
		t.Errorf("inputs = %d amount = %d want 1 / 600000", n, amount)
	}
}
