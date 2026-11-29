package attendance

import (
	"errors"
	"time"
)

const (
	KindLate       = "late"
	KindEarlyLeave = "early_leave"
	KindAbsent     = "absent"

	MethodFixedPerIncident   = "fixed_per_incident"
	MethodPerMinute          = "per_minute"
	MethodPercentOfDailyWage = "percent_of_daily_wage"

	AppliesPresentDay = "present_day"
	AppliesOnTimeDay  = "on_time_day"

	maxRuleAmount      = 999_999_999_999
	maxPercentBasis    = 10_000
	maxRuleGraceMinute = 240
)

// DeductionRule is one row of an effective-dated attendance deduction rule set. For percent_of_daily_wage Value is
// basis points of one day's wage per incident (10000 = 100%).
type DeductionRule struct {
	Kind         string `json:"kind"`
	Method       string `json:"method"`
	Value        int64  `json:"value"`
	GraceMinutes int    `json:"grace_minutes"`
	MonthlyCap   *int64 `json:"monthly_cap"`
}

// AllowanceRule pays Amount per qualifying day.
type AllowanceRule struct {
	Name      string `json:"name"`
	Amount    int64  `json:"amount"`
	AppliesTo string `json:"applies_to"`
}

// DayFact is what the daily attendance record says about one date.
type DayFact struct {
	ClockedIn         bool
	LateMinutes       int
	EarlyLeaveMinutes int
}

// Summary is one employee's month as payroll sees it. AbsentDays (workdays with neither a clock-in nor approved
// leave) is informational: the absence deduction stays with its own setting and never feeds a rule here.
type Summary struct {
	WorkDays     int `json:"work_days"`
	PresentDays  int `json:"present_days"`
	OnTimeDays   int `json:"on_time_days"`
	LateCount    int `json:"late_count"`
	LateMinutes  int `json:"late_minutes"`
	EarlyCount   int `json:"early_leave_count"`
	EarlyMinutes int `json:"early_leave_minutes"`
	LeaveDays    int `json:"leave_days"`
	AbsentDays   int `json:"absent_days"`
}

// Summarize counts one employee's attendance over the period's company workdays. Days before the join date and days
// on approved leave are excluded, so a clock-in on a holiday or a leave day earns and costs nothing. An incident is a
// day whose recorded minutes exceed the rule's own grace (the shift grace was already applied when the minutes were stored).
func Summarize(workdays []time.Time, joined time.Time, facts map[string]DayFact, onLeave func(time.Time) bool, lateGrace, earlyGrace int) Summary {
	var s Summary
	for _, d := range workdays {
		if d.Before(joined) {
			continue
		}
		if onLeave(d) {
			s.LeaveDays++
			continue
		}
		s.WorkDays++
		f, ok := facts[d.Format("2006-01-02")]
		if !ok || !f.ClockedIn {
			s.AbsentDays++
			continue
		}
		s.PresentDays++
		if f.LateMinutes == 0 {
			s.OnTimeDays++
		}
		if f.LateMinutes > lateGrace {
			s.LateCount++
			s.LateMinutes += f.LateMinutes
		}
		if f.EarlyLeaveMinutes > earlyGrace {
			s.EarlyCount++
			s.EarlyMinutes += f.EarlyLeaveMinutes
		}
	}
	return s
}

// Validate rejects rules the database CHECKs would also refuse, with Indonesian text for the API.
func (r DeductionRule) Validate() error {
	switch r.Kind {
	case KindLate, KindEarlyLeave:
	case KindAbsent:
		return errors.New("Potongan tidak hadir (alpa) tidak diatur di sini. Aktifkan pengaturan potong gaji tidak hadir tanpa keterangan.")
	default:
		return errors.New("Jenis potongan tidak dikenal")
	}
	switch r.Method {
	case MethodFixedPerIncident, MethodPerMinute, MethodPercentOfDailyWage:
	default:
		return errors.New("Metode potongan tidak dikenal")
	}
	if r.Value < 0 || r.Value > maxRuleAmount {
		return errors.New("Nilai potongan harus bilangan bulat nol atau lebih")
	}
	if r.Method == MethodPercentOfDailyWage && r.Value > maxPercentBasis {
		return errors.New("Persentase upah harian tidak boleh melebihi 100%")
	}
	if r.GraceMinutes < 0 || r.GraceMinutes > maxRuleGraceMinute {
		return errors.New("Toleransi harus antara 0 dan 240 menit")
	}
	if r.MonthlyCap != nil && (*r.MonthlyCap < 0 || *r.MonthlyCap > maxRuleAmount) {
		return errors.New("Batas potongan per bulan tidak valid")
	}
	return nil
}

// Validate rejects allowance rules the database would also refuse.
func (r AllowanceRule) Validate() error {
	if len(r.Name) == 0 || len([]rune(r.Name)) > 100 {
		return errors.New("Nama tunjangan wajib diisi (maksimal 100 karakter)")
	}
	if r.Amount < 1 || r.Amount > maxRuleAmount {
		return errors.New("Nominal tunjangan harus bilangan bulat rupiah lebih dari nol")
	}
	if r.AppliesTo != AppliesPresentDay && r.AppliesTo != AppliesOnTimeDay {
		return errors.New("Dasar tunjangan harus hari hadir atau hari tepat waktu")
	}
	return nil
}

