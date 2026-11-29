package offboarding

import (
	"testing"
	"time"
)

func TestCanComplete(t *testing.T) {
	cases := []struct {
		name                    string
		open, loansLeft, admins int
		isAdminAccount          bool
		ok                      bool
	}{
		{"everything done", 0, 0, 2, false, true},
		{"tasks still open", 2, 0, 2, false, false},
		{"loan still scheduled", 0, 3, 2, false, false},
		{"last super admin account", 0, 0, 1, true, false},
		{"one of several super admins", 0, 0, 2, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CanComplete(c.open, c.loansLeft, c.isAdminAccount, c.admins)
			if (err == nil) != c.ok {
				t.Errorf("err=%v want ok=%v", err, c.ok)
			}
		})
	}
}

func TestLeavePayout(t *testing.T) {
	if got := LeavePayout(10_500_000, 21, 4); got != 2_000_000 {
		t.Errorf("4 days at 10.500.000/21 = %d", got)
	}
	if got := LeavePayout(10_000_000, 21, 0); got != 0 {
		t.Errorf("no balance: %d", got)
	}
	if got := LeavePayout(10_000_000, 21, -2); got != 0 {
		t.Errorf("a negative balance pays nothing: %d", got)
	}
	if got := LeavePayout(10_000_000, 0, 3); got != 0 {
		t.Errorf("no divisor: %d", got)
	}
}

func TestCalculateSeverancePP35(t *testing.T) {
	wage := int64(10_000_000)
	join := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) // 4 years service

	t.Run("Resignation gives 0 UP, 0 UPMK, only UPH", func(t *testing.T) {
		res := CalculateSeverance(wage, join, last, "resign", 5, 21)
		if res.UPAmount != 0 {
			t.Errorf("resign UP want 0 got %d", res.UPAmount)
		}
		if res.UPMKAmount != 0 {
			t.Errorf("resign UPMK want 0 got %d", res.UPMKAmount)
		}
		if res.UPHAmount == 0 {
			t.Errorf("resign UPH want > 0 got %d", res.UPHAmount)
		}
	})

	t.Run("Termination with SP3 gives 0.5x UP, 1x UPMK, and UPH", func(t *testing.T) {
		res := CalculateSeverance(wage, join, last, "termination", 0, 21)
		// 4 years service: UPStandard = 5 months (wage*5 = 50jt), 0.5x = 25jt
		// UPMK: 4 years = 2 months (wage*2 = 20jt), 1x = 20jt
		// Total = 45jt
		if res.UPAmount != 25_000_000 {
			t.Errorf("SP3 UP want 25jt got %d", res.UPAmount)
		}
		if res.UPMKAmount != 20_000_000 {
			t.Errorf("SP3 UPMK want 20jt got %d", res.UPMKAmount)
		}
		if res.TotalSeverance != 45_000_000 {
			t.Errorf("SP3 Total want 45jt got %d", res.TotalSeverance)
		}
	})

	t.Run("Contract end gives PKWT compensation", func(t *testing.T) {
		joinPKWT := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
		lastPKWT := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) // 12 months
		res := CalculateSeverance(wage, joinPKWT, lastPKWT, "contract_end", 0, 21)
		if res.CompensationAmount != wage {
			t.Errorf("12 months PKWT compensation want %d got %d", wage, res.CompensationAmount)
		}
	})
}
