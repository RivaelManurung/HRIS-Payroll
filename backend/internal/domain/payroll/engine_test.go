package payroll_test

import (
	"testing"

	"sistem-payroll/backend/internal/domain/bpjs"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/tax"
)

func getTestRules() payroll.RulesBundle {
	return payroll.RulesBundle{
		Occupational: tax.OccupationalRule{Rate: 0.05, MonthlyCap: 500000, AnnualCap: 6000000},
		BPJSRule:     testBPJSRule(),
		TERTiers: map[string][]tax.TERTier{
			"A": {
				{MinGross: 0, MaxGross: 5400000, Rate: 0.0000},
				{MinGross: 5400001, MaxGross: 5650000, Rate: 0.0025},
				{MinGross: 5650001, MaxGross: 7500000, Rate: 0.0125},
				{MinGross: 7500001, MaxGross: 10000000, Rate: 0.0200},
				{MinGross: 10000001, MaxGross: 15000000, Rate: 0.0600},
				{MinGross: 15000001, MaxGross: 25000000, Rate: 0.1000},
				{MinGross: 25000001, MaxGross: 50000000, Rate: 0.1800},
				{MinGross: 50000001, MaxGross: -1, Rate: 0.3000},
			},
			"B": {
				{MinGross: 0, MaxGross: 6200000, Rate: 0.0000},
				{MinGross: 6200001, MaxGross: 10000000, Rate: 0.0150},
				{MinGross: 10000001, MaxGross: 20000000, Rate: 0.0700},
				{MinGross: 20000001, MaxGross: 50000000, Rate: 0.1500},
				{MinGross: 50000001, MaxGross: -1, Rate: 0.2500},
			},
			"C": {
				{MinGross: 0, MaxGross: 6600000, Rate: 0.0000},
				{MinGross: 6600001, MaxGross: 10000000, Rate: 0.0100},
				{MinGross: 10000001, MaxGross: 25000000, Rate: 0.0600},
				{MinGross: 25000001, MaxGross: 50000000, Rate: 0.1200},
				{MinGross: 50000001, MaxGross: -1, Rate: 0.2000},
			},
		},
		TaxBrackets: []tax.TaxBracket{
			{Layer: 1, MinTaxableIncome: 0, MaxTaxableIncome: 60000000, Rate: 0.05},
			{Layer: 2, MinTaxableIncome: 60000001, MaxTaxableIncome: 250000000, Rate: 0.15},
			{Layer: 3, MinTaxableIncome: 250000001, MaxTaxableIncome: 500000000, Rate: 0.25},
			{Layer: 4, MinTaxableIncome: 500000001, MaxTaxableIncome: 5000000000, Rate: 0.30},
			{Layer: 5, MinTaxableIncome: 5000000001, MaxTaxableIncome: -1, Rate: 0.35},
		},
		PTKPValues: map[string]int64{
			"TK/0": 54000000,
			"TK/1": 58500000,
			"TK/2": 63000000,
			"TK/3": 67500000,
			"K/0":  58500000,
			"K/1":  63000000,
			"K/2":  67500000,
			"K/3":  72000000,
		},
		NonNpwpSurchargeRate: 0.20,
		UnpaidLeaveDivisor:   21,
	}
}

