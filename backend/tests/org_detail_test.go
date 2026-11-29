package tests

import (
	"net/http"
	"testing"
)

func TestOrganizationDetail(t *testing.T) {
	e := newEnv(t)
	var dept string
	e.db.QueryRow(`SELECT id::text FROM departments WHERE company_id = $1 LIMIT 1`, companyID).Scan(&dept)
	if dept == "" {
		t.Skip("no department")
	}
	if code, _ := e.call(employee, "GET", "/api/admin/organization/department/"+dept, nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	code, out := e.call(hr, "GET", "/api/admin/organization/department/"+dept, nil)
	if code != http.StatusOK || out["employees"] == nil || out["positions"] == nil || out["info"] == nil {
		t.Fatalf("hr: %d %v", code, out)
	}
	if code, _ := e.call(hr, "GET", "/api/admin/organization/department/00000000-0000-0000-0000-000000000000", nil); code != http.StatusNotFound {
		t.Errorf("unknown: want 404 got %d", code)
	}
	if code, _ := e.call(hr, "GET", "/api/admin/organization/team/"+dept, nil); code != http.StatusNotFound {
		t.Errorf("unknown kind: want 404 got %d", code)
	}
	// Salaries are visible only with payroll access.
	_, byAuditor := e.call(auditor, "GET", "/api/admin/organization/department/"+dept, nil)
	if byAuditor["show_salary"] != true {
		t.Errorf("auditor holds payroll.view: %v", byAuditor["show_salary"])
	}
	var officeID string
	e.db.QueryRow(`SELECT id::text FROM offices WHERE company_id = $1 LIMIT 1`, companyID).Scan(&officeID)
	if officeID != "" {
		if code, _ := e.call(hr, "GET", "/api/admin/organization/office/"+officeID, nil); code != http.StatusOK {
			t.Errorf("office detail: got %d", code)
		}
	}
}
