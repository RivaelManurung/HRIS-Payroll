package payroll_test

import (
	"errors"
	"strings"
	"testing"

	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/tax"
)

func TestMissingTERTierFailsLoudly(t *testing.T) {
	rules := getTestRules()
	rules.TERTiers["A"] = rules.TERTiers["A"][:3] // tiers stop at 7,500,000
	in := payroll.EmployeeInput{EmployeeExternalID: "E-1", Name: "Budi Celah", PTKPStatus: "TK/0", HasNPWP: true, Month: 3, BaseSalary: 15000000}

	_, err := payroll.Calculate(in, rules)

	var noTier *tax.NoTERTierError
	if !errors.As(err, &noTier) {
		t.Fatalf("want NoTERTierError, got %v", err)
	}
	for _, want := range []string{"Budi Celah", "A", "15.000.000"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q must mention %q", err.Error(), want)
		}
	}
}

func TestEmptyTERTableFailsLoudly(t *testing.T) {
	rules := getTestRules()
	delete(rules.TERTiers, "B")
	in := payroll.EmployeeInput{Name: "Siti", PTKPStatus: "K/1", Month: 3, BaseSalary: 9000000}
	if _, err := payroll.Calculate(in, rules); err == nil {
		t.Fatal("an employee whose TER category has no tiers must not be silently taxed at zero")
	}
}

func TestUnpaidLeaveAmountReducesNetAndTaxBase(t *testing.T) {
	rules := getTestRules()
	base := payroll.EmployeeInput{EmployeeExternalID: "E-2", Name: "Ani", PTKPStatus: "TK/0", HasNPWP: true, Month: 3, BaseSalary: 17000000}

	full, err := payroll.Calculate(base, rules)
	if err != nil {
		t.Fatal(err)
	}
	withLeave := base
	withLeave.UnpaidLeaveAmount = 2000000
	got, err := payroll.Calculate(withLeave, rules)
	if err != nil {
		t.Fatal(err)
	}

	if got.UnpaidLeaveDeduction != 2000000 {
		t.Errorf("unpaid leave deduction = %d want 2000000", got.UnpaidLeaveDeduction)
	}
	if got.TaxResult.GrossIncome != full.GrossIncome-2000000 {
		t.Errorf("tax base = %d want %d", got.TaxResult.GrossIncome, full.GrossIncome-2000000)
	}
	if got.BPJSResult.TotalEmployeeDeduction != full.BPJSResult.TotalEmployeeDeduction {
		t.Errorf("BPJS stays on the contractual wage base")
	}
	if got.NetIncome >= full.NetIncome-2000000+1 && got.TaxResult.TaxAmount >= full.TaxResult.TaxAmount {
		t.Errorf("net must fall by the deduction minus the tax saved: full=%d got=%d", full.NetIncome, got.NetIncome)
	}
}

func TestUnpaidLeaveDaysUseConfiguredDivisorAndLowerTaxBase(t *testing.T) {
	rules := getTestRules()
	rules.UnpaidLeaveDivisor = 20
	in := payroll.EmployeeInput{Name: "Ani", PTKPStatus: "TK/0", HasNPWP: true, Month: 3, BaseSalary: 10000000, UnpaidLeaveDays: 2}
	got, err := payroll.Calculate(in, rules)
	if err != nil {
		t.Fatal(err)
	}
	if got.UnpaidLeaveDeduction != 1000000 {
		t.Fatalf("2 days of 10,000,000/20 = 1,000,000, got %d", got.UnpaidLeaveDeduction)
	}
	if got.TaxResult.GrossIncome != 9000000 {
		t.Errorf("tax base = %d want 9000000", got.TaxResult.GrossIncome)
	}
}

// A typical employee (gross 15-20M) must come out of December with a positive take-home pay and the full-year
// withholding must equal the Pasal 17 tax of the year (FIN-03: negative December pay was a seed-script defect).
func TestDecemberForTypicalEmployeeIsSane(t *testing.T) {
	for _, gross := range []int64{15000000, 17500000, 20000000} {
		rules := getTestRules()
		in := payroll.EmployeeInput{EmployeeExternalID: "E-3", Name: "Rina", PTKPStatus: "TK/0", HasNPWP: true, BaseSalary: gross}

		var prevGross, prevTax, prevPension int64
		for month := 1; month <= 11; month++ {
			in.Month = month
			res, err := payroll.Calculate(in, rules)
			if err != nil {
				t.Fatal(err)
			}
			prevGross += res.GrossIncome
			prevTax += res.TaxResult.TaxAmount
			prevPension += res.BPJSResult.DeductiblePension
		}

		in.Month, in.IsDecemberOrLeaver = 12, true
		in.PreviousMonthsGross, in.PreviousMonthsTaxWithheld, in.PreviousMonthsDeductiblePension = prevGross, prevTax, prevPension
		dec, err := payroll.Calculate(in, rules)
		if err != nil {
			t.Fatal(err)
		}

		if dec.NetIncome <= 0 {
			t.Errorf("gross %d: December net = %d, must be positive", gross, dec.NetIncome)
		}
		if prevTax+dec.TaxResult.TaxAmount != dec.TaxResult.TaxAnnualTotal {
			t.Errorf("gross %d: sum of withholdings %d != annual Pasal 17 tax %d", gross, prevTax+dec.TaxResult.TaxAmount, dec.TaxResult.TaxAnnualTotal)
		}
		if dec.TaxResult.TaxAmount > gross {
			t.Errorf("gross %d: December tax %d exceeds the monthly gross", gross, dec.TaxResult.TaxAmount)
		}
	}
}

func TestTERTiersAreContiguous(t *testing.T) {
	for cat, tiers := range getTestRules().TERTiers {
		if err := tax.ValidateTERTiers(tiers); err != nil {
			t.Errorf("category %s: %v", cat, err)
		}
	}
	bad := []tax.TERTier{{MinGross: 0, MaxGross: 100, Rate: 0}, {MinGross: 90, MaxGross: 200, Rate: 0.1}, {MinGross: 201, MaxGross: -1, Rate: 0.2}}
	if tax.ValidateTERTiers(bad) == nil {
		t.Error("overlapping tiers must be rejected")
	}
	gap := []tax.TERTier{{MinGross: 0, MaxGross: 100, Rate: 0}, {MinGross: 150, MaxGross: -1, Rate: 0.2}}
	if tax.ValidateTERTiers(gap) == nil {
		t.Error("a gap between tiers must be rejected")
	}
}
