package tests

import (
	"net/http"
	"testing"
)

func TestCompanyProfile(t *testing.T) {
	e := newEnv(t)
	var oldName string
	e.db.QueryRow(`SELECT name FROM companies WHERE id = $1`, companyID).Scan(&oldName)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE companies SET name = $1, address = NULL, city = NULL, phone = NULL, email = NULL, npwp = NULL, website = NULL, legal_name = NULL WHERE id = $2`, oldName, companyID)
	})

	if code, _ := e.call(employee, "GET", "/api/admin/company", nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	if code, _ := e.call(finance, "PUT", "/api/admin/company", map[string]interface{}{"name": "X"}); code != http.StatusForbidden {
		t.Errorf("finance writes: want 403 got %d", code)
	}
	if code, _ := e.call(hr, "PUT", "/api/admin/company", map[string]interface{}{"name": "", "npwp": "12"}); code != http.StatusBadRequest {
		t.Errorf("invalid: want 400 got %d", code)
	}
	good := map[string]interface{}{"name": oldName, "legal_name": "PT Uji Legal", "address": "Jl. Uji 1", "city": "Bandung", "phone": "022-7654321", "email": "Uji@Example.com", "npwp": "01.234.567.8-901.000", "website": "https://uji.example.com"}
	if code, out := e.call(hr, "PUT", "/api/admin/company", good); code != http.StatusOK {
		t.Fatalf("save: %d %v", code, out)
	}
	_, got := e.call(hr, "GET", "/api/admin/company", nil)
	if got["email"] != "uji@example.com" || got["npwp"] != "012345678901000" || got["city"] != "Bandung" {
		t.Errorf("stored profile: %v", got)
	}
	_, pub := e.call(employee, "GET", "/api/company", nil)
	if pub["name"] != oldName {
		t.Errorf("every signed-in user can read the display name: %v", pub)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/templates/offer_letter/preview", map[string]interface{}{"person_type": "none"}); code != http.StatusOK {
		t.Errorf("a letter is generated with the profile: %d", code)
	}
}
