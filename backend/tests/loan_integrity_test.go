package tests

import (
	"net/http"
	"testing"
)

func payLoan(e *env, a actor, id string, amount int64, key string) (int, map[string]interface{}) {
	return e.call(a, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": amount, "idempotency_key": key, "channel": "cash"})
}

// FIN-01: two different manual payments on one date must both reach the ledger.
func TestSameDayManualPaymentsAreBothRecorded(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	if code, out := payLoan(e, finance, id, 500000, "same-day-1"); code != http.StatusOK {
		t.Fatalf("first: %d %v", code, out)
	}
	if code, out := payLoan(e, finance, id, 300000, "same-day-2"); code != http.StatusOK {
		t.Fatalf("second: %d %v", code, out)
	}
	var got int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND kind = 'payment' AND idempotency_key LIKE 'same-day-%'`, id).Scan(&got)
	if got != 800000 {
		t.Errorf("ledger holds %d of the 800000 paid", got)
	}
}

// FIN-01: a payoff after a same-day payment closes the loan with the whole principal on the ledger.
func TestPayoffAfterSameDayPaymentBalancesLedger(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	if code, out := payLoan(e, finance, id, 1500000, "before-payoff"); code != http.StatusOK {
		t.Fatalf("payment: %d %v", code, out)
	}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", map[string]interface{}{"idempotency_key": "payoff-1"}); code != http.StatusOK {
		t.Fatalf("payoff: %d %v", code, out)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM loans WHERE id = $1`, id).Scan(&status)
	var principal int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND component = 'principal' AND kind IN ('payment', 'prepayment', 'writeoff')`, id).Scan(&principal)
	if status != "paid_off" || principal != 12000000 {
		t.Errorf("status %q, principal on ledger %d want 12000000", status, principal)
	}
}

func TestPayoffWithDiscountKeepsWaiverAndPaymentRows(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	e.db.Exec(`UPDATE loans SET rules_snapshot = rules_snapshot || '{"payoff_discount_max_pct": 100}'::jsonb WHERE id = $1`, id)
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", map[string]interface{}{"idempotency_key": "disc-1", "discount": 400000}); code != http.StatusOK {
		t.Fatalf("payoff: %d %v", code, out)
	}
	var waived, paidInterest int64
	e.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1 AND kind = 'waiver'`, id).Scan(&waived)
	paidInterest = ledgerSum(e, id, "payment", "interest")
	if waived != 400000 || paidInterest != 240000+1200000-400000 {
		t.Errorf("waived %d paid interest %d", waived, paidInterest)
	}
}

// FIN-25: replaying a key is fine when identical and refused when the payload differs.
func TestPaymentKeyReplayRules(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	if code, _ := payLoan(e, finance, id, 500000, "replay"); code != http.StatusOK {
		t.Fatal("first payment failed")
	}
	if code, _ := payLoan(e, finance, id, 500000, "replay"); code != http.StatusOK {
		t.Errorf("identical replay: want 200 got %d", code)
	}
	if code, _ := payLoan(e, finance, id, 600000, "replay"); code != http.StatusConflict {
		t.Errorf("same key, other amount: want 409 got %d", code)
	}
	if got := ledgerSum(e, id, "payment", "interest"); got != 240000+500000 {
		t.Errorf("interest paid = %d", got)
	}
}

func TestPayoffReplayAfterSuccessIsIdempotent(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	body := map[string]interface{}{"idempotency_key": "payoff-replay"}
	if code, out := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", body); code != http.StatusOK {
		t.Fatalf("payoff: %d %v", code, out)
	}
	before := ledgerSum(e, id, "payment", "principal")
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/payoff", body); code != http.StatusOK {
		t.Errorf("replay: want 200 got %d", code)
	}
	if ledgerSum(e, id, "payment", "principal") != before {
		t.Error("replay wrote again")
	}
}

func TestBackdatedPaymentIntoLockedPeriodRefused(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	e.db.Exec(`UPDATE payroll_periods SET status = 'locked', locked_at = CURRENT_TIMESTAMP, start_date = '2025-03-01', end_date = '2025-03-31' WHERE id = $1`, inputPeriod)
	defer e.db.Exec(`UPDATE payroll_periods SET status = 'draft', locked_at = NULL, start_date = '2031-11-01', end_date = '2031-11-30' WHERE id = $1`, inputPeriod)
	code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": 1000, "idempotency_key": "old", "date": "2025-03-15", "channel": "cash"})
	if code != http.StatusBadRequest {
		t.Errorf("want 400 got %d", code)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM loan_ledger WHERE loan_id = $1 AND idempotency_key = 'old'`, id).Scan(&n)
	if n != 0 {
		t.Error("back-dated payment was written")
	}
	if code, _ := e.call(finance, "POST", "/api/admin/loans/"+id+"/payments", map[string]interface{}{"amount": 1000, "idempotency_key": "ok", "date": "2025-04-15", "channel": "cash"}); code != http.StatusOK {
		t.Errorf("past date outside locked periods: want 200 got %d", code)
	}
}
