package loan

import (
	"testing"
	"time"
)

func flatSchedule() []Row {
	return BuildSchedule(12_000_000, 12, MethodFlat, 1200, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
}

func TestAllocateInterestFirst(t *testing.T) {
	cases := []struct {
		oi, op, amt, wi, wp, we int64
	}{
		{300, 1000, 200, 200, 0, 0},
		{300, 1000, 1500, 300, 1000, 200},
		{0, 1000, 400, 0, 400, 0},
	}
	for _, c := range cases {
		i, p, e := Allocate(c.oi, c.op, c.amt)
		if i != c.wi || p != c.wp || e != c.we {
			t.Errorf("Allocate(%d,%d,%d) = (%d,%d,%d), want (%d,%d,%d)", c.oi, c.op, c.amt, i, p, e, c.wi, c.wp, c.we)
		}
	}
}

func TestSummarizeArrears(t *testing.T) {
	s := Summarize(flatSchedule(), 2_000_000, 240_000, time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))
	if s.Arrears != 1_120_000 {
		t.Errorf("Arrears = %d", s.Arrears)
	}
	if s.OutstandingPrincipal != 10_000_000 {
		t.Errorf("OutstandingPrincipal = %d", s.OutstandingPrincipal)
	}
	if s.OutstandingInterest != 1_200_000 {
		t.Errorf("OutstandingInterest = %d", s.OutstandingInterest)
	}
	if s.PrincipalTotal != 12_000_000 || s.InterestTotal != 1_440_000 {
		t.Errorf("totals = %d/%d", s.PrincipalTotal, s.InterestTotal)
	}
}

func TestSummarizeNoArrearsWhenPaidAhead(t *testing.T) {
	s := Summarize(flatSchedule(), 3_000_000, 360_000, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if s.Arrears != 0 {
		t.Errorf("Arrears = %d, want 0", s.Arrears)
	}
}

func TestSummarizeNextDue(t *testing.T) {
	s := Summarize(flatSchedule(), 2_000_000, 240_000, time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))
	want := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if s.NextDue == nil || !s.NextDue.Equal(want) {
		t.Errorf("NextDue = %v, want %v", s.NextDue, want)
	}
}

func TestSummarizeFullyPaidHasNoNextDue(t *testing.T) {
	s := Summarize(flatSchedule(), 12_000_000, 1_440_000, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if s.NextDue != nil || s.Arrears != 0 {
		t.Errorf("got NextDue=%v Arrears=%d", s.NextDue, s.Arrears)
	}
}
