package http

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/loan"
)

const (
	policyRejectLock   = "reject_lock"
	policyCarryForward = "carry_forward"
	unappliedPolicyKey = "loan.unapplied_deduction_policy"
)

type settleAllocation struct {
	loanID                    string
	interest, principal, fine int64
}

// settleItem is one employee's loan deduction as the lock will book it. deducted includes the carried-forward
// credit that already paid part of the installment, so the loan ledger sees the full amount.
type settleItem struct {
	employee, name string
	deducted       int64
	creditUsed     int64
	allocations    []settleAllocation
	unapplied      int64
}

type unappliedLoanError struct {
	flowError
	Items []settleItem
}

func (e unappliedLoanError) Unwrap() error { return e.flowError }

// planLoanSettlement works out, without writing, how each employee's payroll loan deduction lands on their active loans.
func planLoanSettlement(tx *sql.Tx, companyID, periodID string, periodEnd time.Time) ([]settleItem, error) {
	var items []settleItem
	rows, err := tx.Query(`SELECT es.employee_external_id, es.name, pi.loan_deduction,
		COALESCE((pi.result_snapshot->>'loan_credit_applied')::bigint, 0), COALESCE((pi.result_snapshot->>'loan_credit_refunded')::bigint, 0)
		FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		WHERE pi.run_id = (SELECT id FROM payroll_runs WHERE period_id = $1::uuid ORDER BY run_at DESC LIMIT 1)
		  AND (pi.loan_deduction > 0 OR COALESCE((pi.result_snapshot->>'loan_credit_applied')::bigint, 0) > 0
		       OR COALESCE((pi.result_snapshot->>'loan_credit_refunded')::bigint, 0) > 0)
		ORDER BY es.employee_external_id`, periodID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it settleItem
		var applied, refunded int64
		if err := rows.Scan(&it.employee, &it.name, &it.deducted, &applied, &refunded); err != nil {
			rows.Close()
			return nil, err
		}
		it.deducted += applied
		it.creditUsed = applied + refunded
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range items {
		it := &items[i]
		if it.deducted <= 0 {
			continue
		}
		var ids []string
		lr, err := tx.Query(`SELECT id::text FROM loans WHERE company_id = $1 AND employee_external_id = $2 AND status = 'active' ORDER BY start_month, created_at`, companyID, it.employee)
		if err != nil {
			return nil, err
		}
		for lr.Next() {
			var id string
			if err := lr.Scan(&id); err != nil {
				lr.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		lr.Close()

		remaining := it.deducted
		for _, id := range ids {
			b, err := loadLoanBook(tx, id)
			if err != nil {
				return nil, err
			}
			owedI, owedP := b.Owed(periodEnd)
			i, p, pen, _ := loan.AllocateAll(owedI, owedP, b.Penalty(periodEnd), remaining)
			remaining -= i + p + pen
			it.allocations = append(it.allocations, settleAllocation{loanID: id, interest: i, principal: p, fine: pen})
		}
		it.unapplied = remaining
	}
	return items, nil
}

func unappliedRefusal(items []settleItem) error {
	var parts []string
	var bad []settleItem
	for _, it := range items {
		if it.unapplied > 0 {
			bad = append(bad, it)
			parts = append(parts, fmt.Sprintf("%s (%s): Rp %s", it.name, it.employee, thousands(it.unapplied)))
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return unappliedLoanError{
		flowError: flowError("Periode tidak dapat dikunci: potongan pinjaman pada slip melebihi yang masih terutang untuk " + strings.Join(parts, "; ") +
			". Hitung ulang periode ini agar potongan mengikuti saldo pinjaman terbaru, atau ubah kebijakan sisa potongan pinjaman di pengaturan."),
		Items: bad,
	}
}

func thousands(n int64) string {
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// requireNoUnappliedLoanDeduction is the pre-lock gate for the reject_lock policy.
func requireNoUnappliedLoanDeduction(tx *sql.Tx, companyID, periodID string) error {
	cfg, err := loadSettingsOn(tx, companyID)
	if err != nil {
		return err
	}
	if policy, _ := cfg[unappliedPolicyKey].(string); policy != policyRejectLock {
		return nil
	}
	var periodEnd time.Time
	if err := tx.QueryRow(`SELECT end_date FROM payroll_periods WHERE id = $1::uuid AND company_id = $2`, periodID, companyID).Scan(&periodEnd); err != nil {
		return err
	}
	items, err := planLoanSettlement(tx, companyID, periodID, periodEnd)
	if err != nil {
		return err
	}
	return unappliedRefusal(items)
}

// loadOpenLoanCredits sums each employee's open credits from periods that ended before this one started.
func loadOpenLoanCredits(tx *sql.Tx, companyID string, periodStart time.Time) (map[string]int64, error) {
	rows, err := tx.Query(`SELECT c.employee_external_id, SUM(c.amount) FROM employee_payroll_credits c
		JOIN payroll_periods sp ON sp.id = c.source_period_id
		WHERE c.company_id = $1 AND c.status = 'open' AND sp.end_date < $2 GROUP BY c.employee_external_id`, companyID, periodStart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var ext string
		var sum int64
		if err := rows.Scan(&ext, &sum); err != nil {
			return nil, err
		}
		out[ext] = sum
	}
	return out, rows.Err()
}

var errCreditsChanged = flowError("Kredit potongan pinjaman karyawan berubah setelah perhitungan terakhir. Hitung ulang periode ini.")

// consumeLoanCredits marks the credits the run spent as applied; it must match what the calculation used.
func consumeLoanCredits(tx *sql.Tx, companyID, periodID string, periodStart time.Time, employee string, expected int64) ([]string, error) {
	rows, err := tx.Query(`SELECT c.id::text, c.amount FROM employee_payroll_credits c
		JOIN payroll_periods sp ON sp.id = c.source_period_id
		WHERE c.company_id = $1 AND c.employee_external_id = $2 AND c.status = 'open' AND sp.end_date < $3
		ORDER BY c.created_at, c.id FOR UPDATE OF c`, companyID, employee, periodStart)
	if err != nil {
		return nil, err
	}
	var ids []string
	var sum int64
	for rows.Next() {
		var id string
		var amount int64
		if err := rows.Scan(&id, &amount); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
		sum += amount
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if sum != expected {
		return nil, errCreditsChanged
	}
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE employee_payroll_credits SET status = 'applied', applied_period_id = $2::uuid WHERE id = $1::uuid AND status = 'open'`, id, periodID); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// settleLoanInstallments runs in the lock transaction. It spreads each employee's final payroll loan deduction over
// their active loans, oldest first, and writes it to the ledger. A deduction no loan can absorb follows the company's
// unapplied-deduction policy: the lock is refused, or the amount becomes a credit for the next calculation.
func settleLoanInstallments(tx *sql.Tx, periodID, userID, ip string) error {
	var periodStart, periodEnd time.Time
	var companyID string
	if err := tx.QueryRow(`SELECT start_date, end_date, company_id::text FROM payroll_periods WHERE id = $1::uuid`, periodID).Scan(&periodStart, &periodEnd, &companyID); err != nil {
		return err
	}
	cfg, err := loadSettingsOn(tx, companyID)
	if err != nil {
		return err
	}
	policy, _ := cfg[unappliedPolicyKey].(string)

	// Same lock a manual payment takes, in a fixed order, before any balance is read.
	if _, err := tx.Exec(`SELECT id FROM loans WHERE company_id = $1 AND status = 'active' ORDER BY id FOR UPDATE`, companyID); err != nil {
		return err
	}
	items, err := planLoanSettlement(tx, companyID, periodID, periodEnd)
	if err != nil {
		return err
	}
	if policy != policyCarryForward {
		if err := unappliedRefusal(items); err != nil {
			return err
		}
	}

	for _, it := range items {
		for _, a := range it.allocations {
			for _, e := range []ledgerEntry{{Component: "principal", Amount: a.principal}, {Component: "interest", Amount: a.interest}, {Component: "penalty", Amount: a.fine}} {
				e.Kind, e.Date, e.PeriodID = "payment", periodEnd, periodID
				if err := writeLedger(tx, a.loanID, e); err != nil {
					return err
				}
			}
			if err := refreshInstallments(tx, a.loanID, periodID); err != nil {
				return err
			}
		}
		if it.creditUsed > 0 {
			ids, err := consumeLoanCredits(tx, companyID, periodID, periodStart, it.employee, it.creditUsed)
			if err != nil {
				return err
			}
			if err := RecordAuditLogTx(tx, userID, "LOAN_CREDIT_APPLIED", "PayrollPeriod", periodID,
				map[string]any{"employee": it.employee, "amount": it.creditUsed, "credit_ids": ids}, ip); err != nil {
				return err
			}
		}
		if it.unapplied > 0 {
			if err := carryForward(tx, companyID, periodID, userID, ip, it); err != nil {
				return err
			}
		}
	}
	return nil
}

func carryForward(tx *sql.Tx, companyID, periodID, userID, ip string, it settleItem) error {
	loanIDs := make([]string, len(it.allocations))
	for i, a := range it.allocations {
		loanIDs[i] = a.loanID
	}
	res, err := tx.Exec(`INSERT INTO employee_payroll_credits (company_id, employee_external_id, amount, source_period_id)
		VALUES ($1, $2, $3, $4::uuid) ON CONFLICT (source_period_id, employee_external_id) DO NOTHING`, companyID, it.employee, it.unapplied, periodID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var existing int64
		if err := tx.QueryRow(`SELECT amount FROM employee_payroll_credits WHERE source_period_id = $1::uuid AND employee_external_id = $2`, periodID, it.employee).Scan(&existing); err != nil {
			return err
		}
		if existing != it.unapplied {
			return errors.New("kredit potongan pinjaman periode ini sudah tercatat dengan nominal berbeda")
		}
		return nil
	}
	return RecordAuditLogTx(tx, userID, "LOAN_DEDUCTION_CARRIED_FORWARD", "PayrollPeriod", periodID,
		map[string]any{"employee": it.employee, "deducted": it.deducted, "unapplied": it.unapplied, "loan_ids": loanIDs}, ip)
}

func unappliedAudit(items []settleItem) []map[string]any {
	out := make([]map[string]any, len(items))
	for i, it := range items {
		out[i] = map[string]any{"employee": it.employee, "deducted": it.deducted, "unapplied": it.unapplied}
	}
	return out
}
