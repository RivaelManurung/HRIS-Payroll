package contract

import (
	"testing"
	"time"
)

func d(s string) *time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return &t
}

var cfg = Limits{PKWTMaxMonths: 60, ProbationMaxMonths: 3}

func TestValidate(t *testing.T) {
	cases := []struct {
		name  string
		kind  Type
		start string
		end   *time.Time
		ok    bool
	}{
		{"pkwt within limit", PKWT, "2026-01-01", d("2027-12-31"), true},
		{"pkwt exactly 5 years", PKWT, "2026-01-01", d("2030-12-31"), true},
		{"pkwt beyond 5 years", PKWT, "2026-01-01", d("2031-01-02"), false},
		{"pkwt needs an end date", PKWT, "2026-01-01", nil, false},
		{"end before start", PKWT, "2026-06-01", d("2026-05-01"), false},
		{"pkwtt has no end date", PKWTT, "2026-01-01", nil, true},
		{"pkwtt with an end date", PKWTT, "2026-01-01", d("2027-01-01"), false},
		{"probation of three months", Probation, "2026-01-01", d("2026-03-31"), true},
		{"probation too long", Probation, "2026-01-01", d("2026-04-15"), false},
		{"intern needs an end", Intern, "2026-01-01", nil, false},
		{"intern with an end", Intern, "2026-01-01", d("2026-06-30"), true},
		{"unknown type", Type("weird"), "2026-01-01", d("2026-06-30"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.kind, *d(c.start), c.end, cfg); (err == nil) != c.ok {
				t.Errorf("err=%v want ok=%v", err, c.ok)
			}
		})
	}
}

func TestOverlaps(t *testing.T) {
	cases := []struct {
		name         string
		aS           string
		aE           *time.Time
		bS           string
		bE           *time.Time
		wantOverlaps bool
	}{
		{"disjoint", "2026-01-01", d("2026-06-30"), "2026-07-01", d("2026-12-31"), false},
		{"touching days overlap", "2026-01-01", d("2026-06-30"), "2026-06-30", d("2026-12-31"), true},
		{"nested", "2026-01-01", d("2026-12-31"), "2026-03-01", d("2026-04-01"), true},
		{"open ended vs later", "2026-01-01", nil, "2027-01-01", d("2027-06-30"), true},
		{"open ended vs earlier", "2026-06-01", nil, "2025-01-01", d("2025-12-31"), false},
		{"two open ended", "2026-01-01", nil, "2027-01-01", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Overlaps(*d(c.aS), c.aE, *d(c.bS), c.bE); got != c.wantOverlaps {
				t.Errorf("got %v want %v", got, c.wantOverlaps)
			}
		})
	}
}

func TestDaysLeft(t *testing.T) {
	today := *d("2026-11-27")
	if got, ok := DaysLeft(d("2026-12-27"), today); !ok || got != 30 {
		t.Errorf("got %d %v", got, ok)
	}
	if got, _ := DaysLeft(d("2026-11-26"), today); got != -1 {
		t.Errorf("expired yesterday: %d", got)
	}
	if _, ok := DaysLeft(nil, today); ok {
		t.Error("an open-ended contract has no days left")
	}
}
