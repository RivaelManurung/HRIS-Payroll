package payroll

import (
	"errors"
	"fmt"
	"math"

	"sistem-payroll/backend/internal/domain/bpjs"
	"sistem-payroll/backend/internal/domain/tax"
)

// Calculate executes the deterministic payroll calculation pipeline for a single employee
func Calculate(input EmployeeInput, rules RulesBundle) (CalculationResult, error) {
	var anomalies []AnomalyFlag

	// 1. Proration if joining or leaving mid-period
	actualBaseSalary := input.BaseSalary
	if input.IsProrated && input.WorkingDaysInMonth > 0 && input.ActiveWorkingDays < input.WorkingDaysInMonth {
		proratedFactor := float64(input.ActiveWorkingDays) / float64(input.WorkingDaysInMonth)
		actualBaseSalary = int64(math.Round(float64(input.BaseSalary) * proratedFactor))
		anomalies = append(anomalies, AnomalyFlag{
			Code:        "PRORATED_SALARY",
			Severity:    "info",
			Description: fmt.Sprintf("Gaji diprorata %d/%d hari kerja", input.ActiveWorkingDays, input.WorkingDaysInMonth),
		})
	}

	// 2. Aggregate Fixed Allowances
	var fixedTotal int64
	for _, amt := range input.FixedAllowances {
		fixedTotal += amt
	}

	// 3. Aggregate Variable Allowances
	var variableTotal int64
	for _, amt := range input.VariableAllowances {
		variableTotal += amt
	}

	// 3b. Flagged allowances: taxable ones join gross, BPJS-base ones join the BPJS wage base,
	// and non-taxable ones are paid on top of net.
	legacyFixed := fixedTotal // legacy maps count as taxable and BPJS-base
	var bpjsExtra, nonTaxableAllowances int64
	for _, a := range input.Allowances {
		if a.BPJSBase {
			bpjsExtra += a.Amount
		}
		switch {
		case !a.Taxable:
			nonTaxableAllowances += a.Amount
		case a.Variable:
			variableTotal += a.Amount
		default:
			fixedTotal += a.Amount
		}
	}
	// 4. Calculate Gross Income
	// Gross = Base + Fixed Allowances + Variable Allowances + Overtime + Bonuses
	grossIncome := actualBaseSalary + fixedTotal + variableTotal + input.OvertimeAmount + input.BonusAmount + input.KpiBonusAmount

	// 5. BPJS Calculation
	// BPJS base = Base salary + Fixed allowances (components flagged as bpjs_base)
	bpjsWageBase := actualBaseSalary + legacyFixed + bpjsExtra
	bpjsResult := bpjs.Calculate(bpjsWageBase, rules.BPJSRule)

	// 6. Unpaid Leave Deduction (TODO-VERIFY)
	// Indonesian labor standard: Deduction = (Base Salary / working days in month) * unpaid days
	var unpaidLeaveDeduction int64
	divisor := input.WorkingDaysInMonth
	if divisor <= 0 {
		divisor = rules.UnpaidLeaveDivisor
		if divisor <= 0 {
			divisor = 21 // standard fallback (TODO-VERIFY)
		}
	}
	if input.UnpaidLeaveDays > 0 && actualBaseSalary > 0 {
		unpaidLeaveDeduction = int64(math.Round((float64(actualBaseSalary) / float64(divisor)) * input.UnpaidLeaveDays))
	}
	unpaidLeaveDeduction += input.UnpaidLeaveAmount

	// Income not paid is not taxed. BPJS stays on the contractual wage base (Ruling: FIN-19).
	taxableGross := grossIncome - unpaidLeaveDeduction
	if taxableGross < 0 {
		taxableGross = 0
	}

	// 7. PPh 21 Calculation
	var taxResult tax.Result
	if !input.IsDecemberOrLeaver {
		// January - November: Monthly TER calculation
		cat, ok := tax.ResolveTERCategory(input.PTKPStatus)
		if !ok {
			return CalculationResult{}, &tax.UnknownPTKPError{Employee: input.Name, Status: input.PTKPStatus}
		}
		tiers := rules.TERTiers[cat]
		var err error
		taxResult, err = tax.CalculateTER(taxableGross, cat, tiers, input.HasNPWP, rules.NonNpwpSurchargeRate)
		if err != nil {
			var noTier *tax.NoTERTierError
			if errors.As(err, &noTier) {
				noTier.Employee = input.Name
			}
			return CalculationResult{}, err
		}
	} else {
		// December or Leaver: Full year Article 17 progressive reconciliation
		annualGross := input.PreviousMonthsGross + taxableGross
		annualDeductiblePension := input.PreviousMonthsDeductiblePension + bpjsResult.DeductiblePension
		ptkpAmount, ok := rules.PTKPValues[input.PTKPStatus]
		if !ok || ptkpAmount <= 0 {
			return CalculationResult{}, &tax.UnknownPTKPError{Employee: input.Name, Status: input.PTKPStatus}
		}
		if !rules.Occupational.Valid() {
			return CalculationResult{}, errors.New("aturan biaya jabatan belum tersedia atau tidak valid")
		}

		taxResult = tax.CalculateDecemberReconciliation(
			annualGross,
			annualDeductiblePension,
			ptkpAmount,
			input.PreviousMonthsTaxWithheld,
			rules.TaxBrackets,
			input.HasNPWP,
			rules.NonNpwpSurchargeRate,
			rules.Occupational,
		)

		if taxResult.TaxAmount < 0 {
			anomalies = append(anomalies, AnomalyFlag{
				Code:        "DECEMBER_TAX_REFUND",
				Severity:    "info",
				Description: fmt.Sprintf("Lebih bayar PPh 21 Desember sebesar Rp %d dikembalikan ke karyawan", -taxResult.TaxAmount),
			})
		}
	}

	if !input.HasNPWP {
		anomalies = append(anomalies, AnomalyFlag{
			Code:        "NO_NPWP_RECORDED",
			Severity:    "warning",
			Description: "Karyawan tidak memiliki NPWP terdaftar",
		})
	}

	// 8. Other Deductions & Total Deductions
	totalEmployeeDeductions := bpjsResult.TotalEmployeeDeduction + taxResult.TaxAmount + input.LoanDeduction + unpaidLeaveDeduction + input.OtherDeductions

	// 9. Net Pay
	// Net = Gross - Total Deductions + Non-taxable Reimbursement
	netIncome := grossIncome - totalEmployeeDeductions + input.NonTaxableReimbursement + nonTaxableAllowances

	if netIncome < 0 {
		anomalies = append(anomalies, AnomalyFlag{
			Code:        "NEGATIVE_NET_INCOME",
			Severity:    "critical",
			Description: fmt.Sprintf("Take home pay bernilai negatif (Rp %d). Periksa potongan pinjaman atau cuti.", netIncome),
		})
	}

	return CalculationResult{
		EmployeeExternalID:        input.EmployeeExternalID,
		Name:                      input.Name,
		BaseSalary:                actualBaseSalary,
		FixedAllowancesTotal:      fixedTotal,
		VariableAllowancesTotal:   variableTotal,
		NonTaxableAllowancesTotal: nonTaxableAllowances,
		OvertimeAmount:            input.OvertimeAmount,
		BonusAmount:               input.BonusAmount,
		KpiBonusAmount:            input.KpiBonusAmount,
		GrossIncome:               grossIncome,
		BPJSResult:                bpjsResult,
		TaxResult:                 taxResult,
		UnpaidLeaveDeduction:      unpaidLeaveDeduction,
		LoanDeduction:             input.LoanDeduction,
		OtherDeductions:           input.OtherDeductions,
		TotalEmployeeDeductions:   totalEmployeeDeductions,
		NonTaxableReimbursement:   input.NonTaxableReimbursement,
		NetIncome:                 netIncome,
		Anomalies:                 anomalies,
		Rules:                     rules.Version,
	}, nil
}
