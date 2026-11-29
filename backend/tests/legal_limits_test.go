package tests

import (
	"net/http"
	"strings"
	"testing"
)

func setStoredSetting(e *env, key, jsonValue string) {
	e.db.Exec(`INSERT INTO company_settings (company_id, key, value) VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (company_id, key) DO UPDATE SET value = EXCLUDED.value`, companyID, key, jsonValue)
}

func TestLegalCeilingsRejectedOnWriteAndCutOnRead(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM company_settings`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings`) })

	for key, over := range map[string]float64{"loan.max_deduction_percent": 51, "overtime.max_hours_per_day": 5, "overtime.max_hours_per_week": 19} {
		if code, _ := e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{key: over}}); code != http.StatusBadRequest {
			t.Errorf("%s=%v: want 400 got %d", key, over, code)
		}
	}

	// A value stored before the ceiling existed is read as the ceiling and flagged on the settings page.
	setStoredSetting(e, "loan.max_deduction_percent", "80")
	_, out := e.call(hr, "GET", "/api/admin/settings", nil)
	if got := out["values"].(map[string]interface{})["loan.max_deduction_percent"].(float64); got != 50 {
		t.Errorf("stored 80 must read as 50, got %v", got)
	}
	warnings, _ := out["warnings"].([]interface{})
	if len(warnings) != 1 || !strings.Contains(warnings[0].(map[string]interface{})["message"].(string), "50") {
		t.Errorf("want one warning naming the ceiling, got %v", out["warnings"])
	}
}

func TestOvertimeRequestLimits(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM company_settings`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings`) })
	submit := func(date string, hours float64) (int, map[string]interface{}) {
		return e.call(employee, "POST", "/api/portal/requests", map[string]interface{}{"type": "overtime", "hours": hours, "request_date": date, "reason": "uji"})
	}
	// 2031-11-17 is a Monday; the week runs to Sunday 2031-11-23.
	if code, out := submit("2031-11-17", 4); code != http.StatusCreated {
		t.Fatalf("4 hours on a workday is allowed: %d %v", code, out)
	}
	if code, out := submit("2031-11-17", 1); code != http.StatusBadRequest {
		t.Errorf("a fifth hour on the same day: want 400 got %d %v", code, out)
	}
	for _, d := range []string{"2031-11-18", "2031-11-19", "2031-11-20"} {
		if code, out := submit(d, 4); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", d, code, out)
		}
	}
	if code, out := submit("2031-11-21", 3); code != http.StatusBadRequest {
		t.Errorf("19 hours in the week: want 400 got %d %v", code, out)
	}
	if code, out := submit("2031-11-21", 2); code != http.StatusCreated {
		t.Errorf("exactly 18 hours in the week is allowed: %d %v", code, out)
	}
	if code, out := submit("2031-11-24", 4); code != http.StatusCreated {
		t.Errorf("the next week starts at zero: %d %v", code, out)
	}
	if code, out := submit("2031-11-23", 8); code != http.StatusCreated {
		t.Errorf("Sunday overtime is outside the limits (PP 35 Pasal 26(2)): %d %v", code, out)
	}

	t.Run("a stored setting above the law cannot raise the limit", func(t *testing.T) {
		e.db.Exec(`DELETE FROM employee_requests`)
		setStoredSetting(e, "overtime.max_hours_per_day", "9")
		if code, out := submit("2031-12-02", 5); code != http.StatusBadRequest {
			t.Errorf("5 hours: want 400 got %d %v", code, out)
		}
	})
	t.Run("a stricter setting applies", func(t *testing.T) {
		e.db.Exec(`DELETE FROM employee_requests`)
		setStoredSetting(e, "overtime.max_hours_per_day", "2")
		if code, _ := submit("2031-12-02", 3); code != http.StatusBadRequest {
			t.Errorf("3 hours with a 2 hour limit: want 400 got %d", code)
		}
	})
}
