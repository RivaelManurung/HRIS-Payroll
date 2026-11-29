package settings

import (
	"strings"
	"testing"
)

func TestDefaultsAreValid(t *testing.T) {
	for _, d := range Definitions {
		if _, err := Validate(d.Key, d.Default); err != nil {
			t.Errorf("%s default invalid: %v", d.Key, err)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		key  string
		in   interface{}
		want interface{}
		ok   bool
	}{
		{"int ok", "payroll.overtime_hourly_divisor", float64(173), 173, true},
		{"int below min", "payroll.overtime_hourly_divisor", float64(10), nil, false},
		{"int above max", "payroll.overtime_hourly_divisor", float64(9999), nil, false},
		{"fraction rejected", "payroll.overtime_hourly_divisor", 173.5, nil, false},
		{"string rejected", "payroll.overtime_hourly_divisor", "173", nil, false},
		{"day in range", "payroll.unpaid_leave_divisor", float64(21), 21, true},
		{"day 0", "payroll.unpaid_leave_divisor", float64(0), nil, false},
		{"day 29", "payroll.unpaid_leave_divisor", float64(32), nil, false},
		{"bool ok", "overtime.saturday_is_rest_day", false, false, true},
		{"bool wrong type", "overtime.saturday_is_rest_day", float64(1), nil, false},
		{"unknown key", "nope", float64(1), nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Validate(c.key, c.in)
			if (err == nil) != c.ok {
				t.Fatalf("err=%v want ok=%v", err, c.ok)
			}
			if c.ok && got != c.want {
				t.Errorf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestDecimal(t *testing.T) {
	if v, err := Validate("payroll.non_npwp_surcharge", 2.5); err != nil || v != 2.5 {
		t.Errorf("2.5%% should pass: %v %v", v, err)
	}
	if _, err := Validate("payroll.non_npwp_surcharge", 2.55555); err == nil {
		t.Error("more than 4 decimals must be rejected")
	}
	if _, err := Validate("payroll.non_npwp_surcharge", 250.0); err == nil {
		t.Error("above max must be rejected")
	}
}

func TestRetiredKeysAreRejected(t *testing.T) {
	for _, key := range []string{
		"bpjs.jht_employee_rate", "bpjs.jp_wage_ceiling", "bpjs.jkk_employer_rate", "loan.max_tenor_months",
		"loan.max_salary_multiple", "payroll.pay_day", "obligations.spt_masa_day",
	} {
		if _, err := Validate(key, float64(10)); err == nil {
			t.Errorf("%s has no consumer and must not be accepted", key)
		}
	}
}

func TestTextDebitAccount(t *testing.T) {
	const key = "payroll.bank_debit_account"
	if v, err := Validate(key, " 1230098765432 "); err != nil || v != "1230098765432" {
		t.Errorf("valid account: %v %v", v, err)
	}
	if v, err := Validate(key, ""); err != nil || v != "" {
		t.Errorf("empty clears the setting: %v %v", v, err)
	}
	for _, bad := range []interface{}{"12-34", "abc", "123", "1234567890123456789012", float64(123)} {
		if _, err := Validate(key, bad); err == nil {
			t.Errorf("%v must be rejected", bad)
		}
	}
}

func TestResolveFallsBackToDefault(t *testing.T) {
	v := Resolve(map[string]interface{}{"payroll.unpaid_leave_divisor": float64(28)})
	if v["payroll.unpaid_leave_divisor"] != 28 || v["payroll.overtime_hourly_divisor"] != 173 {
		t.Errorf("unexpected %v", v)
	}
}

func TestAttendanceGuardSettings(t *testing.T) {
	cfg := Resolve(map[string]any{})
	if cfg["attendance.holiday_clock_policy"] != "reject_unless_overtime_approved" || cfg["attendance.clock_in_window_before_min"] != 120 ||
		cfg["attendance.clock_out_window_after_min"] != 360 || cfg["attendance.min_work_minutes"] != 30 || cfg["attendance.late_grace_min"] != 10 {
		t.Errorf("defaults: %v", cfg)
	}
	if v, err := Validate("attendance.holiday_clock_policy", "allow"); err != nil || v != "allow" {
		t.Errorf("allow: %v %v", v, err)
	}
	for _, bad := range []any{"maybe", "", 3, true} {
		if _, err := Validate("attendance.holiday_clock_policy", bad); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
	if _, err := Validate("attendance.clock_in_window_before_min", 721); err == nil {
		t.Error("window beyond 12 hours must be refused")
	}
	if got := Resolve(map[string]any{"attendance.holiday_clock_policy": "bogus"})["attendance.holiday_clock_policy"]; got != "reject_unless_overtime_approved" {
		t.Errorf("an invalid stored value falls back to the default, got %v", got)
	}
}

func TestLegalCeilings(t *testing.T) {
	cases := []struct {
		key string
		max float64
	}{
		{"loan.max_deduction_percent", 50},
		{"overtime.max_hours_per_day", 4},
		{"overtime.max_hours_per_week", 18},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			if _, err := Validate(c.key, c.max); err != nil {
				t.Errorf("the ceiling itself must be accepted: %v", err)
			}
			if _, err := Validate(c.key, c.max+1); err == nil {
				t.Errorf("above %v must be rejected", c.max)
			}
			if got := Resolve(map[string]any{c.key: c.max + 40})[c.key]; got != c.max {
				t.Errorf("a stored value above the ceiling must read as %v, got %v", c.max, got)
			}
			if got := Resolve(map[string]any{c.key: c.max - 0.5})[c.key]; got != c.max-0.5 {
				t.Errorf("a lower value must be kept, got %v", got)
			}
			if w := Warnings(map[string]any{c.key: c.max + 40}); len(w) != 1 || w[0].Key != c.key {
				t.Errorf("want one warning for %s, got %v", c.key, w)
			}
			if w := Warnings(map[string]any{c.key: c.max}); len(w) != 0 {
				t.Errorf("no warning at the ceiling, got %v", w)
			}
		})
	}
}

func TestUnappliedPolicy(t *testing.T) {
	if v, err := Validate("loan.unapplied_deduction_policy", "carry_forward"); err != nil || v != "carry_forward" {
		t.Errorf("carry_forward must pass: %v %v", v, err)
	}
	if _, err := Validate("loan.unapplied_deduction_policy", "refund"); err == nil {
		t.Error("unknown policy must be rejected")
	}
	if got := Resolve(nil)["loan.unapplied_deduction_policy"]; got != "reject_lock" {
		t.Errorf("default = %v want reject_lock", got)
	}
}

func TestAttendanceEvidenceSettings(t *testing.T) {
	v := Resolve(nil)
	if v["attendance.geofence_policy"] != "flag" || v["attendance.max_gps_accuracy_m"] != 100 || v["attendance.selfie_policy"] != "off" ||
		v["attendance.max_devices"] != 2 || v["attendance.evidence_retention_days"] != 90 {
		t.Errorf("defaults: %v", v)
	}
	notice, _ := v["attendance.evidence_notice"].(string)
	for _, word := range []string{"lokasi", "selfie", "dihapus", "hak"} {
		if !strings.Contains(strings.ToLower(notice), word) {
			t.Errorf("the default notice must mention %q", word)
		}
	}
	for _, c := range []struct {
		key string
		bad any
	}{
		{"attendance.geofence_policy", "block"},
		{"attendance.max_gps_accuracy_m", 5},
		{"attendance.evidence_retention_days", 3},
		{"attendance.evidence_retention_days", 731},
		{"attendance.selfie_policy", true},
		{"attendance.evidence_notice", "terlalu pendek"},
		{"attendance.max_devices", 0},
	} {
		if _, err := Validate(c.key, c.bad); err == nil {
			t.Errorf("%s=%v must be rejected", c.key, c.bad)
		}
	}
	if got, err := Validate("attendance.evidence_notice", "  "+strings.Repeat("a", 60)+"  "); err != nil || got != strings.Repeat("a", 60) {
		t.Errorf("a valid notice is trimmed: %v %v", got, err)
	}
}
