package http

import (
	"database/sql"
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/payroll"
)

const (
	settingPayrollIntegration = "attendance.payroll_integration"
	settingOvertimeVerify     = "attendance.overtime_verify"
	integrationRules          = "rules"
	overtimeCapToAttendance   = "cap_to_attendance"
)

func attendanceIntegrationOn(cfg map[string]interface{}) bool {
	v, _ := cfg[settingPayrollIntegration].(string)
	return v == integrationRules
}

// loadAttendanceRuleSetOn returns the rule version in force on asOf: the newest header on or before it, with its rows.
// No header means no rules (an empty set), never an error: integration on with nothing configured changes no pay.
func loadAttendanceRuleSetOn(q execer, companyID string, asOf time.Time) (attendance.RuleSet, error) {
	var rs attendance.RuleSet
	var from sql.NullString
	if err := q.QueryRow(`SELECT max(effective_start)::text FROM attendance_rule_versions WHERE company_id = $1 AND effective_start <= $2::date`,
		companyID, asOf.Format(dateLayout)).Scan(&from); err != nil {
		return rs, err
	}
	if !from.Valid {
		return rs, nil
	}
	rs.Version = from.String
	var err error
	if rs.Deductions, err = loadDeductionRules(q, companyID, rs.Version); err != nil {
		return rs, err
	}
	rs.Allowances, err = loadAllowanceRules(q, companyID, rs.Version)
	return rs, err
}

func loadDeductionRules(q execer, companyID, version string) ([]attendance.DeductionRule, error) {
	rows, err := q.Query(`SELECT kind, method, value, grace_minutes, monthly_cap FROM attendance_deduction_rules
		WHERE company_id = $1 AND effective_start = $2::date ORDER BY kind`, companyID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []attendance.DeductionRule{}
	for rows.Next() {
		var r attendance.DeductionRule
		var cap sql.NullInt64
		if err := rows.Scan(&r.Kind, &r.Method, &r.Value, &r.GraceMinutes, &cap); err != nil {
			return nil, err
		}
		if cap.Valid {
			v := cap.Int64
			r.MonthlyCap = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadAllowanceRules(q execer, companyID, version string) ([]attendance.AllowanceRule, error) {
	rows, err := q.Query(`SELECT name, amount, applies_to FROM attendance_allowance_rules
		WHERE company_id = $1 AND effective_start = $2::date ORDER BY name`, companyID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []attendance.AllowanceRule{}
	for rows.Next() {
		var r attendance.AllowanceRule
		if err := rows.Scan(&r.Name, &r.Amount, &r.AppliesTo); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// loadJoinDates reads the employee pool; ext "" means everyone.
func loadJoinDates(q execer, companyID, ext string) (map[string]time.Time, error) {
	rows, err := q.Query(`SELECT employee_external_id, join_date FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL AND ($2 = '' OR employee_external_id = $2)`, companyID, ext)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var ext string
		var d time.Time
		if err := rows.Scan(&ext, &d); err != nil {
			return nil, err
		}
		out[ext] = d
	}
	return out, rows.Err()
}

// loadAttendanceFacts reads the daily records in [from, to] once, keyed employee then date; ext "" means everyone.
func loadAttendanceFacts(q execer, companyID, ext string, from, to time.Time) (map[string]map[string]attendance.DayFact, error) {
	rows, err := q.Query(`SELECT employee_external_id, work_date, clock_in IS NOT NULL, late_minutes, early_leave_minutes
		FROM attendance_records WHERE company_id = $1 AND work_date BETWEEN $2 AND $3 AND ($4 = '' OR employee_external_id = $4)`, companyID, from, to, ext)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]attendance.DayFact{}
	for rows.Next() {
		var ext string
		var d time.Time
		var f attendance.DayFact
		if err := rows.Scan(&ext, &d, &f.ClockedIn, &f.LateMinutes, &f.EarlyLeaveMinutes); err != nil {
			return nil, err
		}
		if out[ext] == nil {
			out[ext] = map[string]attendance.DayFact{}
		}
		out[ext][d.Format(dateLayout)] = f
	}
	return out, rows.Err()
}

// loadAttendanceSummaries summarizes every employee of the company for the period in three reads, whatever the headcount.
func loadAttendanceSummaries(q execer, companyID, ext string, from, to time.Time, workdays []time.Time, leaves map[string][]leaveSpan, rs attendance.RuleSet) (map[string]attendance.Summary, error) {
	joined, err := loadJoinDates(q, companyID, ext)
	if err != nil {
		return nil, err
	}
	facts, err := loadAttendanceFacts(q, companyID, ext, from, to)
	if err != nil {
		return nil, err
	}
	lateGrace, earlyGrace := rs.GraceFor(attendance.KindLate), rs.GraceFor(attendance.KindEarlyLeave)
	out := make(map[string]attendance.Summary, len(joined))
	for who, join := range joined {
		spans := leaves[who]
		onLeave := func(d time.Time) bool {
			for _, sp := range spans {
				if !d.Before(sp.from) && !d.After(sp.to) {
					return true
				}
			}
			return false
		}
		out[who] = attendance.Summarize(workdays, join, facts[who], onLeave, lateGrace, earlyGrace)
	}
	return out, nil
}

// divisorOrDefault mirrors the engine's fallback so a percent-of-daily-wage rule uses the same day value as unpaid leave.
func divisorOrDefault(d int) int {
	if d <= 0 {
		return 21
	}
	return d
}

// withAttendanceAllowance appends the attendance allowance as a taxable variable allowance without touching the
// shared per-employee slice. It is taxable and outside the BPJS base (Ruling: variable pay, not fixed wage).
func withAttendanceAllowance(list []payroll.Allowance, snap *attendance.PayrollSnapshot) []payroll.Allowance {
	if snap == nil || snap.AllowanceTotal <= 0 {
		return list
	}
	out := make([]payroll.Allowance, 0, len(list)+1)
	out = append(out, list...)
	return append(out, payroll.Allowance{Code: "ALLOW_ATTENDANCE", Amount: snap.AllowanceTotal, Taxable: true, Variable: true})
}
