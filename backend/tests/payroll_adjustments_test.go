package tests

import (
	"net/http"
	"testing"
)

func TestPayrollAdjustmentsAndChanges(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM payroll_adjustments WHERE period_id = $1`, inputPeriod)
	base := "/api/admin/payroll/periods/" + inputPeriod
	item := func() (gross, net int64) {
		e.db.QueryRow(`SELECT pi.gross_income, pi.net_income FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
			JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&gross, &net)
		return
	}
	adj := func(a actor, body map[string]interface{}) int {
		in := map[string]interface{}{"employee_external_id": "I-001", "kind": "earning", "label": "Koreksi insentif", "amount": 1000000, "reason": "Insentif bulan lalu belum dibayar"}
		for k, v := range body {
			in[k] = v
		}
		c, _ := e.call(a, "POST", base+"/adjustments", in)
		return c
	}

	if code, _ := e.call(hr, "POST", base+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d", code)
	}
	grossBefore, netBefore := item()

	t.Run("permissions and validation", func(t *testing.T) {
		if adj(auditor, nil) != http.StatusForbidden || adj(employee, nil) != http.StatusForbidden {
			t.Error("only people who manage payroll inputs may adjust")
		}
		for name, body := range map[string]map[string]interface{}{
			"short reason": {"reason": "salah"}, "zero": {"amount": 0}, "bad kind": {"kind": "bonus"}, "unknown employee": {"employee_external_id": "NOPE"},
		} {
			if c := adj(hr, body); c != http.StatusBadRequest {
				t.Errorf("%s: want 400 got %d", name, c)
			}
		}
	})

	t.Run("a change after calculation makes the result stale until recalculated", func(t *testing.T) {
		_, fresh := e.call(hr, "GET", base+"/changes", nil)
		if fresh["stale"] != false {
			t.Fatalf("right after calculating nothing is stale: %v", fresh)
		}
		if adj(hr, map[string]interface{}{"kind": "earning", "amount": 1000000}) != http.StatusCreated {
			t.Fatal("add adjustment")
		}
		if adj(hr, map[string]interface{}{"kind": "deduction", "label": "Potongan koreksi", "amount": 250000}) != http.StatusCreated {
			t.Fatal("add deduction")
		}
		_, stale := e.call(hr, "GET", base+"/changes", nil)
		if stale["stale"] != true || len(stale["changes"].([]interface{})) == 0 {
			t.Errorf("the changes must be reported: %v", stale)
		}
		if code, _ := e.call(hr, "POST", base+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("recalculate: %d", code)
		}
		grossAfter, netAfter := item()
		if grossAfter != grossBefore+1000000 {
			t.Errorf("an earning raises the gross by its amount: %d -> %d", grossBefore, grossAfter)
		}
		if netAfter >= netBefore+1000000 {
			t.Errorf("tax and the deduction keep net below the gross increase: %d -> %d", netBefore, netAfter)
		}
		_, again := e.call(hr, "GET", base+"/changes", nil)
		if again["stale"] != false {
			t.Errorf("after recalculating the result is current: %v", again)
		}
	})

	t.Run("cancelling needs a reason, and recalculating after review needs one too", func(t *testing.T) {
		_, list := e.callList(hr, base+"/adjustments?employee=I-001")
		if len(list) != 2 {
			t.Fatalf("adjustments = %d", len(list))
		}
		id := list[0]["id"].(string)
		if code, _ := e.call(hr, "POST", base+"/adjustments/"+id+"/cancel", map[string]interface{}{"reason": "x"}); code != http.StatusBadRequest {
			t.Errorf("short cancel reason: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", base+"/adjustments/"+id+"/cancel", map[string]interface{}{"reason": "Dobel dengan input variabel"}); code != http.StatusOK {
			t.Errorf("cancel: %d", code)
		}
		if code, _ := e.call(hr, "POST", base+"/adjustments/"+id+"/cancel", map[string]interface{}{"reason": "Dobel dengan input variabel"}); code != http.StatusConflict {
			t.Errorf("cancel twice: want 409 got %d", code)
		}

		if code, _ := e.call(hr, "POST", base+"/calculate", nil); code != http.StatusOK {
			t.Fatalf("recalculate: %d", code)
		}
		if code, _ := e.call(hr, "POST", base+"/review", nil); code != http.StatusOK {
			t.Fatalf("review: %d", code)
		}
		if adj(hr, nil) != http.StatusConflict {
			t.Error("an adjustment on a reviewed period: want 409")
		}
		if code, _ := e.call(hr, "POST", base+"/calculate", nil); code != http.StatusBadRequest {
			t.Errorf("recalculating a reviewed period without a reason: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", base+"/calculate", map[string]interface{}{"reason": "Ada koreksi input yang terlewat"}); code != http.StatusOK {
			t.Errorf("with a reason: want 200 got %d", code)
		}
		var status string
		e.db.QueryRow(`SELECT status FROM payroll_periods WHERE id = $1`, inputPeriod).Scan(&status)
		if status != "calculated" {
			t.Errorf("recalculating returns the period to calculated, got %s", status)
		}
	})
}
