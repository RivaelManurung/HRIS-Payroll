package tests

import (
	"net/http"
	"sync"
	"testing"
)

func TestCalculateIsAtomicAndSerialised(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	path := "/api/admin/payroll/periods/" + inputPeriod + "/calculate"

	t.Run("two calculations at once leave exactly one run", func(t *testing.T) {
		var wg sync.WaitGroup
		codes := make([]int, 4)
		for i := range codes {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				codes[i], _ = e.call(hr, "POST", path, nil)
			}(i)
		}
		wg.Wait()
		for _, c := range codes {
			if c != http.StatusOK && c != http.StatusConflict {
				t.Errorf("unexpected status %d in %v", c, codes)
			}
		}
		var runs, items, payslips int
		e.db.QueryRow(`SELECT COUNT(*) FROM payroll_runs WHERE period_id = $1`, inputPeriod).Scan(&runs)
		e.db.QueryRow(`SELECT COUNT(*) FROM payroll_items pi JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1`, inputPeriod).Scan(&items)
		e.db.QueryRow(`SELECT COUNT(*) FROM payslips ps JOIN payroll_items pi ON pi.id = ps.payroll_item_id JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1`, inputPeriod).Scan(&payslips)
		if runs != 1 {
			t.Errorf("exactly one run expected, got %d", runs)
		}
		if items == 0 || items != payslips {
			t.Errorf("every item has exactly one payslip: items=%d payslips=%d", items, payslips)
		}
	})

	t.Run("recalculating never adds another snapshot of an employee", func(t *testing.T) {
		for i := 0; i < 3; i++ {
			if code, _ := e.call(hr, "POST", path, nil); code != http.StatusOK {
				t.Fatalf("calculate %d: %d", i, code)
			}
		}
		var snapshots, distinct, items int
		e.db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT employee_external_id) FROM employee_snapshots WHERE period_id = $1`, inputPeriod).Scan(&snapshots, &distinct)
		e.db.QueryRow(`SELECT COUNT(*) FROM payroll_items pi JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1`, inputPeriod).Scan(&items)
		if snapshots != distinct || items != distinct {
			t.Errorf("one snapshot and one item per employee: snapshots=%d employees=%d items=%d", snapshots, distinct, items)
		}
		if _, err := e.db.Exec(`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status)
			SELECT uuid_generate_v4(), company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status FROM employee_snapshots WHERE period_id = $1 LIMIT 1`, inputPeriod); err == nil {
			t.Error("the database itself must refuse a second snapshot of the same employee in a period")
		}
	})

	t.Run("a failure while writing rolls the whole calculation back", func(t *testing.T) {
		var before string
		e.db.QueryRow(`SELECT id::text FROM payroll_runs WHERE period_id = $1`, inputPeriod).Scan(&before)
		// A trigger that refuses payslip inserts makes the write fail after the old run was already deleted inside the transaction.
		e.db.Exec(`CREATE OR REPLACE FUNCTION refuse_payslip() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'uji'; END; $$ LANGUAGE plpgsql`)
		e.db.Exec(`CREATE TRIGGER trg_refuse_payslip BEFORE INSERT ON payslips FOR EACH ROW EXECUTE FUNCTION refuse_payslip()`)
		defer e.db.Exec(`DROP TRIGGER IF EXISTS trg_refuse_payslip ON payslips`)

		if code, _ := e.call(hr, "POST", path, nil); code != http.StatusInternalServerError {
			t.Fatalf("want 500 got %d", code)
		}
		var after string
		e.db.QueryRow(`SELECT id::text FROM payroll_runs WHERE period_id = $1`, inputPeriod).Scan(&after)
		if after != before || before == "" {
			t.Errorf("the previous run must survive a failed recalculation: before=%s after=%s", before, after)
		}
	})
}
