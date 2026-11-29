package tests

import (
	"net/http"
	"testing"
)

func productBody(over map[string]interface{}) map[string]interface{} {
	b := map[string]interface{}{"name": "Uji Produk", "max_salary_multiple": 2, "max_amount": 0,
		"max_tenor_months": 12, "min_service_months": 0, "method": "FLAT", "rate_bps": 1200}
	for k, v := range over {
		b[k] = v
	}
	return b
}

func TestLoanProductAuthz(t *testing.T) {
	e := newEnv(t)
	resetUjiProducts(t, e)
	cases := []struct {
		who    actor
		method string
		path   string
		body   map[string]interface{}
		want   int
	}{
		{hr, "POST", "/api/admin/loan-products", productBody(nil), http.StatusCreated},
		{finance, "GET", "/api/admin/loan-products", nil, http.StatusOK},
		{finance, "POST", "/api/admin/loan-products", productBody(map[string]interface{}{"name": "Uji Finance"}), http.StatusForbidden},
		{employee, "GET", "/api/admin/loan-products", nil, http.StatusForbidden},
		{employee, "POST", "/api/admin/loan-products", productBody(nil), http.StatusForbidden},
	}
	for i, c := range cases {
		if code, out := e.call(c.who, c.method, c.path, c.body); code != c.want {
			t.Errorf("case %d: want %d got %d %v", i, c.want, code, out)
		}
	}
}

func TestLoanProductValidationAndLifecycle(t *testing.T) {
	e := newEnv(t)
	resetUjiProducts(t, e)
	bad := []map[string]interface{}{
		{"name": ""},
		{"method": "ZZZ"},
		{"method": "NONE", "rate_bps": 500},
		{"rate_bps": 20000},
		{"max_tenor_months": 0},
		{"max_tenor_months": 121},
	}
	for i, b := range bad {
		if code, _ := e.call(hr, "POST", "/api/admin/loan-products", productBody(b)); code != http.StatusBadRequest {
			t.Errorf("bad case %d: want 400 got %d", i, code)
		}
	}
	code, out := e.call(hr, "POST", "/api/admin/loan-products", productBody(nil))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	if code, _ := e.call(hr, "POST", "/api/admin/loan-products", productBody(nil)); code != http.StatusConflict {
		t.Errorf("duplicate name: want 409 got %d", code)
	}
	if code, _ := e.call(hr, "PUT", "/api/admin/loan-products/"+id, productBody(map[string]interface{}{"rate_bps": 900})); code != http.StatusOK {
		t.Errorf("update: got %d", code)
	}
	var bps int
	e.db.QueryRow(`SELECT rate_bps FROM loan_products WHERE id = $1`, id).Scan(&bps)
	if bps != 900 {
		t.Errorf("rate_bps = %d want 900", bps)
	}
	if code, _ := e.call(hr, "PUT", "/api/admin/loan-products/00000000-0000-0000-0000-00000000dead", productBody(nil)); code != http.StatusNotFound {
		t.Errorf("unknown id: want 404 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/loan-products/"+id+"/deactivate", nil); code != http.StatusOK {
		t.Errorf("deactivate: got %d", code)
	}
	var active bool
	e.db.QueryRow(`SELECT is_active FROM loan_products WHERE id = $1`, id).Scan(&active)
	if active {
		t.Error("product still active")
	}
}
