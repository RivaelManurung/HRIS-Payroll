package rbac

import (
	"sort"
	"testing"
)

func TestCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Catalog {
		if p.Key == "" || p.Label == "" || p.Group == "" {
			t.Errorf("incomplete catalog entry: %+v", p)
		}
		if seen[p.Key] {
			t.Errorf("duplicate permission %s", p.Key)
		}
		seen[p.Key] = true
	}
	for role, perms := range DefaultRolePermissions {
		for _, p := range perms {
			if !IsValid(p) {
				t.Errorf("%s default includes unknown permission %s", role, p)
			}
		}
	}
}

func TestSuperAdminHasEverything(t *testing.T) {
	got := DefaultRolePermissions["Super Admin"]
	if len(got) != len(Catalog) {
		t.Errorf("Super Admin has %d permissions, catalog has %d", len(got), len(Catalog))
	}
}

func TestDiff(t *testing.T) {
	added, removed := Diff([]string{"a", "b"}, []string{"b", "c", "d"})
	sort.Strings(added)
	sort.Strings(removed)
	if len(added) != 2 || added[0] != "c" || added[1] != "d" || len(removed) != 1 || removed[0] != "a" {
		t.Errorf("added=%v removed=%v", added, removed)
	}
}

func TestMissingFrom(t *testing.T) {
	held := SetOf([]string{"payroll.view", "payroll.manage"})
	if m := MissingFrom(held, []string{"payroll.view"}); len(m) != 0 {
		t.Errorf("unexpected missing %v", m)
	}
	if m := MissingFrom(held, []string{"payroll.view", "roles.manage"}); len(m) != 1 || m[0] != "roles.manage" {
		t.Errorf("missing=%v", m)
	}
}

func TestMenuKeys(t *testing.T) {
	for _, ok := range []string{"/admin/loans", "/admin/recruitment/pipeline", "/portal/attendance", "/admin/meja-saya"} {
		if !ValidMenuKey(ok) {
			t.Errorf("%s should be a valid menu key", ok)
		}
	}
	for _, bad := range []string{"", "admin/loans", "/admin/../etc", "/other/x", "/admin/Loans", "/admin/loans?x=1", "/admin//loans", "javascript:1"} {
		if ValidMenuKey(bad) {
			t.Errorf("%q must be refused", bad)
		}
	}
	for _, locked := range []string{"/admin", "/portal", "/admin/pengaturan", "/admin/roles"} {
		if !IsProtectedMenu(locked) {
			t.Errorf("%s must be protected so nobody can lock themselves out", locked)
		}
	}
	if IsProtectedMenu("/admin/loans") {
		t.Error("ordinary menus can be switched off")
	}
}

func TestValidRoleName(t *testing.T) {
	if ValidateRoleName("Kepala Divisi Engineering") != nil {
		t.Error("a normal role name must pass")
	}
	for _, bad := range []string{"", "  ", "A", string(make([]byte, 61))} {
		if ValidateRoleName(bad) == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
