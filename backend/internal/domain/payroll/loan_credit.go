package payroll

// ApplyLoanCredit spends an employee's carried-forward loan credit on a finished calculation: it lowers the loan
// deduction first and pays what is left back as a non-taxable amount. Tax is unaffected, so no recalculation is needed.
func ApplyLoanCredit(res *CalculationResult, credit int64) {
	if credit <= 0 {
		return
	}
	applied := min(credit, res.LoanDeduction)
	refunded := credit - applied
	res.LoanDeduction -= applied
	res.TotalEmployeeDeductions -= applied
	res.NonTaxableReimbursement += refunded
	res.NetIncome += applied + refunded
	res.LoanCreditApplied = applied
	res.LoanCreditRefunded = refunded
}
