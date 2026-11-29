package tests

import (
	"net/http"
	"sync"
	"testing"
)

const policyEmp = "EMP-001"

type leaveTypeSpec struct {
	code          string
	mode          string
	allowNegative bool
	maxNegative   float64
}

// policyLeaveType makes a clean paid leave type for EMP-001 with the given policy and the given opening balance.
func policyLeaveType(t *testing.T, e *env, s leaveTypeSpec, opening float64) string {
	t.Helper()
	e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE leave_type_id IN (SELECT id FROM leave_types WHERE code = $1)`, s.code)
	e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id IN (SELECT id FROM leave_types WHERE code = $1)`, s.code)
	e.db.Exec(`DELETE FROM leave_types WHERE code = $1`, s.code)
	var id string
	if err := e.db.QueryRow(`INSERT INTO leave_types (id, company_id, code, name, is_paid, max_consecutive_days, gender_specific, half_day_allowed, allow_negative, max_negative, balance_mode)
		VALUES (uuid_generate_v4(), $1, $2, 'Uji saldo', TRUE, 30, 'all', FALSE, $3, $4, $5) RETURNING id::text`,
		companyID, s.code, s.allowNegative, s.maxNegative, s.mode).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if opening != 0 {
		if _, err := e.db.Exec(`INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes)
			VALUES (uuid_generate_v4(), $1, $2, $3, 'accrual', $4, 'uji')`, companyID, policyEmp, id, opening); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE leave_type_id = $1::uuid`, id)
		e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id = $1::uuid`, id)
		e.db.Exec(`DELETE FROM leave_types WHERE id = $1::uuid`, id)
	})
	return id
}

// pendingLeave inserts a pending request directly, as a request submitted while the balance was still enough.
func pendingLeave(t *testing.T, e *env, typeID, start, end string, days float64) string {
	t.Helper()
	var id string
	if err := e.db.QueryRow(`INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, 'Uji', 'pending') RETURNING id::text`, companyID, policyEmp, typeID, start, end, days).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func submitLeave(e *env, typeID, start, end string) (int, map[string]interface{}) {
	return e.call(employee, "POST", "/api/portal/leave/requests", map[string]interface{}{"leave_type_id": typeID, "start_date": start, "end_date": end, "reason": "Uji saldo cuti"})
}

func leaveBalance(e *env, typeID string) (b float64) {
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0)::float8 FROM leave_balance_ledgers WHERE employee_external_id = $1 AND leave_type_id = $2::uuid`, policyEmp, typeID).Scan(&b)
	return
}

func TestLeaveSubmissionHonoursBalancePolicy(t *testing.T) {
	e := newEnv(t)
	t.Run("an empty balance is refused", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO1", mode: "accrual"}, 0)
		if code, out := submitLeave(e, id, "2031-03-03", "2031-03-03"); code != http.StatusBadRequest {
			t.Errorf("want 400 got %d %v", code, out)
		}
	})
	t.Run("a negative balance is allowed down to the limit", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO2", mode: "accrual", allowNegative: true, maxNegative: 2}, 1)
		if code, out := submitLeave(e, id, "2031-03-03", "2031-03-05"); code != http.StatusCreated {
			t.Fatalf("3 days against 1 + 2 negative: want 201 got %d %v", code, out)
		}
		if code, _ := submitLeave(e, id, "2031-04-07", "2031-04-10"); code != http.StatusBadRequest {
			t.Errorf("4 days against 1 + 2 negative: want 400 got %d", code)
		}
	})
	t.Run("an unlimited type needs no balance", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO3", mode: "unlimited"}, 0)
		if code, out := submitLeave(e, id, "2031-03-03", "2031-03-07"); code != http.StatusCreated {
			t.Errorf("want 201 got %d %v", code, out)
		}
	})
	t.Run("the seeded sick leave can be requested without accrual", func(t *testing.T) {
		var sick string
		e.db.QueryRow(`SELECT id::text FROM leave_types WHERE code = 'SICK' AND company_id = $1`, companyID).Scan(&sick)
		e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE leave_type_id = $1::uuid`, sick)
		e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id = $1::uuid`, sick)
		e.db.Exec(`UPDATE leave_types SET requires_attachment = FALSE WHERE id = $1::uuid`, sick)
		t.Cleanup(func() {
			e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id = $1::uuid`, sick)
			e.db.Exec(`UPDATE leave_types SET requires_attachment = TRUE WHERE id = $1::uuid`, sick)
		})
		if code, out := submitLeave(e, sick, "2031-03-10", "2031-03-10"); code != http.StatusCreated {
			t.Errorf("want 201 got %d %v", code, out)
		}
	})
}

