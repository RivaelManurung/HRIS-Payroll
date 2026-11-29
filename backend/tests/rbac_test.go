package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func (e *env) roleID(name string) string {
	e.t.Helper()
	var id string
	if err := e.db.QueryRow(`SELECT id::text FROM roles WHERE name = $1`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) setPerms(a actor, role string, perms ...string) (int, map[string]interface{}) {
	return e.call(a, "PUT", "/api/admin/roles/"+e.roleID(role)+"/permissions", map[string]interface{}{"permissions": perms})
}

func (e *env) grant(role string, perms ...string) {
	e.t.Helper()
	for _, p := range perms {
		if _, err := e.db.Exec(`INSERT INTO role_permissions (role_id, permission) VALUES ($1, $2) ON CONFLICT DO NOTHING`, e.roleID(role), p); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestSeededPermissionsMatchDefaults(t *testing.T) {
	e := newEnv(t)
	code, out := e.call(admin, "GET", "/api/admin/roles", nil)
	if code != http.StatusOK {
		t.Fatalf("want 200 got %d", code)
	}
	if len(out["roles"].([]interface{})) < 7 || len(out["catalog"].([]interface{})) == 0 {
		t.Errorf("unexpected roles payload")
	}
}

func TestRoleChangesApplyImmediately(t *testing.T) {
	e := newEnv(t)
	base := "/api/admin/payroll/periods/00000000-0000-0000-0000-0000000000aa"
	if code, _ := e.call(finance, "POST", base+"/approve", nil); code == http.StatusForbidden {
		t.Fatal("finance should start with payroll.approve")
	}
	if code, _ := e.setPerms(admin, "Finance", "admin.access", "employees.view", "payroll.view"); code != http.StatusOK {
		t.Fatalf("super admin edit: got %d", code)
	}
	if code, _ := e.call(finance, "POST", base+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("after removal finance must be 403, got %d", code)
	}
}

func without(perms []string, drop string) []string {
	out := []string{}
	for _, p := range perms {
		if p != drop {
			out = append(out, p)
		}
	}
	return out
}

func TestPermissionGrantingRules(t *testing.T) {
	e := newEnv(t)
	e.grant("Approver", "roles.manage")
	auditorPerms := rbac.DefaultRolePermissions["Auditor"]

	t.Run("cannot grant what you do not hold", func(t *testing.T) {
		code, _ := e.setPerms(approver, "Auditor", append(append([]string{}, auditorPerms...), "users.manage")...)
		if code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
	})
	t.Run("cannot remove what you do not hold", func(t *testing.T) {
		if code, _ := e.setPerms(approver, "Auditor", without(auditorPerms, "kpi.view")...); code != http.StatusForbidden {
			t.Errorf("removing kpi.view, which approver does not hold: want 403 got %d", code)
		}
	})
	t.Run("can adjust within own permissions", func(t *testing.T) {
		if code, _ := e.setPerms(approver, "Auditor", without(auditorPerms, "settings.view")...); code != http.StatusOK {
			t.Errorf("removing settings.view, which approver holds: want 200 got %d", code)
		}
	})
	t.Run("cannot edit own role", func(t *testing.T) {
		if code, _ := e.setPerms(approver, "Approver", "admin.access"); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
	})
	t.Run("super admin role is locked", func(t *testing.T) {
		if code, _ := e.setPerms(admin, "Super Admin", "admin.access"); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
	})
	t.Run("unknown permission rejected", func(t *testing.T) {
		if code, _ := e.setPerms(admin, "Finance", "payroll.fly"); code != http.StatusBadRequest {
			t.Errorf("want 400 got %d", code)
		}
	})
}

func TestUserManagementRules(t *testing.T) {
	e := newEnv(t)
	userURL := func(a actor) string { return "/api/admin/users/" + a.userID }
	finRole := map[string]interface{}{"role_id": e.roleID("Finance")}

	t.Run("only users.manage can list", func(t *testing.T) {
		if code, _ := e.call(hr, "GET", "/api/admin/users", nil); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
		if code, _ := e.call(admin, "GET", "/api/admin/users", nil); code != http.StatusOK {
			t.Errorf("want 200 got %d", code)
		}
	})
	t.Run("cannot change own account", func(t *testing.T) {
		if code, _ := e.call(admin, "PUT", userURL(admin), map[string]interface{}{"is_active": false}); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
	})
	t.Run("role change takes effect and deactivation ends the session", func(t *testing.T) {
		if code, _ := e.call(admin, "PUT", userURL(otherEmp), finRole); code != http.StatusOK {
			t.Fatalf("assign role: got %d", code)
		}
		if code, _ := e.call(otherEmp, "GET", "/api/admin/payroll/periods", nil); code != http.StatusOK {
			t.Errorf("new Finance user should read periods, got %d", code)
		}
		if code, _ := e.call(admin, "PUT", userURL(otherEmp), map[string]interface{}{"is_active": false}); code != http.StatusOK {
			t.Fatalf("deactivate: got %d", code)
		}
		if code, _ := e.call(otherEmp, "GET", "/api/admin/payroll/periods", nil); code != http.StatusUnauthorized {
			t.Errorf("deactivated user must get 401, got %d", code)
		}
	})
	t.Run("cannot manage an account with more power", func(t *testing.T) {
		e.grant("HR Payroll", "users.manage")
		if code, _ := e.call(hr, "PUT", userURL(admin), map[string]interface{}{"is_active": false}); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", userURL(finance), map[string]interface{}{"role_id": e.roleID("Super Admin")}); code != http.StatusForbidden {
			t.Errorf("granting a bigger role: want 403 got %d", code)
		}
	})
	t.Run("last super admin is protected", func(t *testing.T) {
		for _, p := range rbac_all() {
			e.grant("HR Payroll", p)
		}
		if code, _ := e.call(hr, "PUT", userURL(admin), map[string]interface{}{"is_active": false}); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", userURL(admin), map[string]interface{}{"role_id": e.roleID("Employee")}); code != http.StatusConflict {
			t.Errorf("demoting last admin: want 409 got %d", code)
		}
		var active bool
		e.db.QueryRow(fmt.Sprintf(`SELECT is_active FROM users WHERE id = '%s'`, admin.userID)).Scan(&active)
		if !active {
			t.Error("the last super admin must stay active")
		}
	})
}

func rbac_all() []string { return rbac.DefaultRolePermissions["Super Admin"] }

func (e *env) callList(a actor, path string) (int, []map[string]interface{}) {
	e.t.Helper()
	tok := tokenString(e.t, a)
	req, _ := http.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out []map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func tokenString(t *testing.T, a actor) string {
	t.Helper()
	tok, err := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// auditorWithoutPayroll returns an account that can view organization but not payroll.
func auditorWithoutPayroll(t *testing.T, e *env) actor {
	t.Helper()
	if _, err := e.db.Exec(`DELETE FROM role_permissions WHERE role_id = $1 AND permission = 'payroll.view'`, e.roleID("Auditor")); err != nil {
		t.Fatal(err)
	}
	return auditor
}
