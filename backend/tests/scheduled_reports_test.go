package tests

import (
	"net/http"
	"strings"
	"testing"
)

// Nothing generates or sends scheduled reports yet, so the API must not claim otherwise.
func TestScheduledReportsDoNotPretendToRun(t *testing.T) {
	e := newEnv(t)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM scheduled_reports WHERE name = 'Uji jadwal'`) })
	code, out := e.call(admin, "POST", "/api/admin/reports/scheduled", map[string]interface{}{"name": "Uji jadwal", "recipients": "a@example.com"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	if msg, _ := out["message"].(string); !strings.Contains(msg, "belum aktif") {
		t.Errorf("create must say delivery is not active, got %q", msg)
	}
	id := out["id"].(string)
	code, out = e.call(admin, "POST", "/api/admin/reports/scheduled/"+id+"/run", nil)
	if code != http.StatusNotImplemented {
		t.Fatalf("run: want 501 got %d %v", code, out)
	}
	var lastRun *string
	e.db.QueryRow(`SELECT last_run_at::text FROM scheduled_reports WHERE id = $1`, id).Scan(&lastRun)
	if lastRun != nil {
		t.Errorf("a refused run must not stamp last_run_at (%s)", *lastRun)
	}
}
