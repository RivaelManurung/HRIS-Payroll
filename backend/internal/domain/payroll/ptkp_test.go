package payroll_test

import (
	"errors"
	"strings"
	"testing"

	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/tax"
)

func TestUnknownPTKPStopsCalculation(t *testing.T) {
	rules := getTestRules()
	for _, status := range []string{"", "K/I/0", "XX/9"} {
		for _, december := range []bool{false, true} {
			_, err := payroll.Calculate(payroll.EmployeeInput{
				EmployeeExternalID: "E-1", Name: "Sari", PTKPStatus: status, HasNPWP: true, Month: 3,
				BaseSalary: 8000000, IsDecemberOrLeaver: december,
			}, rules)
			var unknown *tax.UnknownPTKPError
			if !errors.As(err, &unknown) {
				t.Fatalf("status %q december=%v: want UnknownPTKPError, got %v", status, december, err)
			}
			if !strings.Contains(err.Error(), "Sari") || !strings.Contains(err.Error(), "Status PTKP") {
				t.Errorf("message must name the employee and the status: %s", err.Error())
			}
		}
	}
}

func TestDecemberNeedsPTKPAmountFromRules(t *testing.T) {
	rules := getTestRules()
	delete(rules.PTKPValues, "K/1")
	_, err := payroll.Calculate(payroll.EmployeeInput{
		EmployeeExternalID: "E-1", Name: "Sari", PTKPStatus: "K/1", Month: 12, BaseSalary: 8000000, IsDecemberOrLeaver: true,
	}, rules)
	var unknown *tax.UnknownPTKPError
	if !errors.As(err, &unknown) {
		t.Fatalf("a status missing from the PTKP rule set must not fall back to TK/0: %v", err)
	}
}

func TestResultCarriesRuleVersion(t *testing.T) {
	rules := getTestRules()
	rules.Version = payroll.RulesVersion{TER: "2024-01-01", Pasal17: "2024-01-01", PTKP: "2024-01-01", BPJS: "2024-01-01", JKKClass: 1}
	res, err := payroll.Calculate(payroll.EmployeeInput{Name: "A", PTKPStatus: "TK/0", Month: 2, BaseSalary: 8000000}, rules)
	if err != nil || res.Rules != rules.Version {
		t.Fatalf("snapshot must carry the rule version: %+v %v", res.Rules, err)
	}
}

func TestResolveTERCategory(t *testing.T) {
	want := map[string]string{"TK/0": "A", "TK/1": "A", "K/0": "A", "TK/2": "B", "TK/3": "B", "K/1": "B", "K/2": "B", "K/3": "C"}
	for status, cat := range want {
		if got, ok := tax.ResolveTERCategory(status); !ok || got != cat {
			t.Errorf("%s: %q %v", status, got, ok)
		}
	}
	if _, ok := tax.ResolveTERCategory("K/I/0"); ok {
		t.Error("K/I statuses have no resolved category")
	}
}
