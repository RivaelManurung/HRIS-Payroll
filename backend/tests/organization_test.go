package tests

import (
	"net/http"
	"testing"
)

func cleanOrg(t *testing.T, e *env) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM salary_structures WHERE employee_external_id LIKE 'N-%'`,
		`DELETE FROM supervisor_mappings WHERE employee_external_id LIKE 'N-%'`,
		`DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'N-%'`,
		`UPDATE departments SET parent_id = NULL WHERE name LIKE 'N-%'`,
		`DELETE FROM departments WHERE name LIKE 'N-%'`,
		`DELETE FROM offices WHERE name LIKE 'N-%'`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDepartmentsAndOffices(t *testing.T) {
	e := newEnv(t)
	cleanOrg(t, e)

	t.Run("only organization.manage can write", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Ops"}); code != http.StatusForbidden {
			t.Errorf("finance create: want 403 got %d", code)
		}
		if code, _ := e.call(finance, "GET", "/api/admin/departments", nil); code != http.StatusOK {
			t.Errorf("finance read: want 200 got %d", code)
		}
		if code, _ := e.call(employee, "GET", "/api/admin/offices", nil); code != http.StatusForbidden {
			t.Errorf("employee read: want 403 got %d", code)
		}
	})

	var rootID, childID string
	t.Run("create and duplicate", func(t *testing.T) {
		code, out := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Root", "code": " n-root "})
		if code != http.StatusOK {
			t.Fatalf("create: got %d %v", code, out)
		}
		rootID = out["id"].(string)
		if code, _ := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Root"}); code != http.StatusConflict {
			t.Errorf("duplicate name: want 409 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Other", "code": "N-ROOT"}); code != http.StatusConflict {
			t.Errorf("duplicate code is normalised: want 409 got %d", code)
		}
		_, c := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Child", "parent_id": rootID})
		childID = c["id"].(string)
	})

	t.Run("hierarchy cannot loop", func(t *testing.T) {
		code, _ := e.call(hr, "PUT", "/api/admin/departments/"+rootID, map[string]interface{}{"name": "N-Root", "parent_id": childID})
		if code != http.StatusBadRequest {
			t.Errorf("want 400 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/departments/"+rootID, map[string]interface{}{"name": "N-Root", "parent_id": rootID}); code != http.StatusBadRequest {
			t.Errorf("self parent: want 400 got %d", code)
		}
	})

	t.Run("head must be an active employee", func(t *testing.T) {
		if code, _ := e.call(hr, "PUT", "/api/admin/departments/"+rootID, map[string]interface{}{"name": "N-Root", "head_external_id": "NOPE"}); code != http.StatusBadRequest {
			t.Errorf("want 400 got %d", code)
		}
	})

	t.Run("office create and duplicate", func(t *testing.T) {
		if code, _ := e.call(hr, "POST", "/api/admin/offices", map[string]interface{}{"name": "N-Pusat", "city": "Jakarta"}); code != http.StatusOK {
			t.Errorf("want 200 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/offices", map[string]interface{}{"name": "N-Pusat"}); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
	})
}

func TestEmployeeCreateAndUpdate(t *testing.T) {
	e := newEnv(t)
	cleanOrg(t, e)
	if _, err := e.db.Exec(`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		SELECT uuid_generate_v4(), $1, NULL, 'EMP-SUP-01', 'Andi Atasan', '2020-01-01', 'permanent', 'K/1', TRUE
		WHERE NOT EXISTS (SELECT 1 FROM employee_snapshots WHERE employee_external_id = 'EMP-SUP-01' AND period_id IS NULL)`, companyID); err != nil {
		t.Fatal(err)
	}
	_, dep := e.call(hr, "POST", "/api/admin/departments", map[string]interface{}{"name": "N-Eng"})
	depID := dep["id"].(string)

	body := func(ext string) map[string]interface{} {
		return map[string]interface{}{
			"employee_external_id": ext, "name": "Nina Test", "job_title": "Engineer", "department_id": depID,
			"manager_external_id": "EMP-SUP-01", "join_date": "2026-01-05", "employment_status": "permanent",
			"ptkp_status": "TK/0", "base_salary": 9000000, "work_email": "nina@example.com",
		}
	}

	t.Run("permission and sensitive fields", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", "/api/admin/people", body("N-001")); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		e.grant("Auditor", "employees.manage")
		withBank := body("N-001")
		withBank["bank_account_no"] = "123"
		if code, _ := e.call(auditor, "POST", "/api/admin/people", withBank); code != http.StatusForbidden {
			t.Errorf("manager without employees.sensitive writing bank data: want 403 got %d", code)
		}
	})

	t.Run("validation", func(t *testing.T) {
		bad := []func(m map[string]interface{}){
			func(m map[string]interface{}) { m["employee_external_id"] = "bad id!" },
			func(m map[string]interface{}) { m["base_salary"] = 0 },
			func(m map[string]interface{}) { m["base_salary"] = 1000000000000 },
			func(m map[string]interface{}) { m["ptkp_status"] = "XX/9" },
			func(m map[string]interface{}) { m["employment_status"] = "boss" },
			func(m map[string]interface{}) { m["join_date"] = "05-01-2026" },
			func(m map[string]interface{}) { m["department_id"] = "00000000-0000-0000-0000-000000000000" },
			func(m map[string]interface{}) { m["manager_external_id"] = "NOBODY" },
			func(m map[string]interface{}) { m["work_email"] = "not-an-email" },
		}
		for i, mut := range bad {
			b := body("N-BAD")
			mut(b)
			if code, _ := e.call(hr, "POST", "/api/admin/people", b); code != http.StatusBadRequest {
				t.Errorf("case %d: want 400 got %d", i, code)
			}
		}
	})

	t.Run("create links department, supervisor and salary", func(t *testing.T) {
		if code, out := e.call(hr, "POST", "/api/admin/people", body("N-001")); code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/people", body("N-001")); code != http.StatusConflict {
			t.Errorf("duplicate id: want 409 got %d", code)
		}
		_, d := e.call(hr, "GET", "/api/admin/people/N-001", nil)
		if d["department"] != "N-Eng" || d["supervisor_id"] != "EMP-SUP-01" || d["base_salary"].(float64) != 9000000 {
			t.Errorf("unexpected detail: %v", d)
		}
		_, deps := e.callList(hr, "/api/admin/departments")
		var found bool
		for _, x := range deps {
			if x["name"] == "N-Eng" && x["headcount"].(float64) == 1 && x["base_salary_total"].(float64) == 9000000 {
				found = true
			}
		}
		if !found {
			t.Errorf("department headcount/cost missing: %v", deps)
		}
		if _, deps := e.callList(finance, "/api/admin/departments"); len(deps) == 0 {
			t.Error("finance should read departments")
		} else if deps[0]["base_salary_total"] == nil {
			t.Error("finance has payroll.view so cost is visible")
		}
		if _, deps := e.callList(auditorWithoutPayroll(t, e), "/api/admin/departments"); len(deps) > 0 && deps[0]["base_salary_total"] != nil {
			t.Error("cost must be hidden without payroll.view")
		}
	})

	t.Run("salary change keeps history", func(t *testing.T) {
		code, _ := e.call(hr, "PUT", "/api/admin/people/N-001", map[string]interface{}{"base_salary": 11000000, "salary_effective_date": "2026-06-01"})
		if code != http.StatusOK {
			t.Fatalf("update: got %d", code)
		}
		var n int
		var closed string
		e.db.QueryRow(`SELECT COUNT(*) FROM salary_structures WHERE employee_external_id = 'N-001'`).Scan(&n)
		e.db.QueryRow(`SELECT effective_end_date::text FROM salary_structures WHERE employee_external_id = 'N-001' AND base_salary = 9000000`).Scan(&closed)
		if n != 2 || closed != "2026-05-31" {
			t.Errorf("history rows=%d closed=%s", n, closed)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/people/N-001", map[string]interface{}{"base_salary": 12000000, "salary_effective_date": "2026-03-01"}); code != http.StatusConflict {
			t.Errorf("backdated change: want 409 got %d", code)
		}
	})

	t.Run("update rules", func(t *testing.T) {
		if code, _ := e.call(hr, "PUT", "/api/admin/people/NOPE", map[string]interface{}{"name": "x"}); code != http.StatusNotFound {
			t.Errorf("want 404 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/people/N-001", map[string]interface{}{"manager_external_id": "N-001"}); code != http.StatusBadRequest {
			t.Errorf("self manager: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/people/N-001", map[string]interface{}{"is_active": false, "manager_external_id": ""}); code != http.StatusOK {
			t.Errorf("deactivate: want 200 got %d", code)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM supervisor_mappings WHERE employee_external_id = 'N-001'`).Scan(&n)
		if n != 0 {
			t.Error("clearing the manager must remove the mapping")
		}
	})
}
