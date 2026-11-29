package http

import (
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/domain/payroll"
)

// A calculation reads each source once for the whole period and hands out per-employee slices from memory, so the
// number of round trips does not depend on headcount. Every reader takes the calculation's own transaction.

type variableInput struct {
	Code   string
	Amount int64
}

type previousTotals struct {
	Gross, Tax, Pension int64
	Months              int
}

type periodInputs struct {
	Variable    map[string][]variableInput
	Adjustments map[string][]payroll.Adjustment
	UnpaidLeave map[string]float64
	Absent      map[string]float64
	Previous    map[string]previousTotals
	// Attendance is filled only when attendance.payroll_integration is on.
	AttendanceOn    bool
	AttendanceRules attendance.RuleSet
	Attendance      map[string]attendance.Summary
}

type leaveSpan struct {
	from, to time.Time
	half     bool
	unpaid   bool
}

func loadVariableInputs(q execer, periodID string) (map[string][]variableInput, error) {
	rows, err := q.Query(`
		SELECT vi.employee_external_id, pc.code, vi.amount
		FROM variable_inputs vi JOIN pay_components pc ON vi.pay_component_id = pc.id
		WHERE vi.period_id = $1`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]variableInput{}
	for rows.Next() {
		var ext string
		var in variableInput
		if err := rows.Scan(&ext, &in.Code, &in.Amount); err != nil {
			return nil, err
		}
		out[ext] = append(out[ext], in)
	}
	return out, rows.Err()
}

func loadAdjustments(q execer, periodID string) (map[string][]payroll.Adjustment, error) {
	rows, err := q.Query(`SELECT employee_external_id, kind, amount FROM payroll_adjustments WHERE period_id = $1 AND cancelled_at IS NULL`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]payroll.Adjustment{}
	for rows.Next() {
		var ext string
		var a payroll.Adjustment
		if err := rows.Scan(&ext, &a.Kind, &a.Amount); err != nil {
			return nil, err
		}
		out[ext] = append(out[ext], a)
	}
	return out, rows.Err()
}

// workdayCalendar answers isWorkday for dates in [from, to] from one settings read and one holidays read.
func workdayCalendar(q execer, companyID string, cfg map[string]interface{}, from, to time.Time) (func(time.Time) bool, error) {
	rows, err := q.Query(`SELECT date FROM holidays WHERE is_active AND date BETWEEN $1 AND $2 AND (company_id IS NULL OR company_id = $3)`, from, to, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holidays := map[string]bool{}
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		holidays[d.Format(dateLayout)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	saturdayRest, _ := cfg["overtime.saturday_is_rest_day"].(bool)
	return func(d time.Time) bool {
		return overtime.DayTypeFor(d, saturdayRest) == overtime.Workday && !holidays[d.Format(dateLayout)]
	}, nil
}

func loadApprovedLeaves(q execer, companyID string, from, to time.Time) (map[string][]leaveSpan, error) {
	rows, err := q.Query(`
		SELECT lr.employee_external_id, lr.start_date, lr.end_date, COALESCE(lr.is_half_day, FALSE), lt.is_paid IS NOT DISTINCT FROM FALSE
		FROM leave_requests lr LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.company_id = $1 AND lr.status = 'approved' AND lr.end_date >= $2 AND lr.start_date <= $3`, companyID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]leaveSpan{}
	for rows.Next() {
		var ext string
		var sp leaveSpan
		if err := rows.Scan(&ext, &sp.from, &sp.to, &sp.half, &sp.unpaid); err != nil {
			return nil, err
		}
		out[ext] = append(out[ext], sp)
	}
	return out, rows.Err()
}

// unpaidDays sums company workdays of unpaid leave clipped to the period; a single-day half-day request counts 0.5.
func unpaidDays(spans []leaveSpan, from, to time.Time, isWorkday func(time.Time) bool) float64 {
	var days float64
	for _, sp := range spans {
		if !sp.unpaid {
			continue
		}
		start, end := sp.from, sp.to
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if !isWorkday(d) {
				continue
			}
			if sp.half && sp.from.Equal(sp.to) {
				days += 0.5
			} else {
				days++
			}
		}
	}
	return days
}

// periodWorkdays lists workdays from the period start to the end or yesterday, whichever is earlier; today is the
// company's business date, so a WITA or WIT company stops at its own yesterday.
func periodWorkdays(from, to, today time.Time, isWorkday func(time.Time) bool) []time.Time {
	last := today.AddDate(0, 0, -1)
	if to.After(last) {
		to = last
	}
	var out []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if isWorkday(d) {
			out = append(out, d)
		}
	}
	return out
}

