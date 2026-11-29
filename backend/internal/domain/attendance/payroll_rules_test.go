package attendance

import (
	"testing"
	"time"
)

func dt(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func TestSummarizeCountsWorkdaysLateEarlyAndExcludesLeaveAndHolidays(t *testing.T) {
	workdays := []time.Time{dt("2026-03-02"), dt("2026-03-03"), dt("2026-03-04"), dt("2026-03-05"), dt("2026-03-06")}
	facts := map[string]DayFact{
		"2026-03-02": {ClockedIn: true},
		"2026-03-03": {ClockedIn: true, LateMinutes: 5},
		"2026-03-04": {ClockedIn: true, LateMinutes: 40, EarlyLeaveMinutes: 20},
		"2026-03-05": {ClockedIn: true, LateMinutes: 30}, // on approved leave: excluded
		"2026-03-07": {ClockedIn: true, LateMinutes: 99}, // not a workday: excluded
	}
	onLeave := func(d time.Time) bool { return d.Equal(dt("2026-03-05")) }
	s := Summarize(workdays, dt("2020-01-01"), facts, onLeave, 10, 10)

	if s.WorkDays != 4 || s.PresentDays != 3 {
		t.Fatalf("workdays/present = %d/%d, want 4/3", s.WorkDays, s.PresentDays)
	}
	if s.LateCount != 1 || s.LateMinutes != 40 {
		t.Errorf("late = %d incidents %d min, want 1 / 40 (5 min is inside the rule grace)", s.LateCount, s.LateMinutes)
	}
	if s.EarlyCount != 1 || s.EarlyMinutes != 20 {
		t.Errorf("early = %d / %d, want 1 / 20", s.EarlyCount, s.EarlyMinutes)
	}
	if s.LeaveDays != 1 || s.AbsentDays != 1 {
		t.Errorf("leave/absent = %d/%d, want 1/1 (03-05 leave, 03-06 no record)", s.LeaveDays, s.AbsentDays)
	}
	if s.OnTimeDays != 1 {
		t.Errorf("on-time days = %d, want 1 (late_minutes = 0 only)", s.OnTimeDays)
	}
}

func TestSummarizeIgnoresDaysBeforeJoin(t *testing.T) {
	workdays := []time.Time{dt("2026-03-02"), dt("2026-03-03")}
	facts := map[string]DayFact{"2026-03-02": {ClockedIn: true, LateMinutes: 50}, "2026-03-03": {ClockedIn: true}}
	s := Summarize(workdays, dt("2026-03-03"), facts, func(time.Time) bool { return false }, 0, 0)
	if s.WorkDays != 1 || s.PresentDays != 1 || s.LateCount != 0 {
		t.Errorf("got %+v", s)
	}
}

func TestDeductionMethods(t *testing.T) {
	s := Summary{LateCount: 3, LateMinutes: 90, EarlyCount: 2, EarlyMinutes: 40}
	cases := []struct {
		name string
		rule DeductionRule
		want int64
	}{
		{"fixed per incident", DeductionRule{Kind: KindLate, Method: MethodFixedPerIncident, Value: 25000}, 75000},
		{"per minute", DeductionRule{Kind: KindLate, Method: MethodPerMinute, Value: 1000}, 90000},
		{"percent of daily wage per incident", DeductionRule{Kind: KindLate, Method: MethodPercentOfDailyWage, Value: 5000}, 3 * 500000},
		{"capped", DeductionRule{Kind: KindLate, Method: MethodPerMinute, Value: 1000, MonthlyCap: ptr(50000)}, 50000},
		{"early leave uses its own counters", DeductionRule{Kind: KindEarlyLeave, Method: MethodPerMinute, Value: 500}, 20000},
		{"zero value", DeductionRule{Kind: KindLate, Method: MethodPerMinute, Value: 0}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// monthly wage 10,000,000 / divisor 10 = 1,000,000 a day, so 50% = 500,000.
			if got := Deduction(c.rule, s, 10_000_000, 10); got != c.want {
				t.Errorf("got %d want %d", got, c.want)
			}
		})
	}
}

func TestDeductionRoundsPercentHalfUpAndSurvivesLargeWages(t *testing.T) {
	s := Summary{LateCount: 1}
	r := DeductionRule{Kind: KindLate, Method: MethodPercentOfDailyWage, Value: 3333}
	if got := Deduction(r, s, 1_000_000, 21); got != 15871 { // 1,000,000 * 0.3333 / 21 = 15871.43
		t.Errorf("got %d want 15871", got)
	}
	big := Summary{LateCount: 31}
	if got := Deduction(DeductionRule{Kind: KindLate, Method: MethodPercentOfDailyWage, Value: 10000}, big, 999_999_999_999, 1); got != 31*999_999_999_999 {
		t.Errorf("overflow: got %d", got)
	}
}

func TestDeductionWithoutDivisorIsZeroForPercent(t *testing.T) {
	if got := Deduction(DeductionRule{Kind: KindLate, Method: MethodPercentOfDailyWage, Value: 5000}, Summary{LateCount: 2}, 1_000_000, 0); got != 0 {
		t.Errorf("got %d", got)
	}
}

func TestAllowanceAmount(t *testing.T) {
	s := Summary{PresentDays: 20, OnTimeDays: 15}
	if got := AllowanceAmount(AllowanceRule{Amount: 10000, AppliesTo: AppliesPresentDay}, s); got != 200000 {
		t.Errorf("present_day: %d", got)
	}
	if got := AllowanceAmount(AllowanceRule{Amount: 10000, AppliesTo: AppliesOnTimeDay}, s); got != 150000 {
		t.Errorf("on_time_day: %d", got)
	}
}

