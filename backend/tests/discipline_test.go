package tests

import (
	"net/http"
	"testing"
)

func issue(e *env, a actor, ext, kind, date string) (int, map[string]interface{}) {
	return e.call(a, "POST", "/api/admin/discipline", map[string]interface{}{"employee_external_id": ext, "kind": kind, "issued_date": date, "violation": "Terlambat berulang"})
}

func TestDisciplineLifecycle(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	e.db.Exec(`DELETE FROM disciplinary_cases WHERE employee_external_id IN ('I-001', 'I-002')`)

	if code, _ := e.call(finance, "GET", "/api/admin/discipline", nil); code != http.StatusForbidden {
		t.Errorf("finance read: want 403 got %d", code)
	}
	if code, _ := issue(e, auditor, "I-001", "sp1", dayOffset(-5)); code != http.StatusForbidden {
		t.Errorf("auditor write: want 403 got %d", code)
	}

	t.Run("escalation is enforced", func(t *testing.T) {
		if code, _ := issue(e, hr, "I-001", "sp2", dayOffset(-5)); code != http.StatusConflict {
			t.Errorf("sp2 without sp1: want 409 got %d", code)
		}
		if code, _ := issue(e, hr, "I-001", "sp1", dayOffset(-30)); code != http.StatusCreated {
			t.Fatalf("sp1: %d", code)
		}
		if code, _ := issue(e, hr, "I-001", "sp3", dayOffset(-5)); code != http.StatusConflict {
			t.Errorf("sp3 without sp2: want 409 got %d", code)
		}
		if code, _ := issue(e, hr, "I-001", "sp2", dayOffset(-5)); code != http.StatusCreated {
			t.Errorf("sp2 after sp1: want 201 got %d", code)
		}
	})

	t.Run("an expired warning does not count for escalation", func(t *testing.T) {
		if code, _ := issue(e, hr, "I-002", "sp1", dayOffset(-300)); code != http.StatusCreated {
			t.Fatalf("old sp1: %d", code)
		}
		if code, _ := issue(e, hr, "I-002", "sp2", dayOffset(-5)); code != http.StatusConflict {
			t.Errorf("sp2 after an expired sp1: want 409 got %d", code)
		}
		_, out := e.callList(hr, "/api/admin/discipline?state=expired")
		if len(out) != 1 {
			t.Errorf("expired list = %d", len(out))
		}
	})

	t.Run("validation and revoking", func(t *testing.T) {
		if code, _ := issue(e, hr, "NOPE", "verbal", dayOffset(-1)); code != http.StatusBadRequest {
			t.Errorf("unknown employee: want 400 got %d", code)
		}
		if code, _ := issue(e, hr, "I-001", "verbal", dayOffset(3)); code != http.StatusBadRequest {
			t.Errorf("future date: want 400 got %d", code)
		}
		if code, _ := issue(e, hr, "I-001", "weird", dayOffset(-1)); code != http.StatusConflict && code != http.StatusBadRequest {
			t.Errorf("unknown kind: got %d", code)
		}
		var id string
		e.db.QueryRow(`SELECT id::text FROM disciplinary_cases WHERE employee_external_id = 'I-001' AND kind = 'sp2'`).Scan(&id)
		if code, _ := e.call(hr, "POST", "/api/admin/discipline/"+id+"/revoke", map[string]interface{}{}); code != http.StatusBadRequest {
			t.Errorf("revoke without a reason: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/discipline/"+id+"/revoke", map[string]interface{}{"reason": "Keberatan diterima"}); code != http.StatusOK {
			t.Fatalf("revoke: %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/discipline/"+id+"/revoke", map[string]interface{}{"reason": "Alasan yang jelas dan cukup"}); code != http.StatusConflict {
			t.Errorf("revoke twice: want 409 got %d", code)
		}
		_, got := e.call(hr, "GET", "/api/admin/discipline/"+id, nil)
		if got["state"] != "revoked" {
			t.Errorf("state = %v", got["state"])
		}
	})
}
