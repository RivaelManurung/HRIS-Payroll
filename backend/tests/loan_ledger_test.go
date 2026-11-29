package tests

import "testing"

// purgeLoans removes a test employee's loans. The ledger is append-only, so the
// rows are cleared with triggers off inside one transaction.
func purgeLoans(t *testing.T, e *env, ext string) {
	t.Helper()
	tx, err := e.db.Begin()
	if err != nil {
		t.Fatalf("purge begin: %v", err)
	}
	defer tx.Rollback()
	for _, q := range []string{
		`SET LOCAL session_replication_role = replica`,
		`DELETE FROM employee_payroll_credits WHERE employee_external_id = '` + ext + `'`,
		`DELETE FROM loan_ledger WHERE loan_id IN (SELECT id FROM loans WHERE employee_external_id = '` + ext + `')`,
		`DELETE FROM loan_installments WHERE loan_id IN (SELECT id FROM loans WHERE employee_external_id = '` + ext + `')`,
		`DELETE FROM loans WHERE employee_external_id = '` + ext + `'`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("purge: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("purge commit: %v", err)
	}
}

func ledgerSum(e *env, loanID, kind, component string) int64 {
	var n int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND kind = $2 AND component = $3`, loanID, kind, component).Scan(&n)
	return n
}

func TestLoanLedgerAppendOnly(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	if _, err := e.db.Exec(`INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date) VALUES ($1, 'disbursement', 'principal', 1200000, '2031-11-01')`, id); err != nil {
		t.Fatalf("seed ledger row: %v", err)
	}
	if _, err := e.db.Exec(`UPDATE loan_ledger SET amount = 1 WHERE loan_id = $1`, id); err == nil {
		t.Error("UPDATE on loan_ledger succeeded")
	}
	if _, err := e.db.Exec(`DELETE FROM loan_ledger WHERE loan_id = $1`, id); err == nil {
		t.Error("DELETE on loan_ledger succeeded")
	}
	if _, err := e.db.Exec(`TRUNCATE loan_ledger`); err == nil {
		t.Error("TRUNCATE on loan_ledger succeeded")
	}
}

func TestLoanLedgerPaymentUnique(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	ins := `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, payroll_period_id)
	        VALUES ($1, 'payment', 'principal', 300000, '2031-11-30', $2)`
	if _, err := e.db.Exec(ins, id, inputPeriod); err != nil {
		t.Fatalf("first payment: %v", err)
	}
	if _, err := e.db.Exec(ins, id, inputPeriod); err == nil {
		t.Error("second payment for the same loan, period and component was accepted")
	}
}

func TestLoanInstallmentAmountInvariant(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	_, err := e.db.Exec(`INSERT INTO loan_installments (id, loan_id, seq, due_month, amount, principal_amount, interest_amount)
		VALUES (uuid_generate_v4(), $1, 99, '2032-01-01', 1000, 900, 50)`, id)
	if err == nil {
		t.Error("installment whose parts do not add up to amount was accepted")
	}
}

func TestLoanBackfillMatchesInstallments(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	paid := newLoan(t, e, 1200000, 4)
	closed := newLoan(t, e, 600000, 3)
	e.db.Exec(`UPDATE loan_installments SET status = 'deducted', payroll_period_id = $2, deducted_at = '2031-11-30 10:00+07'
		WHERE loan_id = $1 AND seq = 1`, paid, inputPeriod)
	e.db.Exec(`UPDATE loan_installments SET status = 'cancelled' WHERE loan_id = $1`, closed)
	e.db.Exec(`UPDATE loans SET status = 'closed' WHERE id = $1`, closed)

	for i := 0; i < 2; i++ { // second run must change nothing
		if _, err := e.db.Exec(`SELECT loan_backfill_ledger()`); err != nil {
			t.Fatalf("backfill: %v", err)
		}
	}
	if got := ledgerSum(e, paid, "disbursement", "principal"); got != 1200000 {
		t.Errorf("disbursement = %d want 1200000", got)
	}
	if got := ledgerSum(e, paid, "payment", "principal"); got != 300000 {
		t.Errorf("payments = %d want 300000", got)
	}
	if got := ledgerSum(e, closed, "payment", "principal"); got != 0 {
		t.Errorf("closed loan payments = %d want 0", got)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM loan_ledger WHERE loan_id = $1 AND kind = 'disbursement'`, closed).Scan(&n)
	if n != 1 {
		t.Errorf("closed loan disbursement rows = %d want 1", n)
	}
}

func TestLoanBackfillCountsDeductedWithoutPeriod(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := newLoan(t, e, 1200000, 4)
	e.db.Exec(`UPDATE loan_installments SET status = 'deducted' WHERE loan_id = $1 AND seq = 1`, id)
	for i := 0; i < 2; i++ {
		if _, err := e.db.Exec(`SELECT loan_backfill_ledger()`); err != nil {
			t.Fatalf("backfill: %v", err)
		}
	}
	if got := ledgerSum(e, id, "payment", "principal"); got != 300000 {
		t.Errorf("legacy payment = %d want 300000", got)
	}
}

// resetUjiProducts removes test loan products together with the loans that use them.
func resetUjiProducts(t *testing.T, e *env) {
	t.Helper()
	tx, err := e.db.Begin()
	if err != nil {
		t.Fatalf("reset begin: %v", err)
	}
	defer tx.Rollback()
	const ids = `SELECT l.id FROM loans l JOIN loan_products p ON p.id = l.product_id WHERE p.name LIKE 'Uji%'`
	for _, q := range []string{
		`SET LOCAL session_replication_role = replica`,
		`DELETE FROM loan_ledger WHERE loan_id IN (` + ids + `)`,
		`DELETE FROM loan_installments WHERE loan_id IN (` + ids + `)`,
		`DELETE FROM variable_inputs WHERE source = 'loan'`,
		`DELETE FROM loans WHERE id IN (` + ids + `)`,
		`DELETE FROM loan_products WHERE name LIKE 'Uji%'`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("reset: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("reset commit: %v", err)
	}
}
