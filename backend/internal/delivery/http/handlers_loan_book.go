package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"sistem-payroll/backend/internal/domain/loan"
)

type dbQuerier interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
	QueryRow(query string, args ...interface{}) *sql.Row
}

// loanBook is one loan read in full: its schedule and everything the ledger says was paid.
type loanBook struct {
	ID, EmployeeID, Status string
	Principal              int64
	Rows                   []loan.Row
	PaidPrincipal          int64
	PaidInterest           int64
	PaidPenalty            int64
	Prepaid                int64 // principal paid ahead against a recalculated schedule
	WaivedPenalty          int64
	Payments               []loan.Payment
	Rule                   loan.PenaltyRule
	MaxPostpone            int
	PostponedMonths        int
	DiscountMaxPct         int
	EarlyPolicy            string
	Method                 string
	RateBps                int
	Scheduled              []loan.Row // installments not yet settled, still replaceable by a recalculation
}

type loanRules struct {
	PenaltyEnabled       bool   `json:"penalty_enabled"`
	PenaltyKind          string `json:"penalty_kind"`
	PenaltyValue         int64  `json:"penalty_value"`
	PenaltyGraceDays     int    `json:"penalty_grace_days"`
	PenaltyCapPct        int    `json:"penalty_cap_pct"`
	MaxPostponeMonths    *int   `json:"max_postpone_months"`
	PayoffDiscountMaxPct int    `json:"payoff_discount_max_pct"`
	EarlyRepayment       string `json:"early_repayment"`
}

const defaultMaxPostponeMonths = 3

func loadLoanBook(q dbQuerier, loanID string) (loanBook, error) {
	b := loanBook{ID: loanID}
	var snapshot []byte
	if err := q.QueryRow(`SELECT employee_external_id, status, principal, postponed_months, rules_snapshot, method, rate_bps FROM loans WHERE id = $1::uuid`, loanID).
		Scan(&b.EmployeeID, &b.Status, &b.Principal, &b.PostponedMonths, &snapshot, &b.Method, &b.RateBps); err != nil {
		return b, err
	}
	var rules loanRules
	_ = json.Unmarshal(snapshot, &rules)
	b.Rule = loan.PenaltyRule{Enabled: rules.PenaltyEnabled, Kind: rules.PenaltyKind, Value: rules.PenaltyValue, GraceDays: rules.PenaltyGraceDays, CapPct: rules.PenaltyCapPct}
	b.MaxPostpone, b.DiscountMaxPct = defaultMaxPostponeMonths, rules.PayoffDiscountMaxPct
	b.EarlyPolicy = loan.EarlyKeepInterest
	if rules.EarlyRepayment == loan.EarlyRecalculate {
		b.EarlyPolicy = loan.EarlyRecalculate
	}
	if rules.MaxPostponeMonths != nil {
		b.MaxPostpone = *rules.MaxPostponeMonths
	}

	rows, err := q.Query(`SELECT seq, due_month, principal_amount, interest_amount, status FROM loan_installments
		WHERE loan_id = $1::uuid AND status <> 'cancelled' ORDER BY seq`, loanID)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var r loan.Row
		var status string
		if err := rows.Scan(&r.Seq, &r.Due, &r.Principal, &r.Interest, &status); err != nil {
			rows.Close()
			return b, err
		}
		b.Rows = append(b.Rows, r)
		if status == "scheduled" {
			b.Scheduled = append(b.Scheduled, r)
		}
	}
	rows.Close()

	led, err := q.Query(`SELECT kind, component, amount, value_date FROM loan_ledger WHERE loan_id = $1::uuid AND kind IN ('payment', 'waiver', 'prepayment')`, loanID)
	if err != nil {
		return b, err
	}
	defer led.Close()
	for led.Next() {
		var kind, component string
		var amount int64
		var date time.Time
		if err := led.Scan(&kind, &component, &amount, &date); err != nil {
			return b, err
		}
		switch {
		case kind == "prepayment":
			b.Prepaid += amount
		case kind == "waiver" && component == "penalty":
			b.WaivedPenalty += amount
		case kind == "waiver" && component == "interest": // a waived interest counts as settled
			b.PaidInterest += amount
			b.Payments = append(b.Payments, loan.Payment{Date: date, Amount: amount})
		case component == "penalty":
			b.PaidPenalty += amount
		case component == "principal":
			b.PaidPrincipal += amount
			b.Payments = append(b.Payments, loan.Payment{Date: date, Amount: amount})
		case component == "interest":
			b.PaidInterest += amount
			b.Payments = append(b.Payments, loan.Payment{Date: date, Amount: amount})
		}
	}
	return b, led.Err()
}

