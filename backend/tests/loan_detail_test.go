package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

// list2 reads an endpoint that answers with a bare JSON array.
func (e *env) list2(a actor, path string, out *[]map[string]interface{}) (int, string) {
	e.t.Helper()
	tok, _ := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	req, _ := http.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	_ = json.Unmarshal(w.Body.Bytes(), out)
	return w.Code, w.Body.String()
}

func pastDueFlatLoan(t *testing.T, e *env) (id, pid string) {
	t.Helper()
	setupInputs(t, e)
	resetUjiProducts(t, e)
	pid = newProduct(t, e, map[string]interface{}{"max_salary_multiple": 0})
	code, out := e.createLoan(loanBody(pid, 12000000, 12))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id = out["id"].(string)
	// All twelve installments fall in 2025, so every one is due today.
	e.db.Exec(`UPDATE loan_installments SET due_month = make_date(2025, seq, 1) WHERE loan_id = $1`, id)
	e.db.Exec(`INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date) VALUES
		($1, 'payment', 'principal', 2000000, '2025-02-28'), ($1, 'payment', 'interest', 240000, '2025-02-28')`, id)
	return id, pid
}

func TestLoanDetailSummaryFromLedger(t *testing.T) {
	e := newEnv(t)
	id, _ := pastDueFlatLoan(t, e)
	code, out := e.call(hr, "GET", "/api/admin/loans/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("detail: %d %v", code, out)
	}
	sum := out["summary"].(map[string]interface{})
	if sum["arrears"].(float64) != 11200000 || sum["outstanding_principal"].(float64) != 10000000 || sum["paid_interest"].(float64) != 240000 {
		t.Errorf("summary = %v", sum)
	}
	if sum["next_due"] != "2025-03-01" {
		t.Errorf("next_due = %v", sum["next_due"])
	}
	if n := len(out["ledger"].([]interface{})); n != 3 { // disbursement + two payments
		t.Errorf("ledger rows = %d want 3", n)
	}
	if out["rules"].(map[string]interface{})["method"] != "FLAT" {
		t.Errorf("rules = %v", out["rules"])
	}
	loanRow := out["loan"].(map[string]interface{})
	if loanRow["arrears"].(float64) != 11200000 || loanRow["outstanding_principal"].(float64) != 10000000 {
		t.Errorf("list-style fields differ from the summary: %v", loanRow)
	}
}

func TestLoanDetailUnknown404(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.call(hr, "GET", "/api/admin/loans/00000000-0000-0000-0000-00000000dead", nil); code != http.StatusNotFound {
		t.Errorf("want 404 got %d", code)
	}
}

func TestLoanListFiltersAndBalances(t *testing.T) {
	e := newEnv(t)
	id, pid := pastDueFlatLoan(t, e)
	other := newProduct(t, e, map[string]interface{}{"name": "Uji Lain"})
	find := func(path string) map[string]interface{} {
		t.Helper()
		var out []map[string]interface{}
		code, res := e.list2(hr, path, &out)
		if code != http.StatusOK {
			t.Fatalf("list %s: %d %v", path, code, res)
		}
		for _, l := range out {
			if l["id"] == id {
				return l
			}
		}
		return nil
	}
	row := find("/api/admin/loans?product_id=" + pid)
	if row == nil || row["arrears"].(float64) != 11200000 || row["product_name"] != "Uji Produk" {
		t.Fatalf("filtered row = %v", row)
	}
	if find("/api/admin/loans?product_id="+other) != nil {
		t.Error("loan listed under the wrong product")
	}
	if find("/api/admin/loans?status=closed&product_id="+pid) != nil {
		t.Error("active loan listed under status=closed")
	}
}