func TestValidateDeductionRule(t *testing.T) {
	ok := DeductionRule{Kind: KindLate, Method: MethodPerMinute, Value: 100}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []DeductionRule{
		{Kind: "x", Method: MethodPerMinute, Value: 1},
		{Kind: KindLate, Method: "x", Value: 1},
		{Kind: KindLate, Method: MethodPerMinute, Value: -1},
		{Kind: KindLate, Method: MethodPercentOfDailyWage, Value: 10001},
		{Kind: KindLate, Method: MethodPerMinute, Value: 1, GraceMinutes: -1},
		{Kind: KindLate, Method: MethodPerMinute, Value: 1, MonthlyCap: ptr(-5)},
		{Kind: KindAbsent, Method: MethodFixedPerIncident, Value: 1},
	}
	for i, r := range bad {
		if r.Validate() == nil {
			t.Errorf("case %d should be invalid: %+v", i, r)
		}
	}
}

func ptr(n int64) *int64 { return &n }

func TestBuildPayrollProducesLinesAndTotals(t *testing.T) {
	rules := RuleSet{
		Version: "2026-01-01",
		Deductions: []DeductionRule{
			{Kind: KindLate, Method: MethodFixedPerIncident, Value: 10000, GraceMinutes: 10},
			{Kind: KindEarlyLeave, Method: MethodPerMinute, Value: 0},
		},
		Allowances: []AllowanceRule{{Name: "Tunjangan Kehadiran", Amount: 5000, AppliesTo: AppliesPresentDay}},
	}
	s := Summary{WorkDays: 20, PresentDays: 18, OnTimeDays: 15, LateCount: 3, LateMinutes: 60}
	got := BuildPayroll(rules, s, 8_400_000, 21, true)
	if got.DeductionTotal != 30000 || len(got.Deductions) != 1 || got.Deductions[0].Code != "DED_LATE" {
		t.Errorf("deductions: %+v", got)
	}
	if got.AllowanceTotal != 90000 || len(got.Allowances) != 1 || got.Allowances[0].Code != "ALLOW_ATTENDANCE" {
		t.Errorf("allowances: %+v", got)
	}
	if got.RulesVersion != "2026-01-01" || !got.AbsentDeducted {
		t.Errorf("meta: %+v", got)
	}
}

func TestBuildPayrollWithNoRulesStillReportsTheCounts(t *testing.T) {
	got := BuildPayroll(RuleSet{}, Summary{WorkDays: 5, PresentDays: 5}, 1_000_000, 21, false)
	if got.DeductionTotal != 0 || got.AllowanceTotal != 0 || got.WorkDays != 5 || got.RulesVersion != "" {
		t.Errorf("got %+v", got)
	}
}

func TestOutsideShiftMinutes(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	at := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02 15:04", s, loc); return v }
	cases := []struct {
		name     string
		in, out  string
		start    int
		end      int
		workday  bool
		want     int
		hasClock bool
	}{
		{"two hours after the shift", "2026-03-02 08:00", "2026-03-02 19:00", 480, 1020, true, 120, true},
		{"early arrival counts as outside", "2026-03-02 07:00", "2026-03-02 17:00", 480, 1020, true, 60, true},
		{"inside the shift only", "2026-03-02 08:00", "2026-03-02 17:00", 480, 1020, true, 0, true},
		{"rest day is all outside", "2026-03-07 09:00", "2026-03-07 13:00", 480, 1020, false, 240, true},
		{"overnight shift worked as scheduled", "2026-03-02 22:00", "2026-03-03 06:00", 1320, 360, true, 0, true},
		{"overnight shift plus extra morning", "2026-03-02 22:00", "2026-03-03 08:00", 1320, 360, true, 120, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := OutsideShiftMinutes(at(c.in), at(c.out), dt(c.in[:10]), c.start, c.end, loc, c.workday)
			if got != c.want {
				t.Errorf("got %d want %d", got, c.want)
			}
		})
	}
}

func TestCapOvertimeMinutes(t *testing.T) {
	if got := CapOvertimeMinutes(150, 90); got != 90 {
		t.Errorf("cap below approved: %d", got)
	}
	if got := CapOvertimeMinutes(60, 200); got != 60 {
		t.Errorf("approved below cap: %d", got)
	}
	if got := CapOvertimeMinutes(60, -5); got != 0 {
		t.Errorf("negative outside: %d", got)
	}
}

func TestTeamStatus(t *testing.T) {
	cases := []struct {
		name                    string
		workday, leave, in, out bool
		late                    int
		want                    string
	}{
		{"on approved leave", true, true, false, false, 0, TeamLeave},
		{"holiday without a clock-in", false, false, false, false, 0, TeamOff},
		{"workday not clocked in yet", true, false, false, false, 0, TeamNotYet},
		{"clocked in on time", true, false, true, false, 0, TeamOnTime},
		{"clocked in late", true, false, true, false, 12, TeamLate},
		{"already clocked out", true, false, true, true, 12, TeamDone},
		{"rest day with overtime clock-in", false, false, true, false, 0, TeamOnTime},
	}
	for _, c := range cases {
		if got := TeamStatus(c.workday, c.leave, c.in, c.out, c.late); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}
