package tax

import (
	"math"
	"testing"
)

var seedOccupational = OccupationalRule{Rate: 0.05, MonthlyCap: 500000, AnnualCap: 6000000}

// legacyEngine is the December reconciliation formula as it was hardcoded before the rule became versioned.
func legacyEngine(gross int64) int64 {
	v := int64(math.Round(float64(gross) * 0.05))
	if v > 6000000 {
		v = 6000000
	}
	return v
}

// legacyBupot is the bukti potong formula as it was hardcoded (truncating, capped per month).
func legacyBupot(gross int64, months int) int64 {
	v := int64(float64(gross) * 0.05)
	if m := int64(months) * 500000; v > m {
		v = m
	}
	return v
}

func TestOccupationalDeductionMatchesEngineFormulaForAFullYear(t *testing.T) {
	for _, gross := range []int64{0, 1, 9_999_999, 60_000_000, 119_999_999, 120_000_000, 120_000_010, 150_000_000, 999_999_999_999} {
		if got, want := seedOccupational.Deduction(gross, 12), legacyEngine(gross); got != want {
			t.Errorf("gross %d: shared rule %d, engine formula %d", gross, got, want)
		}
	}
}

func TestOccupationalDeductionMatchesBupotFormulaWhereRoundingAgrees(t *testing.T) {
	for months := 1; months <= 12; months++ {
		for _, gross := range []int64{1_000_000 * int64(months), 8_000_000 * int64(months), 20_000_000 * int64(months), 100_000_000} {
			if gross%20 >= 10 {
				continue // rounding half up vs truncation differs by at most Rp 1 here; see TestOccupationalRoundingIsHalfUp
			}
			if got, want := seedOccupational.Deduction(gross, months), legacyBupot(gross, months); got != want {
				t.Errorf("%d months, gross %d: shared rule %d, bupot formula %d", months, gross, got, want)
			}
		}
	}
}

func TestOccupationalRoundingIsHalfUp(t *testing.T) {
	if got := seedOccupational.Deduction(10_000_010, 12); got != 500001 {
		t.Errorf("5%% of 10,000,010 is 500,000.5 and rounds to 500,001, got %d", got)
	}
}

func TestOccupationalCapIsTheSmallerOfAnnualAndMonthsTimesMonthly(t *testing.T) {
	r := OccupationalRule{Rate: 0.05, MonthlyCap: 500000, AnnualCap: 4_000_000}
	if got := r.Deduction(1_000_000_000, 12); got != 4_000_000 {
		t.Errorf("annual cap: got %d", got)
	}
	if got := r.Deduction(1_000_000_000, 3); got != 1_500_000 {
		t.Errorf("3 months of the monthly cap: got %d", got)
	}
}

func TestOccupationalRuleValidity(t *testing.T) {
	for name, r := range map[string]OccupationalRule{
		"zero": {}, "negative rate": {Rate: -0.1, MonthlyCap: 1, AnnualCap: 1}, "rate above 1": {Rate: 1.5, MonthlyCap: 1, AnnualCap: 1},
		"no monthly cap": {Rate: 0.05, AnnualCap: 1}, "no annual cap": {Rate: 0.05, MonthlyCap: 1},
	} {
		if r.Valid() {
			t.Errorf("%s must be invalid", name)
		}
	}
	if !seedOccupational.Valid() {
		t.Error("the statutory seed must be valid")
	}
}
