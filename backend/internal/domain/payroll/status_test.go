package payroll

import "testing"

func TestCanTransition(t *testing.T) {
	cases := []struct {
		name     string
		from, to PeriodStatus
		want     bool
	}{
		{"draft to calculated", StatusDraft, StatusCalculated, true},
		{"recalculate", StatusCalculated, StatusCalculated, true},
		{"recalculate after review", StatusReviewed, StatusCalculated, true},
		{"review", StatusCalculated, StatusReviewed, true},
		{"approve", StatusReviewed, StatusApproved, true},
		{"return approved", StatusApproved, StatusCalculated, true},
		{"publish", StatusApproved, StatusLocked, true},
		{"mark paid", StatusLocked, StatusPaid, true},

		{"approve without review", StatusCalculated, StatusApproved, false},
		{"review before calculation", StatusDraft, StatusReviewed, false},
		{"publish without approval", StatusReviewed, StatusLocked, false},
		{"publish draft", StatusDraft, StatusLocked, false},
		{"recalculate approved", StatusApproved, StatusCalculated, true},
		{"recalculate locked", StatusLocked, StatusCalculated, false},
		{"recalculate paid", StatusPaid, StatusCalculated, false},
		{"unlock", StatusLocked, StatusApproved, false},
		{"pay before publish", StatusApproved, StatusPaid, false},
		{"unknown from", PeriodStatus("weird"), StatusCalculated, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanTransition(c.from, c.to); got != c.want {
				t.Errorf("CanTransition(%s,%s)=%v want %v", c.from, c.to, got, c.want)
			}
		})
	}
}

func TestIsEditable(t *testing.T) {
	for _, s := range []PeriodStatus{StatusDraft, StatusCalculated, StatusReviewed, StatusApproved} {
		if !s.IsEditable() {
			t.Errorf("%s should be editable", s)
		}
	}
	for _, s := range []PeriodStatus{StatusLocked, StatusPaid} {
		if s.IsEditable() {
			t.Errorf("%s should not be editable", s)
		}
	}
}
