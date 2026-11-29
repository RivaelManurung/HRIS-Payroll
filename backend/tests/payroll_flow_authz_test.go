package tests

import (
	"net/http"
	"strings"
	"testing"
)

// Only forbidden combinations are asserted so the test never mutates data.
func TestPayrollFlowRoleMatrix(t *testing.T) {
	e := newEnv(t)
	period := "00000000-0000-0000-0000-0000000000aa"
	base := "/api/admin/payroll/periods/" + period

	cases := []struct {
		who    actor
		method string
		path   string
	}{
		{finance, "POST", base + "/calculate"},
		{finance, "POST", "/api/admin/payroll/periods"},
		{finance, "POST", base + "/lock"},
		{finance, "POST", base + "/review"},
		{finance, "POST", "/api/admin/sync/confirm"},
		{hr, "POST", base + "/approve"},
		{hr, "POST", base + "/return"},
		{auditor, "POST", base + "/calculate"},
		{auditor, "POST", base + "/approve"},
		{auditor, "GET", base + "/export-bank"},
		{auditor, "GET", base + "/export-journal"},
		{approver, "GET", base + "/export-bank"},
		{supervisor, "GET", "/api/admin/payroll/periods"},
		{employee, "POST", base + "/approve"},
		{employee, "GET", base + "/items"},
		{hr, "GET", "/api/admin/roles"},
		{finance, "GET", "/api/admin/users"},
	}
	for _, c := range cases {
		t.Run(c.who.role+" "+c.method+" "+strings.TrimPrefix(c.path, "/api/admin/"), func(t *testing.T) {
			if code, _ := e.call(c.who, c.method, c.path, map[string]interface{}{}); code != http.StatusForbidden {
				t.Errorf("want 403, got %d", code)
			}
		})
	}

	t.Run("Finance passes the approve guard", func(t *testing.T) {
		if code, _ := e.call(finance, "POST", base+"/approve", nil); code == http.StatusForbidden {
			t.Errorf("Finance must pass the approve guard")
		}
	})
}
