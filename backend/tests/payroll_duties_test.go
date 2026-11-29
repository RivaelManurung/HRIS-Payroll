package tests

import (
	"net/http"
	"strings"
	"testing"
)

func setDuties(t *testing.T, e *env, on bool) {
	t.Helper()
	if code, out := e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"payroll.segregation_of_duties": on}}); code != http.StatusOK {
		t.Fatalf("setting: %d %v", code, out)
	}
}

func TestSegregationOfDuties(t *testing.T) {
	e := newEnv(t)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings WHERE key = 'payroll.segregation_of_duties'`) })
	step := func(who actor, name string) (int, map[string]interface{}) {
		return e.call(who, "POST", periodsPath+inputPeriod+"/"+name, nil)
	}
	prepare := func() {
		setupInputs(t, e)
		addInput(t, e, "OVERTIME", 500000)
		if code, out := calcPeriod(t, e); code != http.StatusOK {
			t.Fatalf("calculate: %d %v", code, out)
		}
	}

	t.Run("the same person cannot review and approve", func(t *testing.T) {
		prepare()
		setDuties(t, e, true)
		if code, out := step(admin, "review"); code != http.StatusOK {
			t.Fatalf("review: %d %v", code, out)
		}
		code, out := step(admin, "approve")
		msg, _ := out["error"].(string)
		if code != http.StatusForbidden || !strings.Contains(msg, "review") {
			t.Fatalf("approve by the reviewer: want 403 naming the review step, got %d %v", code, out)
		}
		var status string
		e.db.QueryRow(`SELECT status FROM payroll_periods WHERE id = $1`, inputPeriod).Scan(&status)
		if status != "reviewed" {
			t.Errorf("a refused approval must leave the status alone, got %s", status)
		}
		var audited int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'SEGREGATION_OF_DUTIES_BLOCKED' AND entity_id = $1`, inputPeriod).Scan(&audited)
		if audited == 0 {
			t.Error("the refusal must be audited")
		}
		if code, out := step(finance, "approve"); code != http.StatusOK {
			t.Errorf("a different approver: want 200 got %d %v", code, out)
		}
	})

	t.Run("the approver cannot also pay", func(t *testing.T) {
		prepare()
		setDuties(t, e, true)
		step(hr, "review")
		if code, out := step(finance, "approve"); code != http.StatusOK {
			t.Fatalf("approve: %d %v", code, out)
		}
		if code, out := step(hr, "lock"); code != http.StatusOK {
			t.Fatalf("lock: %d %v", code, out)
		}
		code, out := step(finance, "paid")
		msg, _ := out["error"].(string)
		if code != http.StatusForbidden || !strings.Contains(msg, "menyetujui") {
			t.Fatalf("pay by the approver: want 403 naming the approval, got %d %v", code, out)
		}
		if code, out := step(admin, "paid"); code != http.StatusOK {
			t.Errorf("pay by someone else: want 200 got %d %v", code, out)
		}
	})

	t.Run("the setting off restores single-person flow", func(t *testing.T) {
		prepare()
		setDuties(t, e, false)
		for _, s := range []string{"review", "approve", "lock", "paid"} {
			if code, out := step(admin, s); code != http.StatusOK {
				t.Fatalf("%s: %d %v", s, code, out)
			}
		}
	})
}
