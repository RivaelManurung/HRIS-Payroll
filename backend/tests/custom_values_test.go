package tests

import (
	"net/http"
	"testing"
)

func TestCustomFieldsPerPage(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM custom_field_values`)
	e.db.Exec(`DELETE FROM custom_field_defs WHERE entity <> 'employee'`)
	e.db.Exec(`DELETE FROM candidates`)

	def := func(entity, key string, extra map[string]interface{}) int {
		body := map[string]interface{}{"entity": entity, "key": key, "label": key, "field_type": "text"}
		for k, v := range extra {
			body[k] = v
		}
		code, _ := e.call(admin, "POST", "/api/admin/custom-fields", body)
		return code
	}

	t.Run("definitions belong to one page", func(t *testing.T) {
		if def("candidate", "linkedin", nil) != http.StatusCreated {
			t.Fatal("create")
		}
		if def("candidate", "linkedin", nil) != http.StatusConflict {
			t.Error("same key on the same page: want 409")
		}
		if def("loan", "linkedin", nil) != http.StatusCreated {
			t.Error("same key on another page is allowed")
		}
		if def("nope", "x", nil) != http.StatusBadRequest {
			t.Error("unknown page: want 400")
		}
		_, list := e.callList(admin, "/api/admin/custom-fields?entity=candidate")
		if len(list) != 1 {
			t.Errorf("candidate fields = %d", len(list))
		}
		if code, _ := e.callList(finance, "/api/admin/custom-fields?entity=candidate"); code != http.StatusOK {
			// finance holds recruitment.view
			t.Errorf("finance: want 200 got %d", code)
		}
		if code, _ := e.callList(employee, "/api/admin/custom-fields?entity=candidate"); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/custom-fields", map[string]interface{}{"entity": "candidate", "key": "x1", "label": "X", "field_type": "text"}); code != http.StatusCreated {
			t.Errorf("hr manages fields: got %d", code)
		}
	})

	t.Run("values are validated and guarded by the page's permissions", func(t *testing.T) {
		def("candidate", "level", map[string]interface{}{"field_type": "select", "options": []string{"junior", "senior"}, "is_required": true})
		_, ca := e.call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Uji", "email": "uji@example.com"})
		path := "/api/admin/custom-values/candidate/" + ca["id"].(string)
		if code, _ := e.call(hr, "PUT", path, map[string]interface{}{"values": map[string]interface{}{"level": "lead"}}); code != http.StatusBadRequest {
			t.Errorf("invalid option: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", path, map[string]interface{}{"values": map[string]interface{}{"linkedin": "in/uji"}}); code != http.StatusBadRequest {
			t.Errorf("missing required field: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", path, map[string]interface{}{"values": map[string]interface{}{"level": "senior", "linkedin": "in/uji"}}); code != http.StatusOK {
			t.Fatalf("save: %d", code)
		}
		if code, _ := e.call(finance, "PUT", path, map[string]interface{}{"values": map[string]interface{}{"level": "junior"}}); code != http.StatusForbidden {
			t.Errorf("finance cannot edit: got %d", code)
		}
		if code, _ := e.call(employee, "GET", path, nil); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
		_, got := e.call(finance, "GET", path, nil)
		if v := got["values"].(map[string]interface{}); v["level"] != "senior" {
			t.Errorf("values = %v", v)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/custom-values/candidate/00000000-0000-0000-0000-000000000000", nil); code != http.StatusNotFound {
			t.Errorf("unknown record: want 404 got %d", code)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/custom-values/employee/x", nil); code != http.StatusNotFound {
			t.Errorf("employees use the profile endpoint: want 404 got %d", code)
		}
	})
}