// Deduction is the rupiah to withhold for one rule. monthlyWage/divisor is the daily wage; the percent method
// is integer half-up so the result never depends on float rounding.
func Deduction(r DeductionRule, s Summary, monthlyWage int64, divisor int) int64 {
	incidents, minutes := s.LateCount, s.LateMinutes
	if r.Kind == KindEarlyLeave {
		incidents, minutes = s.EarlyCount, s.EarlyMinutes
	}
	var total int64
	switch r.Method {
	case MethodFixedPerIncident:
		total = r.Value * int64(incidents)
	case MethodPerMinute:
		total = r.Value * int64(minutes)
	case MethodPercentOfDailyWage:
		if divisor <= 0 {
			return 0
		}
		num := monthlyWage * r.Value * int64(incidents)
		den := int64(divisor) * maxPercentBasis
		total = (2*num + den) / (2 * den)
	}
	if r.MonthlyCap != nil && total > *r.MonthlyCap {
		total = *r.MonthlyCap
	}
	return total
}

// AllowanceAmount is the rupiah an allowance rule pays for the summarized month.
func AllowanceAmount(r AllowanceRule, s Summary) int64 {
	if r.AppliesTo == AppliesOnTimeDay {
		return r.Amount * int64(s.OnTimeDays)
	}
	return r.Amount * int64(s.PresentDays)
}

// PayrollLine is one attendance-driven line on a payslip.
type PayrollLine struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
}

// PayrollSnapshot is stored in result_snapshot.attendance: the month's counts, the rule version applied and every line
// that changed the pay, so a locked period can show exactly what was paid and why.
type PayrollSnapshot struct {
	Summary
	RulesVersion   string        `json:"rules_version,omitempty"`
	Deductions     []PayrollLine `json:"deductions,omitempty"`
	Allowances     []PayrollLine `json:"allowances,omitempty"`
	DeductionTotal int64         `json:"deduction_total"`
	AllowanceTotal int64         `json:"allowance_total"`
	AbsentDeducted bool          `json:"absent_deducted"`
}

// RuleSet is one version of a company's attendance payroll rules.
type RuleSet struct {
	Version    string          `json:"version"`
	Deductions []DeductionRule `json:"deductions"`
	Allowances []AllowanceRule `json:"allowances"`
}

// GraceFor returns the rule grace for a kind, 0 when the version has no such rule.
func (rs RuleSet) GraceFor(kind string) int {
	for _, d := range rs.Deductions {
		if d.Kind == kind {
			return d.GraceMinutes
		}
	}
	return 0
}

var deductionLabels = map[string]PayrollLine{
	KindLate:       {Code: "DED_LATE", Label: "Potongan keterlambatan"},
	KindEarlyLeave: {Code: "DED_EARLY", Label: "Potongan pulang lebih awal"},
}

// BuildPayroll applies a rule set to one employee's summary. Deductions are returned as withheld after tax and
// allowances as taxable variable pay; zero-rupiah lines are dropped.
func BuildPayroll(rs RuleSet, s Summary, monthlyWage int64, divisor int, absentDeducted bool) PayrollSnapshot {
	out := PayrollSnapshot{Summary: s, RulesVersion: rs.Version, AbsentDeducted: absentDeducted}
	for _, r := range rs.Deductions {
		meta, ok := deductionLabels[r.Kind]
		if !ok {
			continue
		}
		if amt := Deduction(r, s, monthlyWage, divisor); amt > 0 {
			meta.Amount = amt
			out.Deductions = append(out.Deductions, meta)
			out.DeductionTotal += amt
		}
	}
	for _, r := range rs.Allowances {
		if amt := AllowanceAmount(r, s); amt > 0 {
			out.Allowances = append(out.Allowances, PayrollLine{Code: "ALLOW_ATTENDANCE", Label: r.Name, Amount: amt})
			out.AllowanceTotal += amt
		}
	}
	return out
}

// OutsideShiftMinutes is how long the employee worked outside the scheduled shift on a work date. On a rest day or
// holiday (workday false) the whole worked span counts. The shift window is anchored to the work date in the company
// zone; an end at or before the start means it finishes the next day.
func OutsideShiftMinutes(in, out, date time.Time, startMin, endMin int, loc *time.Location, workday bool) int {
	if !out.After(in) {
		return 0
	}
	worked := int(out.Sub(in).Minutes())
	if !workday {
		return worked
	}
	y, m, d := date.Date()
	shiftStart := time.Date(y, m, d, startMin/60, startMin%60, 0, 0, loc)
	length := endMin - startMin
	if length <= 0 {
		length += 24 * 60
	}
	shiftEnd := shiftStart.Add(time.Duration(length) * time.Minute)
	lo, hi := in, out
	if shiftStart.After(lo) {
		lo = shiftStart
	}
	if shiftEnd.Before(hi) {
		hi = shiftEnd
	}
	overlap := 0
	if hi.After(lo) {
		overlap = int(hi.Sub(lo).Minutes())
	}
	return worked - overlap
}

// CapOvertimeMinutes pays the smaller of the approved minutes and the minutes the attendance shows.
func CapOvertimeMinutes(approved, outside int) int {
	if outside < 0 {
		outside = 0
	}
	if approved < outside {
		return approved
	}
	return outside
}

const (
	TeamLeave  = "leave"
	TeamOff    = "off"
	TeamNotYet = "not_yet"
	TeamOnTime = "on_time"
	TeamLate   = "late"
	TeamDone   = "done"
)

// TeamStatus is the manager's one-word view of an employee's day so far. A clock-in always wins over leave or a
// holiday, because the person is demonstrably at work.
func TeamStatus(workday, onLeave, clockedIn, clockedOut bool, lateMinutes int) string {
	switch {
	case clockedOut:
		return TeamDone
	case clockedIn && lateMinutes > 0:
		return TeamLate
	case clockedIn:
		return TeamOnTime
	case onLeave:
		return TeamLeave
	case !workday:
		return TeamOff
	}
	return TeamNotYet
}
