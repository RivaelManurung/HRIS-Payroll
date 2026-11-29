package tests

import (
	"net/http"
	"strings"
	"testing"
)

func seedPerson(t *testing.T, e *env, ext, name, dept string) {
	t.Helper()
	_, err := e.db.Exec(`
		INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, job_title, department,
			join_date, employment_status, ptkp_status, npwp, bank_name, bank_account_no, bank_account_holder, is_active)
		VALUES (uuid_generate_v4(), $1, NULL, $2, $3, 'Staff', $4, '2024-01-01', 'permanent', 'TK/0',
			'11.111.111.1-111.111', 'BCA', '9876543210', $3, TRUE)`, companyID, ext, name, dept)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPeopleListAndMasking(t *testing.T) {
	e := newEnv(t)
	if _, err := e.db.Exec(`DELETE FROM employee_snapshots WHERE period_id IS NULL AND employee_external_id LIKE 'T-%'`); err != nil {
		t.Fatal(err)
	}
	seedPerson(t, e, "T-001", "Tono Test", "Engineering")
	seedPerson(t, e, "T-002", "Tini 50% Test", "Keuangan")

	t.Run("only staff roles can list", func(t *testing.T) {
		for _, a := range []actor{employee, supervisor} {
			if code, _ := e.call(a, "GET", "/api/admin/people", nil); code != http.StatusForbidden {
				t.Errorf("%s: want 403 got %d", a.role, code)
			}
		}
		if code, _ := e.call(finance, "GET", "/api/admin/people", nil); code != http.StatusOK {
			t.Errorf("finance: want 200 got %d", code)
		}
	})

	t.Run("filter by department", func(t *testing.T) {
		_, out := e.call(hr, "GET", "/api/admin/people?department=Keuangan&q=T-", nil)
		items := out["items"].([]interface{})
		if len(items) != 1 || items[0].(map[string]interface{})["employee_external_id"] != "T-002" {
			t.Errorf("unexpected items: %v", items)
		}
	})

	t.Run("search treats percent literally", func(t *testing.T) {
		_, out := e.call(hr, "GET", "/api/admin/people?q=50%25", nil)
		if n := len(out["items"].([]interface{})); n != 1 {
			t.Errorf("want 1 match for literal %%, got %d", n)
		}
		_, out = e.call(hr, "GET", "/api/admin/people?q=%25", nil)
		if n := len(out["items"].([]interface{})); n != 1 {
			t.Errorf("a lone %% must not match everything, got %d", n)
		}
	})

	t.Run("sensitive fields are masked except for HR", func(t *testing.T) {
		_, fin := e.call(finance, "GET", "/api/admin/people/T-001", nil)
		if !strings.Contains(fin["bank_account_no"].(string), "•") || fin["sensitive_visible"] != false {
			t.Errorf("finance must see masked data: %v", fin["bank_account_no"])
		}
		_, hrOut := e.call(hr, "GET", "/api/admin/people/T-001", nil)
		if hrOut["bank_account_no"] != "9876543210" || hrOut["npwp"] != "11.111.111.1-111.111" {
			t.Errorf("hr must see raw data: %v %v", hrOut["bank_account_no"], hrOut["npwp"])
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'VIEW_EMPLOYEE_SENSITIVE' AND entity_id = 'T-001'`).Scan(&n)
		if n == 0 {
			t.Error("viewing unmasked data must be audited")
		}
	})

	t.Run("unknown employee is 404", func(t *testing.T) {
		if code, _ := e.call(hr, "GET", "/api/admin/people/NOPE", nil); code != http.StatusNotFound {
			t.Errorf("want 404 got %d", code)
		}
	})
}