func TestPayrollEngineScenarios(t *testing.T) {
	rules := getTestRules()

	scenarios := []struct {
		name          string
		input         payroll.EmployeeInput
		validateCheck func(t *testing.T, res payroll.CalculationResult)
	}{
		{
			name: "1. Standard regular employee (TER A, salary Rp 8,000,000)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-001",
				Name:               "Budi Regular",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              1,
				BaseSalary:         8000000,
				FixedAllowances:    map[string]int64{"TJ_JABATAN": 1000000},
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.GrossIncome != 9000000 {
					t.Errorf("Expected Gross 9,000,000, got %d", res.GrossIncome)
				}
				// BPJS employee: JHT 2% of 9M (180k) + JP 1% of 9M (90k) + Kes 1% of 9M (90k) = 360,000
				if res.BPJSResult.TotalEmployeeDeduction != 360000 {
					t.Errorf("Expected BPJS Emp 360,000, got %d", res.BPJSResult.TotalEmployeeDeduction)
				}
				// TER A rate for 9M is 2% = 180,000
				if res.TaxResult.TaxAmount != 180000 {
					t.Errorf("Expected Tax 180,000, got %d", res.TaxResult.TaxAmount)
				}
				// Net = 9,000,000 - 360,000 - 180,000 = 8,460,000
				if res.NetIncome != 8460000 {
					t.Errorf("Expected Net 8,460,000, got %d", res.NetIncome)
				}
			},
		},
		{
			name: "2. Salary above BPJS JP ceiling (Rp 15,000,000 > 10,042,300)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-002",
				Name:               "Senior Engineer",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              2,
				BaseSalary:         15000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.BPJSResult.JPWageBase != 10042300 {
					t.Errorf("Expected JP Wage ceiling 10,042,300, got %d", res.BPJSResult.JPWageBase)
				}
				// JP employee 1% of 10,042,300 = 100,423
				if res.BPJSResult.JPEmployee != 100423 {
					t.Errorf("Expected JP employee 100,423, got %d", res.BPJSResult.JPEmployee)
				}
			},
		},
		{
			name: "3. Salary above BPJS Kesehatan ceiling (Rp 25,000,000 > 12,000,000)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-003",
				Name:               "Lead Architect",
				PTKPStatus:         "K/1",
				HasNPWP:            true,
				Month:              3,
				BaseSalary:         25000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.BPJSResult.KesehatanWageBase != 12000000 {
					t.Errorf("Expected Kesehatan ceiling 12,000,000, got %d", res.BPJSResult.KesehatanWageBase)
				}
				// Kesehatan 1% of 12M = 120,000
				if res.BPJSResult.KesehatanEmployee != 120000 {
					t.Errorf("Expected Kesehatan emp 120,000, got %d", res.BPJSResult.KesehatanEmployee)
				}
			},
		},
		{
			name: "4. Executive salary exceeding both JP and Kesehatan ceilings (Rp 60,000,000)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-004",
				Name:               "VP Engineering",
				PTKPStatus:         "K/2",
				HasNPWP:            true,
				Month:              4,
				BaseSalary:         60000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.BPJSResult.JPWageBase != 10042300 || res.BPJSResult.KesehatanWageBase != 12000000 {
					t.Errorf("Ceilings not properly applied for executive")
				}
			},
		},
		{
			name: "5. Employee with Overtime (weekday 3 hours)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-005",
				Name:               "Operator Lembur",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              5,
				BaseSalary:         8000000,
				OvertimeAmount:     350000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.GrossIncome != 8350000 {
					t.Errorf("Expected gross with overtime 8,350,000, got %d", res.GrossIncome)
				}
			},
		},
		{
			name: "6. Employee with Overtime (weekend/holiday 8 hours)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-006",
				Name:               "Holiday Tech",
				PTKPStatus:         "TK/1",
				HasNPWP:            true,
				Month:              5,
				BaseSalary:         8000000,
				OvertimeAmount:     740000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.OvertimeAmount != 740000 {
					t.Errorf("Expected overtime amount 740,000, got %d", res.OvertimeAmount)
				}
			},
		},
		{
			name: "7. Employee with religious holiday allowance (THR)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-007",
				Name:               "THR Recipient",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              4,
				BaseSalary:         10000000,
				BonusAmount:        10000000, // 1 month THR
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.GrossIncome != 20000000 {
					t.Errorf("Expected gross with THR 20,000,000, got %d", res.GrossIncome)
				}
				// TER A rate for 20M is 10% = 2,000,000
				if res.TaxResult.TaxAmount != 2000000 {
					t.Errorf("Expected tax with THR 2,000,000, got %d", res.TaxResult.TaxAmount)
				}
			},
		},
		{
			name: "8. Mid-month joiner (prorated salary 10/21 working days)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-008",
				Name:               "Joiner Mid-Month",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              6,
				BaseSalary:         10500000,
				IsProrated:         true,
				ActiveWorkingDays:  10,
				WorkingDaysInMonth: 21,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				// 10,500,000 * 10 / 21 = 5,000,000
				if res.BaseSalary != 5000000 {
					t.Errorf("Expected prorated base 5,000,000, got %d", res.BaseSalary)
				}
			},
		},
		{
			name: "9. Mid-month leaver (prorated salary 5/21 working days)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-009",
				Name:               "Leaver Mid-Month",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              7,
				BaseSalary:         8400000,
				IsProrated:         true,
				ActiveWorkingDays:  5,
				WorkingDaysInMonth: 21,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				// 8,400,000 * 5 / 21 = 2,000,000
				if res.BaseSalary != 2000000 {
					t.Errorf("Expected prorated base 2,000,000, got %d", res.BaseSalary)
				}
			},
		},
		{
			name: "10. December reconciliation with underpayment (additional tax owed)",
			input: payroll.EmployeeInput{
				EmployeeExternalID:              "EMP-010",
				Name:                            "Dec Underpayment",
				PTKPStatus:                      "TK/0",
				HasNPWP:                         true,
				Month:                           12,
				IsDecemberOrLeaver:              true,
				BaseSalary:                      10000000,
				PreviousMonthsGross:             110000000,
				PreviousMonthsTaxWithheld:       1900000,
				PreviousMonthsDeductiblePension: 3300000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.Method != "DECEMBER_RECONCILIATION" {
					t.Errorf("Expected December Reconciliation method, got %s", res.TaxResult.Method)
				}
				if res.TaxResult.TaxAmount <= 0 {
					t.Errorf("Expected underpayment tax amount > 0, got %d", res.TaxResult.TaxAmount)
				}
			},
		},
		{
			name: "11. December reconciliation with overpayment (tax refund to employee)",
			input: payroll.EmployeeInput{
				EmployeeExternalID:              "EMP-011",
				Name:                            "Dec Refund Employee",
				PTKPStatus:                      "K/3", // Higher PTKP (72M)
				HasNPWP:                         true,
				Month:                           12,
				IsDecemberOrLeaver:              true,
				BaseSalary:                      6000000,
				PreviousMonthsGross:             66000000,
				PreviousMonthsTaxWithheld:       1500000, // overwithheld during TER
				PreviousMonthsDeductiblePension: 1980000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TaxAmount >= 0 {
					t.Errorf("Expected negative tax difference (refund), got %d", res.TaxResult.TaxAmount)
				}
			},
		},
		{
			name: "12. Employee without NPWP (tax surcharge applied)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-012",
				Name:               "No NPWP Worker",
				PTKPStatus:         "TK/0",
				HasNPWP:            false,
				Month:              1,
				BaseSalary:         9000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if !res.TaxResult.NonNPWPSurchargeApplied {
					t.Errorf("Expected surcharge applied for missing NPWP")
				}
				// TER A base tax is 180,000, 20% surcharge is 36,000 -> 216,000
				if res.TaxResult.TaxAmount != 216000 {
					t.Errorf("Expected 216,000 tax with surcharge, got %d", res.TaxResult.TaxAmount)
				}
			},
		},
		{
			name: "13. TER Category A employee (TK/0, TK/1, K/0)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-013",
				Name:               "Cat A Worker",
				PTKPStatus:         "K/0",
				HasNPWP:            true,
				Month:              2,
				BaseSalary:         7000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TERCategory != "A" {
					t.Errorf("Expected TER Category A, got %s", res.TaxResult.TERCategory)
				}
			},
		},
		{
			name: "14. TER Category B employee (TK/2, TK/3, K/1, K/2)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-014",
				Name:               "Cat B Worker",
				PTKPStatus:         "K/2",
				HasNPWP:            true,
				Month:              2,
				BaseSalary:         7000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TERCategory != "B" {
					t.Errorf("Expected TER Category B, got %s", res.TaxResult.TERCategory)
				}
			},
		},
		{
			name: "15. TER Category C employee (K/3)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-015",
				Name:               "Cat C Worker",
				PTKPStatus:         "K/3",
				HasNPWP:            true,
				Month:              2,
				BaseSalary:         7000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TERCategory != "C" {
					t.Errorf("Expected TER Category C, got %s", res.TaxResult.TERCategory)
				}
			},
		},
		{
			name: "16. Employee with approved loan installment deduction",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-016",
				Name:               "Borrower Employee",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              3,
				BaseSalary:         8000000,
				LoanDeduction:      1000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.LoanDeduction != 1000000 {
					t.Errorf("Expected loan deduction 1,000,000, got %d", res.LoanDeduction)
				}
			},
		},
		{
			name: "17. Employee with unpaid leave deduction (3 days unpaid)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-017",
				Name:               "Unpaid Leave Worker",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              3,
				BaseSalary:         8400000,
				UnpaidLeaveDays:    3.0,
				WorkingDaysInMonth: 21,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				// (8,400,000 / 21) * 3 = 1,200,000 deduction
				if res.UnpaidLeaveDeduction != 1200000 {
					t.Errorf("Expected unpaid leave deduction 1,200,000, got %d", res.UnpaidLeaveDeduction)
				}
			},
		},
		{
			name: "18. Employee with KPI performance bonus (Grade A, 1.5x)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-018",
				Name:               "Top Performer",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              6,
				BaseSalary:         10000000,
				KpiBonusAmount:     15000000, // 1.5x multiplier on 10M base
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.KpiBonusAmount != 15000000 {
					t.Errorf("Expected KPI bonus 15,000,000, got %d", res.KpiBonusAmount)
				}
				if res.GrossIncome != 25000000 {
					t.Errorf("Expected gross 25,000,000, got %d", res.GrossIncome)
				}
			},
		},
		{
			name: "19. Employee with non-taxable medical reimbursement",
			input: payroll.EmployeeInput{
				EmployeeExternalID:      "EMP-019",
				Name:                    "Medical Claimant",
				PTKPStatus:              "TK/0",
				HasNPWP:                 true,
				Month:                   8,
				BaseSalary:              8000000,
				NonTaxableReimbursement: 1500000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				// Reimbursement must NOT increase gross income
				if res.GrossIncome != 8000000 {
					t.Errorf("Reimbursement incorrectly added to gross income")
				}
				// But MUST increase net take-home pay
				expectedNet := (res.GrossIncome - res.TotalEmployeeDeductions) + 1500000
				if res.NetIncome != expectedNet {
					t.Errorf("Expected net with reimbursement %d, got %d", expectedNet, res.NetIncome)
				}
			},
		},
		{
			name: "20. Employee with negative net pay anomaly (huge deductions exceeding salary)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-020",
				Name:               "Overdrawn Worker",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              9,
				BaseSalary:         5000000,
				LoanDeduction:      6000000, // Deduction > Salary
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.NetIncome >= 0 {
					t.Errorf("Expected negative net pay, got %d", res.NetIncome)
				}
				var foundCritical bool
				for _, a := range res.Anomalies {
					if a.Code == "NEGATIVE_NET_INCOME" {
						foundCritical = true
					}
				}
				if !foundCritical {
					t.Errorf("Expected NEGATIVE_NET_INCOME anomaly flag")
				}
			},
		},
		{
			name: "21. High-earner executive in Article 17 top tier (>Rp 5 Billion annual)",
			input: payroll.EmployeeInput{
				EmployeeExternalID:              "EMP-021",
				Name:                            "CEO Executive",
				PTKPStatus:                      "K/3",
				HasNPWP:                         true,
				Month:                           12,
				IsDecemberOrLeaver:              true,
				BaseSalary:                      500000000,
				PreviousMonthsGross:             5500000000,
				PreviousMonthsTaxWithheld:       1800000000,
				PreviousMonthsDeductiblePension: 3600000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TaxableIncomeAnnual < 5000000000 {
					t.Errorf("Expected PKP > 5 Billion, got %d", res.TaxResult.TaxableIncomeAnnual)
				}
			},
		},
		{
			name: "22. Zero gross income edge case",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-022",
				Name:               "Zero Income Intern",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              10,
				BaseSalary:         0,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.GrossIncome != 0 || res.NetIncome != 0 {
					t.Errorf("Expected 0 gross and 0 net for zero base salary")
				}
			},
		},
		{
			name: "23. Minimum wage employee (UMR) below PTKP (0% TER)",
			input: payroll.EmployeeInput{
				EmployeeExternalID: "EMP-023",
				Name:               "UMR Worker",
				PTKPStatus:         "TK/0",
				HasNPWP:            true,
				Month:              11,
				BaseSalary:         5000000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.TaxAmount != 0 {
					t.Errorf("Expected 0 tax for wage below 5.4M in TER A, got %d", res.TaxResult.TaxAmount)
				}
			},
		},
		{
			name: "24. Employee with both loan, unpaid leave, overtime, and KPI bonus simultaneously",
			input: payroll.EmployeeInput{
				EmployeeExternalID:      "EMP-024",
				Name:                    "Multi-Variable Employee",
				PTKPStatus:              "K/1",
				HasNPWP:                 true,
				Month:                   6,
				BaseSalary:              10000000,
				FixedAllowances:         map[string]int64{"TJ_JABATAN": 2000000},
				OvertimeAmount:          500000,
				KpiBonusAmount:          3000000,
				LoanDeduction:           1000000,
				UnpaidLeaveDays:         2.0,
				WorkingDaysInMonth:      20,
				NonTaxableReimbursement: 400000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				// Gross = 10M + 2M + 0.5M + 3M = 15,500,000
				if res.GrossIncome != 15500000 {
					t.Errorf("Expected gross 15,500,000, got %d", res.GrossIncome)
				}
				// Unpaid leave = (10,000,000 / 20) * 2 = 1,000,000
				if res.UnpaidLeaveDeduction != 1000000 {
					t.Errorf("Expected unpaid leave deduction 1,000,000, got %d", res.UnpaidLeaveDeduction)
				}
			},
		},
		{
			name: "25. December reconciliation for leaver mid-year (June exit)",
			input: payroll.EmployeeInput{
				EmployeeExternalID:              "EMP-025",
				Name:                            "Mid-Year Leaver",
				PTKPStatus:                      "TK/0",
				HasNPWP:                         true,
				Month:                           6,
				IsDecemberOrLeaver:              true, // Trigger annual reconciliation on exit
				BaseSalary:                      10000000,
				PreviousMonthsGross:             50000000,
				PreviousMonthsTaxWithheld:       1000000,
				PreviousMonthsDeductiblePension: 1500000,
			},
			validateCheck: func(t *testing.T, res payroll.CalculationResult) {
				if res.TaxResult.Method != "DECEMBER_RECONCILIATION" {
					t.Errorf("Expected reconciliation method for exit leaver")
				}
			},
		},
	}

	for _, tc := range scenarios {
		t.Run(tc.name, func(t *testing.T) {
			res, err := payroll.Calculate(tc.input, rules)
			if err != nil {
				t.Fatal(err)
			}
			tc.validateCheck(t, res)
		})
	}
}

// testBPJSRule mirrors the 2024 rows of bpjs_rules; production reads them from the database.
func testBPJSRule() bpjs.Rule {
	return bpjs.Rule{
		JHTEmployeeRate: 0.02, JHTEmployerRate: 0.037, JPEmployeeRate: 0.01, JPEmployerRate: 0.02,
		JPWageCeiling: 10042300, JKMEmployerRate: 0.003, JKKRiskClassRate: 0.0024,
		KesehatanEmployeeRate: 0.01, KesehatanEmployerRate: 0.04, KesehatanWageCeiling: 12000000,
	}
}
