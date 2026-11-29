package tests

import (
	"net/http"
	"testing"
)

func lockPeriodWithLoans(t *testing.T, e *env) {
	t.Helper()
	path := "/api/admin/payroll/periods/" + inputPeriod
	e.call(hr, "POST", path+"/sync-inputs", nil)
	if code, out := e.call(hr, "POST", path+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, inputPeriod)
	if code, out := e.call(hr, "POST", path+"/lock", nil); code != http.StatusOK {
		t.Fatalf("lock: %d %v", code, out)
	}
}

func TestSettleWritesLedgerPaymentsAndAggregatesCatchUp(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid := newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0})
	body := loanBody(pid, 12000000, 12)
	body["start_month"] = "2031-10-01" // October is already due when November payroll runs
	code, out := e.createLoan(body)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)

	lockPeriodWithLoans(t, e)

	if got := ledgerSum(e, id, "payment", "principal"); got != 2000000 {
		t.Errorf("principal paid = %d want 2000000", got)
	}
	if got := ledgerSum(e, id, "payment", "interest"); got != 240000 {
		t.Errorf("interest paid = %d want 240000", got)
	}
	var rowsN int
	e.db.QueryRow(`SELECT COUNT(*) FROM loan_ledger WHERE loan_id = $1 AND kind = 'payment'`, id).Scan(&rowsN)
	if rowsN != 2 {
		t.Errorf("payment rows = %d want 2 (one per component)", rowsN)
	}

	// Re-running the backfill shares the same unique key and must add nothing.
	e.db.Exec(`SELECT loan_backfill_ledger()`)
	e.db.QueryRow(`SELECT COUNT(*) FROM loan_ledger WHERE loan_id = $1 AND kind = 'payment'`, id).Scan(&rowsN)
	if rowsN != 2 {
		t.Errorf("payment rows after repeat = %d want 2", rowsN)
	}
}

func TestLedgerSumsMatchDeductedInstallments(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	lockPeriodWithLoans(t, e)
	var deducted int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_installments WHERE loan_id = $1 AND status = 'deducted'`, id).Scan(&deducted)
	paid := ledgerSum(e, id, "payment", "principal") + ledgerSum(e, id, "payment", "interest")
	if deducted == 0 || paid != deducted {
		t.Errorf("ledger payments %d != deducted installments %d", paid, deducted)
	}
}
