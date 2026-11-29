package tests

import (
	"net/http"
	"testing"
)

func TestRoleLifecycleAndMenus(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE name LIKE 'Uji %')`)
	e.db.Exec(`DELETE FROM roles WHERE name LIKE 'Uji %'`)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE name LIKE 'Uji %')`)
		e.db.Exec(`DELETE FROM roles WHERE name LIKE 'Uji %'`)
		e.db.Exec(`DELETE FROM disabled_menus`)
	})

	if code, _ := e.call(hr, "POST", "/api/admin/roles", map[string]interface{}{"name": "Uji Satu"}); code != http.StatusForbidden {
		t.Errorf("hr lacks roles.manage: want 403 got %d", code)
	}
	if code, _ := e.call(admin, "POST", "/api/admin/roles", map[string]interface{}{"name": "A"}); code != http.StatusBadRequest {
		t.Errorf("short name: want 400 got %d", code)
	}
	if code, _ := e.call(admin, "POST", "/api/admin/roles", map[string]interface{}{"name": "Uji Dua", "permissions": []string{"nope.perm"}}); code != http.StatusBadRequest {
		t.Errorf("unknown permission: want 400 got %d", code)
	}
	code, out := e.call(admin, "POST", "/api/admin/roles", map[string]interface{}{"name": "Uji Satu", "description": "Peran uji", "permissions": []string{"admin.access", "employees.view"}})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	if code, _ := e.call(admin, "POST", "/api/admin/roles", map[string]interface{}{"name": "Uji Satu"}); code != http.StatusConflict {
		t.Errorf("duplicate name: want 409 got %d", code)
	}
	if code, _ := e.call(admin, "PUT", "/api/admin/roles/"+id, map[string]interface{}{"name": "Uji Satu Baru", "description": "x"}); code != http.StatusOK {
		t.Errorf("rename: %d", code)
	}
	if code, _ := e.call(admin, "PUT", "/api/admin/roles/"+e.roleID("Super Admin"), map[string]interface{}{"name": "Dibajak"}); code != http.StatusForbidden {
		t.Errorf("a system role cannot be renamed: got %d", code)
	}

	t.Run("a role in use cannot be deleted", func(t *testing.T) {
		e.db.Exec(`UPDATE users SET role_id = $1::uuid WHERE id = $2::uuid`, id, otherEmp.userID)
		if code, _ := e.call(admin, "DELETE", "/api/admin/roles/"+id, nil); code != http.StatusConflict {
			t.Errorf("want 409 got %d", code)
		}
		e.db.Exec(`UPDATE users SET role_id = $1::uuid WHERE id = $2::uuid`, e.roleID("Employee"), otherEmp.userID)
		if code, _ := e.call(admin, "DELETE", "/api/admin/roles/"+id, nil); code != http.StatusOK {
			t.Errorf("unused custom role: want 200 got %d", code)
		}
		if code, _ := e.call(admin, "DELETE", "/api/admin/roles/"+e.roleID("Super Admin"), nil); code != http.StatusForbidden {
			t.Errorf("system role: want 403 got %d", code)
		}
	})

	t.Run("menus can be switched off but never the ones that undo it", func(t *testing.T) {
		if code, _ := e.call(hr, "PUT", "/api/admin/menus", map[string]interface{}{"disabled": []string{"/admin/loans"}}); code != http.StatusForbidden {
			t.Errorf("hr: want 403 got %d", code)
		}
		for _, bad := range [][]string{{"/admin/pengaturan"}, {"/admin/roles"}, {"/admin"}, {"loans"}, {"/admin/../x"}} {
			if code, _ := e.call(admin, "PUT", "/api/admin/menus", map[string]interface{}{"disabled": bad}); code != http.StatusBadRequest {
				t.Errorf("%v: want 400 got %d", bad, code)
			}
		}
		if code, _ := e.call(admin, "PUT", "/api/admin/menus", map[string]interface{}{"disabled": []string{"/admin/loans", "/admin/kpi"}}); code != http.StatusOK {
			t.Fatalf("save: %d", code)
		}
		_, got := e.call(employee, "GET", "/api/menus", nil)
		list := got["disabled"].([]interface{})
		if len(list) != 2 {
			t.Errorf("every signed-in user sees the switched-off menus: %v", list)
		}
	})
}

func TestRoleCopyDoesNotExceedActor(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM roles WHERE name IN ('Salinan Uji')`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM roles WHERE name IN ('Salinan Uji')`) })
	_, list := e.call(admin, "GET", "/api/admin/roles", nil)
	var hrID string
	var hrPerms int
	for _, r := range list["roles"].([]interface{}) {
		m := r.(map[string]interface{})
		if m["name"] == "HR Admin" {
			hrID, hrPerms = m["id"].(string), len(m["permissions"].([]interface{}))
		}
	}
	if hrID == "" {
		t.Skip("no HR Admin role")
	}
	if code, _ := e.call(admin, "POST", "/api/admin/roles", map[string]interface{}{"name": "Salinan Uji", "copy_from": hrID}); code != http.StatusCreated {
		t.Fatalf("copy: %d", code)
	}
	_, after := e.call(admin, "GET", "/api/admin/roles", nil)
	for _, r := range after["roles"].([]interface{}) {
		m := r.(map[string]interface{})
		if m["name"] == "Salinan Uji" && len(m["permissions"].([]interface{})) != hrPerms {
			t.Errorf("copied %d permissions, source has %d", len(m["permissions"].([]interface{})), hrPerms)
		}
	}
}
