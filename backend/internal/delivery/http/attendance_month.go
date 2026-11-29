package http

import (
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
)

// monthAttendance is the attendance of a month as payroll would count it, read once for the whole company (or one
// employee when ext is set). It is shared by the recap, the portal summary and the rule preview.
type monthAttendance struct {
	From, To    time.Time
	Rules       attendance.RuleSet
	Integration bool
	Divisor     int
	Summaries   map[string]attendance.Summary
}

// loadMonthAttendance counts workdays up to yesterday in the company zone, like a payroll calculation does. A nil
// override uses the rules in force at month end when the integration is on and no rules otherwise.
func (s *Server) loadMonthAttendance(companyID, ext string, from, to time.Time, override *attendance.RuleSet) (monthAttendance, error) {
	out := monthAttendance{From: from, To: to}
	cfg, err := loadSettingsOn(s.DB, companyID)
	if err != nil {
		return out, err
	}
	out.Integration = attendanceIntegrationOn(cfg)
	out.Divisor = divisorOrDefault(int(num(cfg, "payroll.unpaid_leave_divisor")))
	switch {
	case override != nil:
		out.Rules = *override
	case out.Integration:
		if out.Rules, err = loadAttendanceRuleSetOn(s.DB, companyID, to); err != nil {
			return out, err
		}
	}
	isWorkday, err := workdayCalendar(s.DB, companyID, cfg, from, to)
	if err != nil {
		return out, err
	}
	leaves, err := loadApprovedLeaves(s.DB, companyID, from, to)
	if err != nil {
		return out, err
	}
	today := businessDate(s.now(), s.companyZone(companyID))
	days := periodWorkdays(from, to, today, isWorkday)
	out.Summaries, err = loadAttendanceSummaries(s.DB, companyID, ext, from, to, days, leaves, out.Rules)
	return out, err
}

// estimate applies the month's rules to one employee. Without a salary no percent-of-wage rule can be priced.
func (m monthAttendance) estimate(ext string, salary int64) attendance.PayrollSnapshot {
	return attendance.BuildPayroll(m.Rules, m.Summaries[ext], salary, m.Divisor, false)
}
