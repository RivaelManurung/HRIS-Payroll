package payroll

import "testing"

func TestApplyLoanCredit(t *testing.T) {
	base := func() CalculationResult {
		return CalculationResult{LoanDeduction: 300000, TotalEmployeeDeductions: 500000, NonTaxableReimbursement: 10000, NetIncome: 4000000}
	}
	t.Run("credit smaller than the deduction lowers it", func(t *testing.T) {
		r := base()
		ApplyLoanCredit(&r, 100000)
		if r.LoanDeduction != 200000 || r.LoanCreditApplied != 100000 || r.LoanCreditRefunded != 0 || r.NetIncome != 4100000 || r.TotalEmployeeDeductions != 400000 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("credit larger than the deduction refunds the rest", func(t *testing.T) {
		r := base()
		ApplyLoanCredit(&r, 450000)
		if r.LoanDeduction != 0 || r.LoanCreditApplied != 300000 || r.LoanCreditRefunded != 150000 || r.NonTaxableReimbursement != 160000 || r.NetIncome != 4450000 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("no deduction means the whole credit is refunded", func(t *testing.T) {
		r := CalculationResult{NetIncome: 1000000}
		ApplyLoanCredit(&r, 50000)
		if r.LoanCreditApplied != 0 || r.LoanCreditRefunded != 50000 || r.NetIncome != 1050000 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("zero credit changes nothing", func(t *testing.T) {
		r := base()
		ApplyLoanCredit(&r, 0)
		if r.LoanDeduction != 300000 || r.NetIncome != 4000000 || r.LoanCreditApplied != 0 {
			t.Errorf("%+v", r)
		}
	})
}