func TestLeaveApprovalChecksBalanceAndWritesUsage(t *testing.T) {
	e := newEnv(t)
	t.Run("approval refused when the balance no longer covers it", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO4", mode: "accrual"}, 1)
		req := pendingLeave(t, e, id, "2031-03-03", "2031-03-05", 3)
		if code, out := e.call(supervisor, "POST", "/api/approvals/leave/"+req+"/approve", nil); code != http.StatusConflict {
			t.Fatalf("want 409 got %d %v", code, out)
		}
		if got := leaveBalance(e, id); got != 1 {
			t.Errorf("a refused approval must write nothing, balance %v", got)
		}
		var status string
		e.db.QueryRow(`SELECT status FROM leave_requests WHERE id = $1::uuid`, req).Scan(&status)
		if status != "pending" {
			t.Errorf("the request must stay pending, got %s", status)
		}
	})
	t.Run("approval may take the balance negative up to the limit", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO5", mode: "accrual", allowNegative: true, maxNegative: 2}, 1)
		req := pendingLeave(t, e, id, "2031-03-03", "2031-03-05", 3)
		if code, out := e.call(supervisor, "POST", "/api/approvals/leave/"+req+"/approve", nil); code != http.StatusOK {
			t.Fatalf("want 200 got %d %v", code, out)
		}
		if got := leaveBalance(e, id); got != -2 {
			t.Errorf("balance = %v want -2", got)
		}
		over := pendingLeave(t, e, id, "2031-04-07", "2031-04-07", 1)
		if code, _ := e.call(supervisor, "POST", "/api/approvals/leave/"+over+"/approve", nil); code != http.StatusConflict {
			t.Errorf("beyond the negative limit: want 409 got %d", code)
		}
	})
	t.Run("an unlimited type approves without a ledger row", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO6", mode: "unlimited"}, 0)
		req := pendingLeave(t, e, id, "2031-03-03", "2031-03-07", 5)
		if code, out := e.call(supervisor, "POST", "/api/approvals/leave/"+req+"/approve", nil); code != http.StatusOK {
			t.Fatalf("want 200 got %d %v", code, out)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM leave_balance_ledgers WHERE leave_type_id = $1::uuid`, id).Scan(&n)
		if n != 0 {
			t.Errorf("unlimited leave must not write the ledger, got %d rows", n)
		}
	})
	t.Run("two approvals racing for one balance cannot overdraw it", func(t *testing.T) {
		id := policyLeaveType(t, e, leaveTypeSpec{code: "UJISALDO7", mode: "accrual"}, 2)
		a := pendingLeave(t, e, id, "2031-05-05", "2031-05-06", 2)
		b := pendingLeave(t, e, id, "2031-06-02", "2031-06-03", 2)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, req := range []string{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i], _ = e.call(supervisor, "POST", "/api/approvals/leave/"+req+"/approve", nil)
			}()
		}
		wg.Wait()
		ok, refused := 0, 0
		for _, c := range codes {
			switch c {
			case http.StatusOK:
				ok++
			case http.StatusConflict:
				refused++
			}
		}
		if ok != 1 || refused != 1 {
			t.Errorf("want one approval and one refusal, got %v", codes)
		}
		if got := leaveBalance(e, id); got != 0 {
			t.Errorf("balance = %v want 0", got)
		}
	})
}

func TestLeaveTypeBalancePolicyIsSavedAndValidated(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM leave_types WHERE code = 'UJIPOLA'`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM leave_types WHERE code = 'UJIPOLA'`) })
	body := map[string]interface{}{"code": "UJIPOLA", "name": "Cuti Pola", "is_paid": true, "max_consecutive_days": 5, "gender": "all",
		"allow_negative": true, "max_negative": 2.5, "balance_mode": "annual_grant"}
	code, out := e.call(admin, "POST", "/api/admin/leave-types", body)
	if code != http.StatusOK {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	var mode string
	var neg bool
	var max float64
	e.db.QueryRow(`SELECT balance_mode, allow_negative, max_negative::float8 FROM leave_types WHERE id = $1::uuid`, id).Scan(&mode, &neg, &max)
	if mode != "annual_grant" || !neg || max != 2.5 {
		t.Errorf("saved %s %v %v", mode, neg, max)
	}
	body["balance_mode"] = "tracked"
	if code, _ := e.call(admin, "PUT", "/api/admin/leave-types/"+id, body); code != http.StatusBadRequest {
		t.Errorf("unknown mode: want 400 got %d", code)
	}
	body["balance_mode"] = "unlimited"
	if code, _ := e.call(admin, "PUT", "/api/admin/leave-types/"+id, body); code != http.StatusBadRequest {
		t.Errorf("unlimited with negative allowed: want 400 got %d", code)
	}
}
