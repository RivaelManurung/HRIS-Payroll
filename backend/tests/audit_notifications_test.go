package tests

import (
	"net/http"
	"testing"
)

func TestAuditLogViewAndNotifications(t *testing.T) {
	e := newEnv(t)
	for _, a := range []actor{hr, finance, employee} {
		if code, _ := e.call(a, "GET", "/api/admin/audit-logs", nil); code != http.StatusForbidden {
			t.Errorf("%s: want 403 got %d", a.role, code)
		}
	}
	e.call(admin, "POST", "/api/admin/discipline", map[string]interface{}{})
	code, out := e.call(auditor, "GET", "/api/admin/audit-logs", nil)
	if code != http.StatusOK || out["items"] == nil || out["total"] == nil {
		t.Fatalf("auditor: %d %v", code, out)
	}
	if code, _ := e.call(auditor, "GET", "/api/admin/audit-logs?q=%25&action=NOPE&from=2020-01-01&to=2099-01-01", nil); code != http.StatusOK {
		t.Errorf("filters: got %d", code)
	}

	t.Run("a notification can only be read by its owner", func(t *testing.T) {
		var id string
		e.db.QueryRow(`INSERT INTO notifications (id, user_id, title, message) VALUES (uuid_generate_v4(), $1, 'Uji', 'x') RETURNING id::text`, employee.userID).Scan(&id)
		if code, _ := e.call(otherEmp, "POST", "/api/notifications/"+id+"/read", nil); code != http.StatusNotFound {
			t.Errorf("someone else: want 404 got %d", code)
		}
		if code, _ := e.call(employee, "POST", "/api/notifications/"+id+"/read", nil); code != http.StatusOK {
			t.Errorf("owner: want 200 got %d", code)
		}
		var read bool
		e.db.QueryRow(`SELECT is_read FROM notifications WHERE id = $1::uuid`, id).Scan(&read)
		if !read {
			t.Error("notification not marked read")
		}
		if code, _ := e.call(employee, "POST", "/api/notifications/not-a-uuid/read", nil); code != http.StatusBadRequest {
			t.Errorf("bad id: want 400 got %d", code)
		}
	})
}
