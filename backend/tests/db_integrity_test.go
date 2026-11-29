package tests

import (
	"database/sql"
	"testing"
)

const integrityYear = 2043

// purgeSQL runs cleanup statements with triggers off; guarded tables refuse ordinary deletes by design.
func purgeSQL(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("purge begin: %v", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatalf("purge role: %v", err)
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("purge %q: %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("purge commit: %v", err)
	}
}

func purgeIntegrityFixture(t *testing.T, db *sql.DB) {
	purgeSQL(t, db,
		`DELETE FROM payslips WHERE payroll_item_id IN (SELECT i.id FROM payroll_items i JOIN payroll_runs r ON r.id = i.run_id JOIN payroll_periods p ON p.id = r.period_id WHERE p.year = `+itoa(integrityYear)+`)`,
		`DELETE FROM payroll_items WHERE run_id IN (SELECT r.id FROM payroll_runs r JOIN payroll_periods p ON p.id = r.period_id WHERE p.year = `+itoa(integrityYear)+`)`,
		`DELETE FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE year = `+itoa(integrityYear)+`)`,
		`DELETE FROM employee_snapshots WHERE employee_external_id = 'INT-001'`,
		`DELETE FROM payroll_periods WHERE year = `+itoa(integrityYear),
		`DELETE FROM audit_logs WHERE action = 'INTEGRITY_TEST'`,
	)
}

func itoa(n int) string {
	return string(rune('0'+n/1000%10)) + string(rune('0'+n/100%10)) + string(rune('0'+n/10%10)) + string(rune('0'+n%10))
}

type integrityFixture struct {
	periodID, runID, snapshotID, itemID, payslipID string
}

func newIntegrityFixture(t *testing.T, e *env, month int, status string) integrityFixture {
	t.Helper()
	var f integrityFixture
	must := func(q string, args ...interface{}) string {
		var id string
		if err := e.db.QueryRow(q, args...).Scan(&id); err != nil {
			t.Fatalf("fixture %q: %v", q, err)
		}
		return id
	}
	f.periodID = must(`INSERT INTO payroll_periods (company_id, name, year, month, start_date, end_date, status)
		VALUES ($1, 'Integritas', $2, $3, make_date($2, $3, 1), make_date($2, $3, 28), 'draft') RETURNING id`, companyID, integrityYear, month)
	f.snapshotID = must(`INSERT INTO employee_snapshots (company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status)
		VALUES ($1, $2, 'INT-001', 'Integritas', '2024-01-01', 'PERMANENT', 'TK/0') RETURNING id`, companyID, f.periodID)
	f.runID = must(`INSERT INTO payroll_runs (period_id) VALUES ($1) RETURNING id`, f.periodID)
	f.itemID = must(itemInsert, f.runID, f.snapshotID, 10000000, 10000000, 9000000)
	f.payslipID = must(`INSERT INTO payslips (payroll_item_id, file_path) VALUES ($1, '/x.pdf') RETURNING id`, f.itemID)
	if status != "draft" {
		if _, err := e.db.Exec(`UPDATE payroll_periods SET status = $1, locked_at = CURRENT_TIMESTAMP WHERE id = $2`, status, f.periodID); err != nil {
			t.Fatalf("fixture status: %v", err)
		}
	}
	return f
}

const itemInsert = `INSERT INTO payroll_items (run_id, employee_snapshot_id, base_salary, gross_income, net_income, bpjs_employee, result_snapshot)
	VALUES ($1, $2, $3, $4, $5, 1000000, '{}') RETURNING id`

func TestAuditLogsAppendOnly(t *testing.T) {
	e := newEnv(t)
	t.Cleanup(func() { purgeIntegrityFixture(t, e.db) })
	if _, err := e.db.Exec(`INSERT INTO audit_logs (action, entity_type, entity_id) VALUES ('INTEGRITY_TEST', 'Test', 'x')`); err != nil {
		t.Fatalf("insert must still work: %v", err)
	}
	if _, err := e.db.Exec(`UPDATE audit_logs SET entity_id = 'y' WHERE action = 'INTEGRITY_TEST'`); err == nil {
		t.Error("UPDATE on audit_logs succeeded")
	}
	if _, err := e.db.Exec(`DELETE FROM audit_logs WHERE action = 'INTEGRITY_TEST'`); err == nil {
		t.Error("DELETE on audit_logs succeeded")
	}
	if _, err := e.db.Exec(`TRUNCATE audit_logs`); err == nil {
		t.Error("TRUNCATE on audit_logs succeeded")
	}
}

func TestPayrollHistoryIsProtected(t *testing.T) {
	e := newEnv(t)
	purgeIntegrityFixture(t, e.db)
	t.Cleanup(func() { purgeIntegrityFixture(t, e.db) })

	t.Run("a period with a run cannot be deleted", func(t *testing.T) {
		f := newIntegrityFixture(t, e, 1, "draft")
		if _, err := e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, f.periodID); err == nil {
			t.Error("period with run was deleted")
		}
	})

	t.Run("recalculation may replace a draft run", func(t *testing.T) {
		f := newIntegrityFixture(t, e, 2, "draft")
		if _, err := e.db.Exec(`DELETE FROM payroll_runs WHERE period_id = $1`, f.periodID); err != nil {
			t.Errorf("draft run delete refused: %v", err)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM payroll_items WHERE id = $1`, f.itemID).Scan(&n)
		if n != 0 {
			t.Error("items of a replaced run must go with it")
		}
	})

	for _, status := range []string{"locked", "paid"} {
		t.Run(status+" period rejects changes to runs, items and payslips", func(t *testing.T) {
			month := 3
			if status == "paid" {
				month = 4
			}
			f := newIntegrityFixture(t, e, month, status)
			for name, q := range map[string]string{
				"update item":    `UPDATE payroll_items SET net_income = net_income + 1, gross_income = gross_income + 1 WHERE id = '` + f.itemID + `'`,
				"delete item":    `DELETE FROM payroll_items WHERE id = '` + f.itemID + `'`,
				"update run":     `UPDATE payroll_runs SET total_net = 1 WHERE id = '` + f.runID + `'`,
				"delete run":     `DELETE FROM payroll_runs WHERE id = '` + f.runID + `'`,
				"delete payslip": `DELETE FROM payslips WHERE id = '` + f.payslipID + `'`,
				"repath payslip": `UPDATE payslips SET file_path = '/other.pdf' WHERE id = '` + f.payslipID + `'`,
			} {
				if _, err := e.db.Exec(q); err == nil {
					t.Errorf("%s succeeded on a %s period", name, status)
				}
			}
			if _, err := e.db.Exec(`UPDATE payslips SET view_status = 'seen' WHERE id = $1`, f.payslipID); err != nil {
				t.Errorf("viewing a payslip must stay possible: %v", err)
			}
			if _, err := e.db.Exec(`UPDATE payslips SET published_at = CURRENT_TIMESTAMP WHERE id = $1`, f.payslipID); err != nil {
				t.Errorf("first publication must stay possible: %v", err)
			}
			if _, err := e.db.Exec(`UPDATE payslips SET published_at = published_at + interval '1 day' WHERE id = $1`, f.payslipID); err == nil {
				t.Error("published_at was rewritten after publication")
			}
			if _, err := e.db.Exec(`TRUNCATE payroll_items CASCADE`); err == nil {
				t.Error("TRUNCATE on payroll_items succeeded")
			}
		})
	}
}

func TestPayrollMoneyRowConstraints(t *testing.T) {
	e := newEnv(t)
	purgeIntegrityFixture(t, e.db)
	t.Cleanup(func() { purgeIntegrityFixture(t, e.db) })
	f := newIntegrityFixture(t, e, 5, "draft")

	if _, err := e.db.Exec(itemInsertNoReturn, f.runID, f.snapshotID, 1, 1, 1); err == nil {
		t.Error("second item for the same run and employee snapshot was accepted")
	}
	if _, err := e.db.Exec(`INSERT INTO payslips (payroll_item_id) VALUES ($1)`, f.itemID); err == nil {
		t.Error("second payslip for one item was accepted")
	}
	if _, err := e.db.Exec(`INSERT INTO payroll_runs (period_id) VALUES ($1)`, f.periodID); err == nil {
		t.Error("second run for one period was accepted")
	}
	otherSnap := ""
	e.db.QueryRow(`INSERT INTO employee_snapshots (company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status)
		VALUES ($1, $2, 'INT-001', 'Integritas', '2024-01-01', 'PERMANENT', 'TK/0') RETURNING id`, companyID, f.periodID).Scan(&otherSnap)
	if otherSnap != "" {
		t.Error("duplicate employee snapshot in one period was accepted")
	}

	run2 := ""
	e.db.QueryRow(`INSERT INTO payroll_runs (period_id) SELECT id FROM payroll_periods WHERE year = $1 AND month = 1 RETURNING id`, integrityYear).Scan(&run2)
	if run2 != "" {
		t.Skip("fixture run unexpectedly free")
	}
}

const itemInsertNoReturn = `INSERT INTO payroll_items (run_id, employee_snapshot_id, base_salary, gross_income, net_income, bpjs_employee, result_snapshot)
	VALUES ($1, $2, $3, $4, $5, 1000000, '{}')`

func TestPayrollItemArithmeticConstraints(t *testing.T) {
	e := newEnv(t)
	purgeIntegrityFixture(t, e.db)
	t.Cleanup(func() { purgeIntegrityFixture(t, e.db) })
	f := newIntegrityFixture(t, e, 6, "draft")
	var snap2 string
	if err := e.db.QueryRow(`INSERT INTO employee_snapshots (company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status)
		VALUES ($1, $2, 'INT-002', 'Integritas 2', '2024-01-01', 'PERMANENT', 'TK/0') RETURNING id`, companyID, f.periodID).Scan(&snap2); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { purgeSQL(t, e.db, `DELETE FROM employee_snapshots WHERE employee_external_id = 'INT-002'`) })

	if _, err := e.db.Exec(itemInsertNoReturn, f.runID, snap2, 10000000, 10000001, 9000000); err == nil {
		t.Error("gross that differs from the sum of its components was accepted")
	}
	if _, err := e.db.Exec(`INSERT INTO payroll_items (run_id, employee_snapshot_id, base_salary, gross_income, net_income, other_deductions, result_snapshot)
		VALUES ($1, $2, 10000000, 10000000, 10000000, -5, '{}')`, f.runID, snap2); err == nil {
		t.Error("negative deduction component was accepted")
	}
	if _, err := e.db.Exec(`INSERT INTO payroll_items (run_id, employee_snapshot_id, base_salary, gross_income, net_income, pph21_amount, result_snapshot)
		VALUES ($1, $2, 10000000, 10000000, 10000500, -500, '{}')`, f.runID, snap2); err != nil {
		t.Errorf("a December tax refund (negative pph21) must stay representable: %v", err)
	}
}

func TestEveryHotForeignKeyHasAnIndex(t *testing.T) {
	e := newEnv(t)
	hot := map[string]string{
		"payroll_runs":          "period_id",
		"payslips":              "payroll_item_id",
		"users":                 "role_id",
		"notifications":         "user_id",
		"leave_requests":        "leave_type_id",
		"leave_balance_ledgers": "leave_type_id",
		"variable_inputs":       "pay_component_id",
		"loan_installments":     "payroll_period_id",
		"kpi_assignments":       "template_id",
		"kpi_template_items":    "template_id",
		"workflow_steps":        "instance_id",
		"bonus_runs":            "period_id",
		"interviews":            "application_id",
	}
	for table, col := range hot {
		var covered bool
		err := e.db.QueryRow(`SELECT EXISTS (
			SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0]
			WHERE i.indrelid = $1::regclass AND a.attname = $2 AND i.indpred IS NULL)`, table, col).Scan(&covered)
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if !covered {
			t.Errorf("%s.%s has no covering index", table, col)
		}
	}
}

func TestSnapshotUniquenessAndRoleChecks(t *testing.T) {
	e := newEnv(t)
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM pg_indexes WHERE indexname = 'uq_snapshot_per_period'`).Scan(&n)
	if n != 1 {
		t.Error("uq_snapshot_per_period is missing")
	}
	if _, err := e.db.Exec(`INSERT INTO pay_components (company_id, code, name, type) VALUES ($1, 'ZZ_BAD', 'Bad', 'not_a_type')`, companyID); err == nil {
		purgeSQL(t, e.db, `DELETE FROM pay_components WHERE code = 'ZZ_BAD'`)
		t.Error("unknown pay_components.type was accepted")
	}
	if _, err := e.db.Exec(`INSERT INTO employee_requests (company_id, employee_external_id, type, status) VALUES ($1, 'EMP-001', 'bogus', 'draft')`, companyID); err == nil {
		purgeSQL(t, e.db, `DELETE FROM employee_requests WHERE type = 'bogus'`)
		t.Error("unknown employee_requests.type was accepted")
	}
}

// purgeExec runs one cleanup statement with triggers off and ignores its result, like the plain Exec calls it replaces.
func purgeExec(e *env, q string, args ...interface{}) {
	tx, err := e.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		return
	}
	if _, err := tx.Exec(q, args...); err != nil {
		return
	}
	tx.Commit()
}

// purgeRuns removes the payslips, items and runs of the given periods, whatever their status.
func purgeRuns(e *env, periodIDs ...string) {
	for _, id := range periodIDs {
		purgeExec(e, `DELETE FROM payslips WHERE payroll_item_id IN (SELECT i.id FROM payroll_items i JOIN payroll_runs r ON r.id = i.run_id WHERE r.period_id = $1)`, id)
		purgeExec(e, `DELETE FROM payroll_items WHERE run_id IN (SELECT id FROM payroll_runs WHERE period_id = $1)`, id)
		purgeExec(e, `DELETE FROM payroll_runs WHERE period_id = $1`, id)
	}
}

func purgeRunsOfYear(e *env, year int) {
	rows, err := e.db.Query(`SELECT id FROM payroll_periods WHERE year = $1`, year)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	purgeRuns(e, ids...)
}
