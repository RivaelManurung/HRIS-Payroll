package payroll

import "testing"

func TestValidateAdjustment(t *testing.T) {
	ok := Adjustment{Kind: "earning", Label: "Koreksi insentif Oktober", Amount: 500000, Reason: "Insentif Oktober belum terbayar"}
	if err := ok.Validate(); err != nil {
		t.Errorf("a valid adjustment was refused: %v", err)
	}
	for name, mutate := range map[string]func(*Adjustment){
		"unknown kind":    func(a *Adjustment) { a.Kind = "bonus" },
		"empty label":     func(a *Adjustment) { a.Label = " " },
		"long label":      func(a *Adjustment) { a.Label = string(make([]byte, 101)) },
		"zero amount":     func(a *Adjustment) { a.Amount = 0 },
		"negative amount": func(a *Adjustment) { a.Amount = -5 },
		"over the limit":  func(a *Adjustment) { a.Amount = 1_000_000_000_000 },
		"short reason":    func(a *Adjustment) { a.Reason = "salah" },
	} {
		a := ok
		mutate(&a)
		if a.Validate() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestApplyAdjustments(t *testing.T) {
	earn, deduct := SumAdjustments([]Adjustment{
		{Kind: "earning", Amount: 300000}, {Kind: "earning", Amount: 200000}, {Kind: "deduction", Amount: 150000},
	})
	if earn != 500000 || deduct != 150000 {
		t.Errorf("sums = %d / %d", earn, deduct)
	}
	if e, d := SumAdjustments(nil); e != 0 || d != 0 {
		t.Error("no adjustments, nothing to add")
	}
}

func TestRecalculationNeedsReason(t *testing.T) {
	for _, s := range []PeriodStatus{StatusReviewed, StatusApproved} {
		if !RecalculationNeedsReason(s) {
			t.Errorf("%s: recalculating voids approvals, so a reason is required", s)
		}
	}
	for _, s := range []PeriodStatus{StatusDraft, StatusCalculated} {
		if RecalculationNeedsReason(s) {
			t.Errorf("%s: nothing is voided", s)
		}
	}
}
