package loan

import (
	"testing"
	"time"
)

func TestSchedule(t *testing.T) {
	cases := []struct {
		principal int64
		n         int
		want      []int64
	}{
		{1_200_000, 4, []int64{300_000, 300_000, 300_000, 300_000}},
		{1_000_000, 3, []int64{333_333, 333_333, 333_334}}, // remainder lands on the last installment
		{500, 1, []int64{500}},
		{10, 3, []int64{3, 3, 4}},
	}
	for _, c := range cases {
		got := Schedule(c.principal, c.n)
		var sum int64
		for _, g := range got {
			sum += g
		}
		if sum != c.principal || len(got) != len(c.want) {
			t.Fatalf("principal %d / %d: got %v", c.principal, c.n, got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("principal %d / %d: got %v want %v", c.principal, c.n, got, c.want)
				break
			}
		}
	}
	if Schedule(1000, 0) != nil || Schedule(0, 3) != nil || Schedule(2, 3) != nil {
		t.Error("invalid inputs must give no schedule")
	}
}

func TestDueMonths(t *testing.T) {
	start := time.Date(2026, time.November, 17, 0, 0, 0, 0, time.UTC)
	got := DueMonths(start, 3)
	want := []string{"2026-11-01", "2026-12-01", "2027-01-01"}
	for i, d := range got {
		if d.Format("2006-01-02") != want[i] {
			t.Errorf("month %d: got %s want %s", i, d.Format("2006-01-02"), want[i])
		}
	}
}

func TestValidate(t *testing.T) {
	limits := Limits{MaxTenorMonths: 24, MaxSalaryMultiple: 3}
	cases := []struct {
		name      string
		principal int64
		tenor     int
		salary    int64
		ok        bool
	}{
		{"within limits", 20_000_000, 12, 10_000_000, true},
		{"at the multiple", 30_000_000, 12, 10_000_000, true},
		{"above multiple", 30_000_001, 12, 10_000_000, false},
		{"tenor too long", 1_000_000, 25, 10_000_000, false},
		{"tenor zero", 1_000_000, 0, 10_000_000, false},
		{"principal zero", 0, 6, 10_000_000, false},
		{"principal smaller than tenor", 2, 3, 10_000_000, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.principal, c.tenor, c.salary, limits); (err == nil) != c.ok {
				t.Errorf("err=%v want ok=%v", err, c.ok)
			}
		})
	}
	if err := Validate(900_000_000, 12, 10_000_000, Limits{MaxTenorMonths: 24}); err != nil {
		t.Errorf("no multiple limit set must allow: %v", err)
	}
}

func TestValidateStart(t *testing.T) {
	today := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	ok := []time.Time{time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)}
	for _, s := range ok {
		if err := ValidateStart(s, today); err != nil {
			t.Errorf("%v rejected: %v", s, err)
		}
	}
	if err := ValidateStart(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC), today); err == nil {
		t.Error("a start month before the current month must be rejected")
	}
}
