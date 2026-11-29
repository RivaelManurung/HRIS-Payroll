package bpjs

import "math"

// Rule defines the configurable rates and wage ceilings for BPJS calculations
// All rates and numbers are subject to regulatory validation (TODO-VERIFY)
type Rule struct {
	JHTEmployeeRate       float64 `json:"jht_employee_rate"`       // Default: 0.02 (2%) TODO-VERIFY
	JHTEmployerRate       float64 `json:"jht_employer_rate"`       // Default: 0.037 (3.7%) TODO-VERIFY
	JPEmployeeRate        float64 `json:"jp_employee_rate"`        // Default: 0.01 (1%) TODO-VERIFY
	JPEmployerRate        float64 `json:"jp_employer_rate"`        // Default: 0.02 (2%) TODO-VERIFY
	JPWageCeiling         int64   `json:"jp_wage_ceiling"`         // Default: 10,042,300 IDR TODO-VERIFY
	JKMEmployerRate       float64 `json:"jkm_employer_rate"`       // Default: 0.003 (0.3%) TODO-VERIFY
	JKKRiskClassRate      float64 `json:"jkk_risk_class_rate"`     // Default: 0.0024 to 0.0174 TODO-VERIFY
	KesehatanEmployeeRate float64 `json:"kesehatan_employee_rate"` // Default: 0.01 (1%) TODO-VERIFY
	KesehatanEmployerRate float64 `json:"kesehatan_employer_rate"` // Default: 0.04 (4%) TODO-VERIFY
	KesehatanWageCeiling  int64   `json:"kesehatan_wage_ceiling"`  // Default: 12,000,000 IDR TODO-VERIFY
}

// Result holds the calculated employee deductions and employer contributions
type Result struct {
	WageBase          int64 `json:"wage_base"`
	JPWageBase        int64 `json:"jp_wage_base"`
	KesehatanWageBase int64 `json:"kesehatan_wage_base"`

	// JHT (Jaminan Hari Tua)
	JHTEmployee int64 `json:"jht_employee"`
	JHTEmployer int64 `json:"jht_employer"`

	// JP (Jaminan Pensiun)
	JPEmployee int64 `json:"jp_employee"`
	JPEmployer int64 `json:"jp_employer"`

	// JKM (Jaminan Kematian)
	JKMEmployer int64 `json:"jkm_employer"`

	// JKK (Jaminan Kecelakaan Kerja)
	JKKEmployer int64 `json:"jkk_employer"`

	// BPJS Kesehatan
	KesehatanEmployee int64 `json:"kesehatan_employee"`
	KesehatanEmployer int64 `json:"kesehatan_employer"`

	// Totals
	TotalEmployeeDeduction    int64 `json:"total_employee_deduction"`    // Deducted from employee net pay
	TotalEmployerContribution int64 `json:"total_employer_contribution"` // Company expense
	DeductiblePension         int64 `json:"deductible_pension"`          // JHT Employee + JP Employee (tax-deductible)
}

// Calculate computes all BPJS Ketenagakerjaan and BPJS Kesehatan shares given a wage base and rule
func Calculate(wageBase int64, rule Rule) Result {
	if wageBase <= 0 {
		return Result{}
	}

	// 1. JHT (No wage ceiling)
	jhtEmp := int64(math.Round(float64(wageBase) * rule.JHTEmployeeRate))
	jhtEmpr := int64(math.Round(float64(wageBase) * rule.JHTEmployerRate))

	// 2. JP (Subject to wage ceiling)
	jpWage := wageBase
	if rule.JPWageCeiling > 0 && jpWage > rule.JPWageCeiling {
		jpWage = rule.JPWageCeiling
	}
	jpEmp := int64(math.Round(float64(jpWage) * rule.JPEmployeeRate))
	jpEmpr := int64(math.Round(float64(jpWage) * rule.JPEmployerRate))

	// 3. JKM & JKK (Employer-paid only)
	jkmEmpr := int64(math.Round(float64(wageBase) * rule.JKMEmployerRate))
	jkkEmpr := int64(math.Round(float64(wageBase) * rule.JKKRiskClassRate))

	// 4. BPJS Kesehatan (Subject to wage ceiling)
	kesWage := wageBase
	if rule.KesehatanWageCeiling > 0 && kesWage > rule.KesehatanWageCeiling {
		kesWage = rule.KesehatanWageCeiling
	}
	kesEmp := int64(math.Round(float64(kesWage) * rule.KesehatanEmployeeRate))
	kesEmpr := int64(math.Round(float64(kesWage) * rule.KesehatanEmployerRate))

	// Totals
	totalEmp := jhtEmp + jpEmp + kesEmp
	totalEmpr := jhtEmpr + jpEmpr + jkmEmpr + jkkEmpr + kesEmpr
	deductiblePension := jhtEmp + jpEmp

	return Result{
		WageBase:                  wageBase,
		JPWageBase:                jpWage,
		KesehatanWageBase:         kesWage,
		JHTEmployee:               jhtEmp,
		JHTEmployer:               jhtEmpr,
		JPEmployee:                jpEmp,
		JPEmployer:                jpEmpr,
		JKMEmployer:               jkmEmpr,
		JKKEmployer:               jkkEmpr,
		KesehatanEmployee:         kesEmp,
		KesehatanEmployer:         kesEmpr,
		TotalEmployeeDeduction:    totalEmp,
		TotalEmployerContribution: totalEmpr,
		DeductiblePension:         deductiblePension,
	}
}
