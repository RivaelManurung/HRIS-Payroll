package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

// previousMonths sums what was already paid and withheld earlier in the year, from finished periods only.
// December reconciliation needs it; without it the full-year tax would be computed on one month.
// Gross is the taxable gross: unpaid-leave deductions were never taxed when withheld.
func (s *Server) previousMonths(companyID, ext string, year, month int) (gross, tax, pension int64, err error) {
	err = s.DB.QueryRow(`
		SELECT COALESCE(SUM(pi.gross_income - pi.unpaid_leave_deduction), 0), COALESCE(SUM(pi.pph21_amount), 0),
		       COALESCE(SUM((pi.result_snapshot->'bpjs_result'->>'deductible_pension')::bigint), 0)
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pp.company_id = $1 AND pp.year = $2 AND pp.month < $3 AND pp.status IN ('locked', 'paid')
		  AND es.employee_external_id = $4`, companyID, year, month, ext).Scan(&gross, &tax, &pension)
	return
}

type simAllowance struct {
	Name     string `json:"name"`
	Amount   int64  `json:"amount"`
	Taxable  bool   `json:"taxable"`
	BPJSBase bool   `json:"bpjs_base"`
	Variable bool   `json:"variable"`
}

type simulationRequest struct {
	EmployeeID      string          `json:"employee_external_id"`
	Year            int             `json:"year"`
	Month           int             `json:"month"`
	PTKP            *string         `json:"ptkp_status"`
	HasNPWP         *bool           `json:"has_npwp"`
	BaseSalary      *int64          `json:"base_salary"`
	Allowances      *[]simAllowance `json:"allowances"`
	Overtime        int64           `json:"overtime_amount"`
	Bonus           int64           `json:"bonus_amount"`
	KpiBonus        int64           `json:"kpi_bonus_amount"`
	Loan            int64           `json:"loan_deduction"`
	OtherDeductions int64           `json:"other_deductions"`
	UnpaidDays      float64         `json:"unpaid_leave_days"`
	Reimbursement   int64           `json:"non_taxable_reimbursement"`
}

func validMoney(values ...int64) bool {
	for _, v := range values {
		if v < 0 || v > maxSalary {
			return false
		}
	}
	return true
}

// HandleSimulatePayroll runs the real engine with the tenant's parameters and stores nothing.
func (s *Server) HandleSimulatePayroll(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in simulationRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if in.Month < 1 || in.Month > 12 {
		writeError(w, http.StatusBadRequest, "Bulan harus antara 1 dan 12")
		return
	}
	if in.Year == 0 {
		in.Year = time.Now().Year()
	}
	if in.Year < 2000 || in.Year > 2100 || in.UnpaidDays < 0 || in.UnpaidDays > 31 {
		writeError(w, http.StatusBadRequest, "Tahun atau hari tidak berbayar tidak valid")
		return
	}
	if !validMoney(in.Overtime, in.Bonus, in.KpiBonus, in.Loan, in.OtherDeductions, in.Reimbursement) ||
		(in.BaseSalary != nil && (*in.BaseSalary < 0 || *in.BaseSalary > maxSalary)) {
		writeError(w, http.StatusBadRequest, "Nominal harus bilangan bulat rupiah yang valid")
		return
	}
	if in.PTKP != nil {
		if msg := ptkpInputError(*in.PTKP); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	if in.PTKP == nil && in.EmployeeID == "" {
		writeError(w, http.StatusBadRequest, "Status PTKP wajib diisi untuk simulasi tanpa karyawan")
		return
	}
	if in.Allowances != nil {
		if len(*in.Allowances) > 20 {
			writeError(w, http.StatusBadRequest, "Maksimal 20 tunjangan")
			return
		}
		for _, a := range *in.Allowances {
			if a.Amount < 0 || a.Amount > maxSalary {
				writeError(w, http.StatusBadRequest, "Nominal tunjangan tidak valid")
				return
			}
		}
	}

	input := payroll.EmployeeInput{Month: in.Month}
	var baseline *payroll.CalculationResult
	asOf := time.Date(in.Year, time.Month(in.Month)+1, 0, 0, 0, 0, 0, time.UTC)
	rules, err := loadRulesBundleOn(s.DB, claims.CompanyID, asOf)
	if err != nil {
		rulesError(w, r, err)
		return
	}

	if in.EmployeeID != "" {
		var name, ptkp string
		var npwp sql.NullString
		err := s.DB.QueryRow(`SELECT name, ptkp_status, npwp FROM employee_snapshots
			WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`, claims.CompanyID, in.EmployeeID).Scan(&name, &ptkp, &npwp)
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal membaca karyawan")
			return
		}
		var base int64
		if err := s.DB.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2
			AND effective_start_date <= $3 ORDER BY effective_start_date DESC LIMIT 1`, claims.CompanyID, in.EmployeeID, asOf).Scan(&base); err != nil && err != sql.ErrNoRows {
			internalError(w, r, err)
			return
		}

		input.EmployeeExternalID, input.Name, input.PTKPStatus = in.EmployeeID, name, ptkp
		input.HasNPWP = npwp.Valid && npwp.String != ""
		input.BaseSalary = base
		allowances, err := loadAllowancesOn(s.DB, claims.CompanyID, asOf)
		if err != nil {
			internalError(w, r, err)
			return
		}
		input.Allowances = allowances[in.EmployeeID]
		if in.Month == 12 {
			input.IsDecemberOrLeaver = true
			input.PreviousMonthsGross, input.PreviousMonthsTaxWithheld, input.PreviousMonthsDeductiblePension, err =
				s.previousMonths(claims.CompanyID, in.EmployeeID, in.Year, in.Month)
			if err != nil {
				internalError(w, r, err)
				return
			}
		}
		base0, err := payroll.Calculate(input, rules)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		baseline = &base0
	} else if in.Month == 12 {
		input.IsDecemberOrLeaver = true
	}

	if in.PTKP != nil {
		input.PTKPStatus = *in.PTKP
	}
	if in.HasNPWP != nil {
		input.HasNPWP = *in.HasNPWP
	}
	if in.BaseSalary != nil {
		input.BaseSalary = *in.BaseSalary
	}
	if in.Allowances != nil {
		input.Allowances = nil
		for _, a := range *in.Allowances {
			input.Allowances = append(input.Allowances, payroll.Allowance{Code: a.Name, Amount: a.Amount, Taxable: a.Taxable, BPJSBase: a.BPJSBase, Variable: a.Variable})
		}
	}
	input.OvertimeAmount, input.BonusAmount, input.KpiBonusAmount = in.Overtime, in.Bonus, in.KpiBonus
	input.LoanDeduction, input.OtherDeductions, input.UnpaidLeaveDays, input.NonTaxableReimbursement = in.Loan, in.OtherDeductions, in.UnpaidDays, in.Reimbursement

	result, err := payroll.Calculate(input, rules)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"calculation": result, "baseline": baseline, "input": input})
}
