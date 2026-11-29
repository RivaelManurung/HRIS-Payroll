package http

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type periodQuerier interface {
	QueryRow(query string, args ...interface{}) *sql.Row
	Query(query string, args ...interface{}) (*sql.Rows, error)
}

type staleChange struct {
	Label string
	Count int
}

// periodChangesSince lists what changed after the period's latest run. runAt is nil when there is no run.
// Deletes are caught through payroll_periods.inputs_changed_at, which triggers stamp (migration 054).
func periodChangesSince(q periodQuerier, companyID, periodID string) (runAt *time.Time, changes []staleChange, err error) {
	var end time.Time
	if err = q.QueryRow(`SELECT end_date FROM payroll_periods WHERE id = $1::uuid AND company_id = $2`, periodID, companyID).Scan(&end); err != nil {
		return nil, nil, err
	}
	if err = q.QueryRow(`SELECT MAX(run_at) FROM payroll_runs WHERE period_id = $1::uuid`, periodID).Scan(&runAt); err != nil {
		return nil, nil, err
	}
	if runAt == nil {
		return nil, nil, nil
	}
	probes := []struct {
		label, query string
		args         []interface{}
	}{
		{"Input variabel, penyesuaian, atau bonus (tambah, ubah, hapus)", `SELECT COUNT(*) FROM payroll_periods WHERE id = $1::uuid AND inputs_changed_at > $2`, []interface{}{periodID, *runAt}},
		{"Perubahan gaji pokok", `SELECT COUNT(*) FROM salary_structures WHERE company_id = $1 AND effective_start_date <= $3 AND (created_at > $2 OR updated_at > $2)`, []interface{}{companyID, *runAt, end}},
		{"Tunjangan karyawan", `SELECT COUNT(*) FROM employee_compensations WHERE company_id = $1 AND created_at > $2`, []interface{}{companyID, *runAt}},
		{"Pinjaman baru", `SELECT COUNT(*) FROM loans WHERE company_id = $1 AND created_at > $2`, []interface{}{companyID, *runAt}},
		{"Perubahan pinjaman (pelunasan, pembalikan, penghapusan)", `SELECT COUNT(*) FROM loan_ledger ll JOIN loans l ON l.id = ll.loan_id
			WHERE l.company_id = $1 AND ll.created_at > $2 AND ll.kind IN ('prepayment', 'reversal', 'waiver', 'writeoff')`, []interface{}{companyID, *runAt}},
	}
	for _, p := range probes {
		var n int
		if err = q.QueryRow(p.query, p.args...).Scan(&n); err != nil {
			return nil, nil, err
		}
		if n > 0 {
			changes = append(changes, staleChange{p.label, n})
		}
	}
	return runAt, changes, nil
}

const errStaleCalculation = flowError("Perhitungan sudah tidak mutakhir: ada perubahan setelah perhitungan terakhir. Hitung ulang dulu.")

// requireFreshCalculation blocks review, approval and lock of a stale run.
func requireFreshCalculation(tx *sql.Tx, companyID, periodID string) error {
	runAt, changes, err := periodChangesSince(tx, companyID, periodID)
	if err != nil {
		return err
	}
	if runAt == nil {
		return errNoCalculation
	}
	if len(changes) > 0 {
		labels := make([]string, len(changes))
		for i, c := range changes {
			labels[i] = fmt.Sprintf("%s (%d)", c.Label, c.Count)
		}
		return flowError(string(errStaleCalculation) + " Perubahan: " + strings.Join(labels, "; ") + ".")
	}
	return nil
}

// requireNoBlockingPay refuses a run holding a negative take-home pay or a critical anomaly.
func requireNoBlockingPay(tx *sql.Tx, periodID string) error {
	rows, err := tx.Query(`
		SELECT es.name || ' (' || es.employee_external_id || ')'
		FROM payroll_items pi
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		WHERE pr.period_id = $1::uuid
		  AND (pi.net_income < 0 OR COALESCE(pi.result_snapshot->'anomalies', '[]'::jsonb) @> '[{"severity":"critical"}]'::jsonb)
		ORDER BY es.name`, periodID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(names) > 0 {
		return flowError("Periode tidak dapat dilanjutkan: gaji bersih negatif atau anomali kritis pada " + strings.Join(names, ", ") + ". Perbaiki input lalu hitung ulang.")
	}
	return nil
}

// requireReadyToAdvance is the gate shared by review, approval and lock.
func requireReadyToAdvance(tx *sql.Tx, companyID, periodID string) error {
	if err := requireFreshCalculation(tx, companyID, periodID); err != nil {
		return err
	}
	if err := requireNoBlockingPay(tx, periodID); err != nil {
		return err
	}
	return requireNoUnappliedLoanDeduction(tx, companyID, periodID)
}
