package payroll_test

import (
	"testing"

	"sistem-payroll/backend/internal/domain/payroll"
)

func baseInput() payroll.EmployeeInput {
	return payroll.EmployeeInput{
		EmployeeExternalID: "E1", Name: "Tes", PTKPStatus: "TK/0", HasNPWP: true, Month: 5, BaseSalary: 10_000_000,
	}
}

func TestAllowanceFlagsDriveGrossBPJSAndNet(t *testing.T) {
	rules := getTestRules()
	baseline, err := payroll.Calculate(baseInput(), rules)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name         string
		allowance    payroll.Allowance
		wantGross    int64
		wantJHT      int64
		wantNetDelta func(base payroll.CalculationResult, got payroll.CalculationResult) bool
	}{
		{"taxable and BPJS base", payroll.Allowance{Code: "TJ_A", Amount: 1_000_000, Taxable: true, BPJSBase: true}, 11_000_000, 220_000, nil},
		{"taxable but outside BPJS base", payroll.Allowance{Code: "TJ_B", Amount: 1_000_000, Taxable: true, BPJSBase: false}, 11_000_000, 200_000, nil},
		{"non-taxable and outside BPJS base", payroll.Allowance{Code: "TJ_C", Amount: 1_000_000, Taxable: false, BPJSBase: false}, 10_000_000, 200_000,
			func(b, g payroll.CalculationResult) bool { return g.NetIncome == b.NetIncome+1_000_000 }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := baseInput()
			in.Allowances = []payroll.Allowance{c.allowance}
			got, err := payroll.Calculate(in, rules)
			if err != nil {
				t.Fatal(err)
			}
			if got.GrossIncome != c.wantGross {
				t.Errorf("gross=%d want %d", got.GrossIncome, c.wantGross)
			}
			if got.BPJSResult.JHTEmployee != c.wantJHT {
				t.Errorf("JHT=%d want %d", got.BPJSResult.JHTEmployee, c.wantJHT)
			}
			if c.wantNetDelta != nil && !c.wantNetDelta(baseline, got) {
				t.Errorf("net=%d baseline=%d", got.NetIncome, baseline.NetIncome)
			}
		})
	}
}

func TestVariableAllowanceCountsInTotals(t *testing.T) {
	in := baseInput()
	in.Allowances = []payroll.Allowance{{Code: "TJ_V", Amount: 500_000, Taxable: true, Variable: true}}
	got, err := payroll.Calculate(in, getTestRules())
	if err != nil {
		t.Fatal(err)
	}
	if got.VariableAllowancesTotal != 500_000 || got.FixedAllowancesTotal != 0 {
		t.Errorf("fixed=%d variable=%d", got.FixedAllowancesTotal, got.VariableAllowancesTotal)
	}
}