// OutstandingPrincipal is what the borrower still owes of the principal, prepayments included.
func (b loanBook) OutstandingPrincipal() int64 {
	return max(0, b.Principal-b.PaidPrincipal-b.Prepaid)
}

func (b loanBook) Summary(asOf time.Time) loan.Summary {
	return loan.Summarize(b.Rows, b.PaidPrincipal, b.PaidInterest, asOf)
}

func (b loanBook) Owed(asOf time.Time) (interest, principal int64) {
	return loan.Owed(b.Rows, b.PaidPrincipal, b.PaidInterest, asOf)
}

// Penalty is what late installments owe on asOf, after what has been paid or waived.
func (b loanBook) Penalty(asOf time.Time) int64 {
	accrued := loan.AccruedPenalty(b.Rows, b.Payments, asOf, b.Principal, b.Rule)
	return max(0, accrued-b.PaidPenalty-b.WaivedPenalty)
}

type ledgerEntry struct {
	Kind, Component string
	Amount          int64
	Date            time.Time
	PeriodID        string
	Key, Channel    string
	Note, UserID    string
}

var errLedgerReplayMismatch = errors.New("kunci idempotensi sudah dipakai untuk data yang berbeda")

// writeLedger appends one row. A replay of the same idempotency key or payroll period is accepted
// only when it carries the same amount and date; any other unique violation is returned as an error
// instead of being swallowed, so a caller never believes money was recorded when it was not.
func writeLedger(tx *sql.Tx, loanID string, e ledgerEntry) error {
	if e.Amount <= 0 {
		return nil
	}
	const insert = `INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, payroll_period_id, idempotency_key, channel, note, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, '')::uuid, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, '')::uuid)`
	args := []interface{}{loanID, e.Kind, e.Component, e.Amount, e.Date, e.PeriodID, e.Key, e.Channel, e.Note, e.UserID}

	var target, existing string
	var existingArgs []interface{}
	switch {
	case e.Key != "":
		target = ` ON CONFLICT (loan_id, idempotency_key, kind, component) WHERE idempotency_key IS NOT NULL DO NOTHING`
		existing = `SELECT amount, value_date FROM loan_ledger WHERE loan_id = $1::uuid AND idempotency_key = $2 AND kind = $3 AND component = $4`
		existingArgs = []interface{}{loanID, e.Key, e.Kind, e.Component}
	case e.PeriodID != "" && e.Kind == "payment":
		target = ` ON CONFLICT (loan_id, payroll_period_id, kind, component) WHERE payroll_period_id IS NOT NULL AND kind = 'payment' DO NOTHING`
		existing = `SELECT amount, value_date FROM loan_ledger WHERE loan_id = $1::uuid AND payroll_period_id = $2::uuid AND kind = $3 AND component = $4`
		existingArgs = []interface{}{loanID, e.PeriodID, e.Kind, e.Component}
	}
	res, err := tx.Exec(insert+target, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 || target == "" {
		return nil
	}
	var amount int64
	var date time.Time
	if err := tx.QueryRow(existing, existingArgs...).Scan(&amount, &date); err != nil {
		return err
	}
	if amount != e.Amount || date.Format("2006-01-02") != e.Date.Format("2006-01-02") {
		return errLedgerReplayMismatch
	}
	return nil
}

// refreshInstallments keeps the installment status cache in step with the ledger and closes a loan
// that is fully paid. The ledger stays the source of truth.
func refreshInstallments(tx *sql.Tx, loanID, periodID string) error {
	b, err := loadLoanBook(tx, loanID)
	if err != nil {
		return err
	}
	paid := b.PaidPrincipal + b.PaidInterest
	var cum int64
	for _, r := range b.Rows {
		cum += r.Total()
		if paid < cum {
			break
		}
		if _, err := tx.Exec(`UPDATE loan_installments SET status = 'deducted', payroll_period_id = COALESCE(payroll_period_id, NULLIF($3, '')::uuid),
			deducted_at = COALESCE(deducted_at, CURRENT_TIMESTAMP) WHERE loan_id = $1::uuid AND seq = $2 AND status = 'scheduled'`, loanID, r.Seq, periodID); err != nil {
			return err
		}
	}
	if b.Status == "active" && len(b.Rows) > 0 && paid >= cum && b.PaidPrincipal+b.Prepaid >= b.Principal {
		_, err = tx.Exec(`UPDATE loans SET status = 'paid_off', closed_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, loanID)
	}
	return err
}

// pullLoanInstallments puts what each active loan owes (arrears plus penalty) into the period as one
// DED_LOAN input per loan; the payroll calculation may still cut it to the deduction cap.
func pullLoanInstallments(tx *sql.Tx, periodID, companyID string, periodEnd time.Time) (int, error) {
	type ref struct{ id, employee string }
	var loans []ref
	rows, err := tx.Query(`SELECT id::text, employee_external_id FROM loans WHERE company_id = $1 AND status = 'active' ORDER BY start_month, created_at`, companyID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var l ref
		if err := rows.Scan(&l.id, &l.employee); err != nil {
			rows.Close()
			return 0, err
		}
		loans = append(loans, l)
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM variable_inputs vi WHERE vi.period_id = $1::uuid AND vi.source = 'loan'
		AND NOT EXISTS (SELECT 1 FROM loans l WHERE l.status = 'active' AND l.id::text = split_part(vi.source_ref_id, ':', 1))`, periodID); err != nil {
		return 0, err
	}
	changed := 0
	for _, l := range loans {
		b, err := loadLoanBook(tx, l.id)
		if err != nil {
			return changed, err
		}
		due := b.Summary(periodEnd).Arrears + b.Penalty(periodEnd)
		key := l.id + ":" + periodID
		if due <= 0 {
			if _, err := tx.Exec(`DELETE FROM variable_inputs WHERE source = 'loan' AND source_ref_id = $1`, key); err != nil {
				return changed, err
			}
			continue
		}
		res, err := tx.Exec(`INSERT INTO variable_inputs (id, period_id, employee_external_id, pay_component_id, amount, source, source_ref_id, notes)
			SELECT uuid_generate_v4(), $1::uuid, $2, pc.id, $3, 'loan', $4, 'Cicilan pinjaman'
			FROM pay_components pc WHERE pc.company_id = $5 AND pc.code = 'DED_LOAN'
			ON CONFLICT (source, source_ref_id) WHERE source_ref_id IS NOT NULL
			DO UPDATE SET amount = EXCLUDED.amount WHERE variable_inputs.amount <> EXCLUDED.amount`, periodID, l.employee, due, key, companyID)
		if err != nil {
			return changed, err
		}
		n, _ := res.RowsAffected()
		changed += int(n)
	}
	return changed, nil
}

// settleLoanInstallments runs in the lock transaction. It spreads each employee's final payroll loan
// deduction over their active loans, oldest first, and writes it to the ledger.
func settleLoanInstallments(tx *sql.Tx, periodID string) error {
	var periodEnd time.Time
	var companyID string
	if err := tx.QueryRow(`SELECT end_date, company_id::text FROM payroll_periods WHERE id = $1::uuid`, periodID).Scan(&periodEnd, &companyID); err != nil {
		return err
	}
	type deduction struct {
		employee string
		amount   int64
	}
	var items []deduction
	rows, err := tx.Query(`SELECT es.employee_external_id, pi.loan_deduction FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		WHERE pi.loan_deduction > 0 AND pi.run_id = (SELECT id FROM payroll_runs WHERE period_id = $1::uuid ORDER BY run_at DESC LIMIT 1)`, periodID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d deduction
		if err := rows.Scan(&d.employee, &d.amount); err != nil {
			rows.Close()
			return err
		}
		items = append(items, d)
	}
	rows.Close()

	// Same lock a manual payment takes, in a fixed order, before any balance is read.
	if _, err := tx.Exec(`SELECT id FROM loans WHERE company_id = $1 AND status = 'active' ORDER BY id FOR UPDATE`, companyID); err != nil {
		return err
	}

	for _, d := range items {
		var ids []string
		lr, err := tx.Query(`SELECT id::text FROM loans WHERE company_id = $1 AND employee_external_id = $2 AND status = 'active' ORDER BY start_month, created_at`, companyID, d.employee)
		if err != nil {
			return err
		}
		for lr.Next() {
			var id string
			if err := lr.Scan(&id); err != nil {
				lr.Close()
				return err
			}
			ids = append(ids, id)
		}
		lr.Close()

		remaining := d.amount
		for _, id := range ids {
			b, err := loadLoanBook(tx, id)
			if err != nil {
				return err
			}
			owedI, owedP := b.Owed(periodEnd)
			i, p, pen, _ := loan.AllocateAll(owedI, owedP, b.Penalty(periodEnd), remaining)
			remaining -= i + p + pen
			for _, e := range []ledgerEntry{{Component: "principal", Amount: p}, {Component: "interest", Amount: i}, {Component: "penalty", Amount: pen}} {
				e.Kind, e.Date, e.PeriodID = "payment", periodEnd, periodID
				if err := writeLedger(tx, id, e); err != nil {
					return err
				}
			}
			if err := refreshInstallments(tx, id, periodID); err != nil {
				return err
			}
		}
		if remaining > 0 {
			// Payroll already cut this from the employee; nothing is owed against it, so it is surfaced instead of vanishing.
			if _, err := tx.Exec(`INSERT INTO audit_logs (id, user_id, action, entity_type, entity_id, changes_json)
				VALUES (uuid_generate_v4(), NULL, 'LOAN_DEDUCTION_UNAPPLIED', 'PayrollPeriod', $1, $2)`, periodID,
				fmt.Sprintf(`{"employee":%q,"deducted":%d,"unapplied":%d}`, d.employee, d.amount, remaining)); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncLoanInputs brings the DED_LOAN inputs of still-editable periods in line with a loan that has
// just changed (paid, postponed, waived, closed), so payroll never deducts a stale amount.
func syncLoanInputs(tx *sql.Tx, loanID string) error {
	type pending struct {
		id  string
		end time.Time
	}
	var inputs []pending
	rows, err := tx.Query(`SELECT vi.id::text, pp.end_date FROM variable_inputs vi JOIN payroll_periods pp ON pp.id = vi.period_id
		WHERE vi.source = 'loan' AND vi.source_ref_id LIKE $1 || ':%' AND pp.locked_at IS NULL AND pp.status IN ('draft', 'calculated')`, loanID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.end); err != nil {
			rows.Close()
			return err
		}
		inputs = append(inputs, p)
	}
	rows.Close()
	if len(inputs) == 0 {
		return nil
	}
	b, err := loadLoanBook(tx, loanID)
	if err != nil {
		return err
	}
	for _, in := range inputs {
		due := int64(0)
		if b.Status == "active" {
			due = b.Summary(in.end).Arrears + b.Penalty(in.end)
		}
		if due <= 0 {
			_, err = tx.Exec(`DELETE FROM variable_inputs WHERE id = $1::uuid`, in.id)
		} else {
			_, err = tx.Exec(`UPDATE variable_inputs SET amount = $2 WHERE id = $1::uuid AND amount <> $2`, in.id, due)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// loanHeldByReviewedPeriod is true while a period past calculation but not yet locked has this loan's installment in its payroll.
func loanHeldByReviewedPeriod(tx *sql.Tx, loanID string) bool {
	var held bool
	// A failed read must block the action, not allow it.
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM variable_inputs vi JOIN payroll_periods pp ON pp.id = vi.period_id
		WHERE vi.source = 'loan' AND vi.source_ref_id LIKE $1 || ':%' AND pp.locked_at IS NULL AND pp.status NOT IN ('draft', 'calculated'))`, loanID).Scan(&held); err != nil {
		return true
	}
	return held
}
