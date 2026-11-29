package payroll

import (
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/bpjs"
	"sistem-payroll/backend/internal/domain/tax"
)

// Allowance is one pay component with the flags that decide how the engine treats it.
type Allowance struct {
	Code     string `json:"code"`
	Amount   int64  `json:"amount"`
	Taxable  bool   `json:"taxable"`   // included in the gross used for PPh 21
	BPJSBase bool   `json:"bpjs_base"` // included in the BPJS wage base
	Variable bool   `json:"variable"`  // reported under variable instead of fixed allowances
}

// EmployeeInput contains all inputs required to calculate payroll for one employee for a given period
type EmployeeInput struct {
	EmployeeExternalID string `json:"employee_external_id"`
	Name               string `json:"name"`
	PTKPStatus         string `json:"ptkp_status"` // TK/0..TK/3, K/0..K/3
	HasNPWP            bool   `json:"has_npwp"`
	Month              int    `json:"month"` // 1 - 12
	IsDecemberOrLeaver bool   `json:"is_december_or_leaver"`

	// Salary Components
	BaseSalary         int64            `json:"base_salary"`
	FixedAllowances    map[string]int64 `json:"fixed_allowances"`
	VariableAllowances map[string]int64 `json:"variable_allowances"`
	Allowances         []Allowance      `json:"allowances"`

	// Integrated Inputs
	OvertimeAmount          int64   `json:"overtime_amount"`
	BonusAmount             int64   `json:"bonus_amount"`
	KpiBonusAmount          int64   `json:"kpi_bonus_amount"`
	LoanDeduction           int64   `json:"loan_deduction"`
	UnpaidLeaveDays         float64 `json:"unpaid_leave_days"`
	UnpaidLeaveAmount       int64   `json:"unpaid_leave_amount"`   // manual rupiah deduction (DED_UNPAID_LEAVE input)
	WorkingDaysInMonth      int     `json:"working_days_in_month"` // e.g. 21 or 22
	OtherDeductions         int64   `json:"other_deductions"`
	NonTaxableReimbursement int64   `json:"non_taxable_reimbursement"`

	// Proration for Joiners/Leavers
	IsProrated        bool `json:"is_prorated"`
	ActiveWorkingDays int  `json:"active_working_days"`

	// Historical figures for December Reconciliation
	PreviousMonthsGross             int64 `json:"previous_months_gross"`
	PreviousMonthsTaxWithheld       int64 `json:"previous_months_tax_withheld"`
	PreviousMonthsDeductiblePension int64 `json:"previous_months_deductible_pension"`
}

// RulesBundle bundles the configuration rules required for calculation
type RulesBundle struct {
	BPJSRule             bpjs.Rule
	TERTiers             map[string][]tax.TERTier // Key: "A", "B", "C"
	TaxBrackets          []tax.TaxBracket
	PTKPValues           map[string]int64
	Occupational         tax.OccupationalRule
	NonNpwpSurchargeRate float64
	UnpaidLeaveDivisor   int // Default 21 or 22 (TODO-VERIFY)
	Settings             map[string]interface{}
	Version              RulesVersion
}

// RulesVersion names the effective date of each rule set a calculation used (ISO dates); it is stored in the
// result snapshot so a locked period can prove which rates applied.
type RulesVersion struct {
	TER     string `json:"ter"`
	Pasal17 string `json:"pasal17"`
	PTKP    string `json:"ptkp"`
	BPJS    string `json:"bpjs"`
	// Occupational is the biaya jabatan rule version.
	Occupational string `json:"occupational,omitempty"`
	JKKClass     int    `json:"jkk_risk_class"`
}

// AnomalyFlag represents potential discrepancies discovered during calculation
type AnomalyFlag struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"` // "warning", "critical"
	Description string `json:"description"`
}

// CalculationResult is the deterministic snapshot of the payroll calculation
type CalculationResult struct {
	EmployeeExternalID        string `json:"employee_external_id"`
	Name                      string `json:"name"`
	BaseSalary                int64  `json:"base_salary"`
	FixedAllowancesTotal      int64  `json:"fixed_allowances_total"`
	VariableAllowancesTotal   int64  `json:"variable_allowances_total"`
	NonTaxableAllowancesTotal int64  `json:"non_taxable_allowances_total"`
	OvertimeAmount            int64  `json:"overtime_amount"`
	BonusAmount               int64  `json:"bonus_amount"`
	KpiBonusAmount            int64  `json:"kpi_bonus_amount"`
	GrossIncome               int64  `json:"gross_income"`

	// BPJS Breakdown
	BPJSResult bpjs.Result `json:"bpjs_result"`

	// Tax Breakdown
	TaxResult tax.Result `json:"tax_result"`

	// Deductions
	UnpaidLeaveDeduction    int64 `json:"unpaid_leave_deduction"`
	LoanDeduction           int64 `json:"loan_deduction"`
	OtherDeductions         int64 `json:"other_deductions"`
	TotalEmployeeDeductions int64 `json:"total_employee_deductions"`

	// Carried-forward loan credit (employee_payroll_credits) used in this run: first against the loan deduction,
	// the rest paid back as a non-taxable reimbursement.
	LoanCreditApplied  int64 `json:"loan_credit_applied,omitempty"`
	LoanCreditRefunded int64 `json:"loan_credit_refunded,omitempty"`

	// Net Pay
	NonTaxableReimbursement int64 `json:"non_taxable_reimbursement"`
	NetIncome               int64 `json:"net_income"`

	// Audit & Anomalies
	Anomalies []AnomalyFlag `json:"anomalies"`

	Rules RulesVersion `json:"rules"`

	// Attendance is set only when the attendance payroll integration is on; absent otherwise so old snapshots stay identical.
	Attendance *attendance.PayrollSnapshot `json:"attendance,omitempty"`
}