// loadAbsentDays counts unexcused workdays per employee; employees without a pool record count 0.
func loadAbsentDays(q execer, companyID string, from, to time.Time, workdays []time.Time, leaves map[string][]leaveSpan) (map[string]float64, error) {
	joined := map[string]time.Time{}
	rows, err := q.Query(`SELECT employee_external_id, join_date FROM employee_snapshots WHERE company_id = $1 AND period_id IS NULL`, companyID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var ext string
		var d time.Time
		if err := rows.Scan(&ext, &d); err != nil {
			rows.Close()
			return nil, err
		}
		joined[ext] = d
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	clocked := map[string]map[string]bool{}
	crows, err := q.Query(`SELECT employee_external_id, work_date FROM attendance_records WHERE company_id = $1 AND work_date BETWEEN $2 AND $3 AND clock_in IS NOT NULL`, companyID, from, to)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var ext string
		var d time.Time
		if err := crows.Scan(&ext, &d); err != nil {
			return nil, err
		}
		if clocked[ext] == nil {
			clocked[ext] = map[string]bool{}
		}
		clocked[ext][d.Format(dateLayout)] = true
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}

	out := make(map[string]float64, len(joined))
	for ext, join := range joined {
		spans := leaves[ext]
		onLeave := func(d time.Time) bool {
			for _, sp := range spans {
				if !d.Before(sp.from) && !d.After(sp.to) {
					return true
				}
			}
			return false
		}
		out[ext] = float64(attendance.CountAbsent(workdays, join, clocked[ext], onLeave))
	}
	return out, nil
}

// loadPreviousTotals sums what finished periods of the year already paid and withheld, per employee, for the December reconciliation.
func loadPreviousTotals(q execer, companyID string, year, month int) (map[string]previousTotals, error) {
	rows, err := q.Query(`
		SELECT es.employee_external_id,
		       COALESCE(SUM(pi.gross_income - pi.unpaid_leave_deduction), 0), COALESCE(SUM(pi.pph21_amount), 0),
		       COALESCE(SUM((pi.result_snapshot->'bpjs_result'->>'deductible_pension')::bigint), 0),
		       COUNT(DISTINCT pp.id)
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pp.company_id = $1 AND pp.year = $2 AND pp.month < $3 AND pp.status IN ('locked', 'paid')
		GROUP BY es.employee_external_id`, companyID, year, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]previousTotals{}
	for rows.Next() {
		var ext string
		var p previousTotals
		if err := rows.Scan(&ext, &p.Gross, &p.Tax, &p.Pension, &p.Months); err != nil {
			return nil, err
		}
		out[ext] = p
	}
	return out, rows.Err()
}

type periodWindow struct {
	CompanyID, PeriodID string
	Start, End          time.Time
	Year, Month         int
	Now                 time.Time // zero means time.Now; the HTTP server passes its clock
}

// loadPeriodInputs reads everything a calculation needs per employee, once per period.
func loadPeriodInputs(q execer, w periodWindow, cfg map[string]interface{}, absenceEnabled bool) (periodInputs, error) {
	var in periodInputs
	var err error
	if in.Variable, err = loadVariableInputs(q, w.PeriodID); err != nil {
		return in, err
	}
	if in.Adjustments, err = loadAdjustments(q, w.PeriodID); err != nil {
		return in, err
	}
	isWorkday, err := workdayCalendar(q, w.CompanyID, cfg, w.Start, w.End)
	if err != nil {
		return in, err
	}
	leaves, err := loadApprovedLeaves(q, w.CompanyID, w.Start, w.End)
	if err != nil {
		return in, err
	}
	in.UnpaidLeave = make(map[string]float64, len(leaves))
	for ext, spans := range leaves {
		in.UnpaidLeave[ext] = unpaidDays(spans, w.Start, w.End, isWorkday)
	}
	integration := attendanceIntegrationOn(cfg)
	if absenceEnabled || integration {
		now := w.Now
		if now.IsZero() {
			now = time.Now()
		}
		days := periodWorkdays(w.Start, w.End, businessDate(now, companyZoneOn(q, w.CompanyID)), isWorkday)
		if absenceEnabled {
			if in.Absent, err = loadAbsentDays(q, w.CompanyID, w.Start, w.End, days, leaves); err != nil {
				return in, err
			}
		}
		if integration {
			in.AttendanceOn = true
			if in.AttendanceRules, err = loadAttendanceRuleSetOn(q, w.CompanyID, w.End); err != nil {
				return in, err
			}
			if in.Attendance, err = loadAttendanceSummaries(q, w.CompanyID, "", w.Start, w.End, days, leaves, in.AttendanceRules); err != nil {
				return in, err
			}
		}
	}
	if w.Month == 12 {
		if in.Previous, err = loadPreviousTotals(q, w.CompanyID, w.Year, w.Month); err != nil {
			return in, err
		}
	}
	return in, nil
}
