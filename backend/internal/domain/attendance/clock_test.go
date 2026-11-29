package attendance

import (
	"testing"
	"time"
)

func wib() *time.Location  { return time.FixedZone("WIB", 7*3600) }
func wita() *time.Location { return time.FixedZone("WITA", 8*3600) }
func wit() *time.Location  { return time.FixedZone("WIT", 9*3600) }

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

var defaultPolicy = Policy{BeforeMin: 120, AfterMin: 360, MinWorkMin: 30}

var office = &Shift{Name: "Reguler", StartMin: 480, EndMin: 1020, GraceMin: 10}
var night = &Shift{Name: "Malam", StartMin: 22 * 60, EndMin: 6 * 60, GraceMin: 10}

func at(loc *time.Location, y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, loc)
}

func TestShiftSpan(t *testing.T) {
	d := day(2026, 12, 2)
	s, e := office.Span(d, wib())
	if !s.Equal(at(wib(), 2026, 12, 2, 8, 0)) || !e.Equal(at(wib(), 2026, 12, 2, 17, 0)) {
		t.Errorf("office span %v %v", s, e)
	}
	s, e = night.Span(d, wib())
	if !s.Equal(at(wib(), 2026, 12, 2, 22, 0)) || !e.Equal(at(wib(), 2026, 12, 3, 6, 0)) {
		t.Errorf("night span %v %v", s, e)
	}
	if !night.Overnight() || office.Overnight() {
		t.Error("overnight detection")
	}
	if got := night.DurationMin(); got != 480 {
		t.Errorf("night duration = %d", got)
	}
}

func TestLateAndEarlyAreMeasuredAgainstAbsoluteShiftTimes(t *testing.T) {
	start := at(wib(), 2026, 12, 2, 22, 0)
	if got := LateAt(start.Add(10*time.Minute), start, 10); got != 0 {
		t.Errorf("inside grace = %d", got)
	}
	if got := LateAt(start.Add(11*time.Minute), start, 10); got != 11 {
		t.Errorf("past grace counts from start = %d", got)
	}
	if got := LateAt(start.Add(-30*time.Minute), start, 10); got != 0 {
		t.Errorf("early arrival = %d", got)
	}
	end := at(wib(), 2026, 12, 3, 6, 0)
	if got := EarlyAt(at(wib(), 2026, 12, 3, 5, 0), end); got != 60 {
		t.Errorf("early leave across midnight = %d", got)
	}
	if got := EarlyAt(end.Add(time.Hour), end); got != 0 {
		t.Errorf("late leave = %d", got)
	}
}

func TestEvaluateClockIn(t *testing.T) {
	wed := day(2026, 12, 2)
	base := Day{Date: wed, Shift: office}
	cases := []struct {
		name string
		now  time.Time
		day  Day
		pol  Policy
		code string
	}{
		{"on time", at(wib(), 2026, 12, 2, 8, 0), base, defaultPolicy, ""},
		{"two hours before", at(wib(), 2026, 12, 2, 6, 0), base, defaultPolicy, ""},
		{"too early", at(wib(), 2026, 12, 2, 5, 59), base, defaultPolicy, CodeOutsideWindow},
		{"after the shift ended", at(wib(), 2026, 12, 2, 18, 44), base, defaultPolicy, CodeOutsideWindow},
		{"no shift", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed}, defaultPolicy, CodeNoShift},
		{"rest day", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, RestDay: true}, defaultPolicy, CodeNotWorkday},
		{"rest day with approved overtime", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, RestDay: true, OvertimeApproved: true}, defaultPolicy, ""},
		{"holiday", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, Holiday: "Libur"}, defaultPolicy, CodeHoliday},
		{"holiday with approved overtime", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, Holiday: "Libur", OvertimeApproved: true}, defaultPolicy, ""},
		{"holiday allowed by policy", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, Holiday: "Libur"}, Policy{BeforeMin: 120, AfterMin: 360, MinWorkMin: 30, HolidayAllow: true}, ""},
		{"approved leave", at(wib(), 2026, 12, 2, 8, 0), Day{Date: wed, Shift: office, OnLeave: true}, defaultPolicy, CodeOnLeave},
	}
	for _, c := range cases {
		v := Evaluate(c.now, wib(), ActionIn, c.day, c.pol)
		if c.code == "" && !v.OK {
			t.Errorf("%s: want allowed, got %s %q", c.name, v.Code, v.Message)
		}
		if c.code != "" && v.Code != c.code {
			t.Errorf("%s: want %s got %q ok=%v", c.name, c.code, v.Code, v.OK)
		}
		if !v.OK && v.Message == "" {
			t.Errorf("%s: rejection needs an Indonesian message", c.name)
		}
	}
}

func TestEvaluateClockInLateness(t *testing.T) {
	d := Day{Date: day(2026, 12, 2), Shift: office}
	v := Evaluate(at(wib(), 2026, 12, 2, 8, 30), wib(), ActionIn, d, defaultPolicy)
	if !v.OK || v.Late != 30 {
		t.Errorf("late = %d ok=%v", v.Late, v.OK)
	}
}

func TestEvaluateDuplicatesAndReplay(t *testing.T) {
	d := Day{Date: day(2026, 12, 2), Shift: office}
	in := at(wib(), 2026, 12, 2, 8, 0)
	d.Record = &Record{ClockIn: &in}

	if v := Evaluate(in.Add(3*time.Second), wib(), ActionIn, d, defaultPolicy); !v.OK || !v.Replay {
		t.Errorf("double click must replay: %+v", v)
	}
	if v := Evaluate(in.Add(2*time.Hour), wib(), ActionIn, d, defaultPolicy); v.Code != CodeAlreadyIn {
		t.Errorf("second clock in: %+v", v)
	}
	if v := Evaluate(in.Add(5*time.Minute), wib(), ActionOut, d, defaultPolicy); v.Code != CodeTooSoon {
		t.Errorf("clock out after 5 minutes: %+v", v)
	}
	out := in.Add(9 * time.Hour)
	if v := Evaluate(out, wib(), ActionOut, d, defaultPolicy); !v.OK || v.Early != 0 {
		t.Errorf("clock out: %+v", v)
	}
	closed := Day{Date: d.Date, Shift: office, Record: &Record{ClockIn: &in, ClockOut: &out}}
	if v := Evaluate(out.Add(2*time.Second), wib(), ActionOut, closed, defaultPolicy); !v.OK || !v.Replay {
		t.Errorf("double click on clock out: %+v", v)
	}
	if v := Evaluate(out.Add(time.Hour), wib(), ActionOut, closed, defaultPolicy); v.Code != CodeAlreadyOut {
		t.Errorf("second clock out: %+v", v)
	}
	if v := Evaluate(in, wib(), ActionOut, Day{Date: d.Date, Shift: office}, defaultPolicy); v.Code != CodeNotClockedIn {
		t.Errorf("clock out without clock in: %+v", v)
	}
}

func TestClockOutWindowAndEarlyLeave(t *testing.T) {
	in := at(wib(), 2026, 12, 2, 8, 0)
	d := Day{Date: day(2026, 12, 2), Shift: office, Record: &Record{ClockIn: &in}}
	if v := Evaluate(at(wib(), 2026, 12, 2, 16, 0), wib(), ActionOut, d, defaultPolicy); !v.OK || v.Early != 60 {
		t.Errorf("early leave: %+v", v)
	}
	if v := Evaluate(at(wib(), 2026, 12, 2, 23, 0), wib(), ActionOut, d, defaultPolicy); !v.OK {
		t.Errorf("six hours after end is still inside: %+v", v)
	}
	if v := Evaluate(at(wib(), 2026, 12, 2, 23, 1), wib(), ActionOut, d, defaultPolicy); v.Code != CodeOutsideWindow {
		t.Errorf("past the window: %+v", v)
	}
}

func TestSnapshotOfTheRecordBeatsTheCurrentShift(t *testing.T) {
	in := at(wib(), 2026, 12, 2, 8, 0)
	edited := &Shift{StartMin: 600, EndMin: 1140} // 10:00-19:00 after the shift was edited
	d := Day{Date: day(2026, 12, 2), Shift: edited, RecordShift: office, Record: &Record{ClockIn: &in}}
	v := Evaluate(at(wib(), 2026, 12, 2, 16, 0), wib(), ActionOut, d, defaultPolicy)
	if !v.OK || v.Early != 60 {
		t.Errorf("early leave must use the snapshot 08-17: %+v", v)
	}
}

func TestNightShiftCrossesMidnight(t *testing.T) {
	d := day(2026, 12, 2)
	today := Day{Date: d, Shift: night}
	if v := Evaluate(at(wib(), 2026, 12, 2, 22, 5), wib(), ActionIn, today, defaultPolicy); !v.OK || v.Late != 0 {
		t.Errorf("clock in: %+v", v)
	}
	if v := Evaluate(at(wib(), 2026, 12, 2, 20, 0), wib(), ActionIn, today, defaultPolicy); !v.OK {
		t.Errorf("window opens two hours before: %+v", v)
	}
	if v := Evaluate(at(wib(), 2026, 12, 3, 6, 1), wib(), ActionIn, today, defaultPolicy); v.Code != CodeOutsideWindow {
		t.Errorf("after the shift: %+v", v)
	}
	in := at(wib(), 2026, 12, 2, 22, 5)
	open := Day{Date: d, Shift: night, Record: &Record{ClockIn: &in}}
	v := Evaluate(at(wib(), 2026, 12, 3, 5, 0), wib(), ActionOut, open, defaultPolicy)
	if !v.OK || v.Early != 60 {
		t.Errorf("clock out after midnight: %+v", v)
	}
}

func TestChooseDayForNightShift(t *testing.T) {
	yesterday := Day{Date: day(2026, 12, 2), Shift: night}
	today := Day{Date: day(2026, 12, 3), Shift: night}
	tomorrow := Day{Date: day(2026, 12, 4), Shift: night}
	now := at(wib(), 2026, 12, 3, 1, 0)
	if got := ChooseDay(now, wib(), ActionIn, yesterday, today, tomorrow, defaultPolicy); !got.Date.Equal(yesterday.Date) {
		t.Errorf("01:00 clock in belongs to the shift that started yesterday, got %v", got.Date)
	}
	in := at(wib(), 2026, 12, 2, 22, 0)
	yesterday.Record = &Record{ClockIn: &in}
	if got := ChooseDay(at(wib(), 2026, 12, 3, 5, 55), wib(), ActionOut, yesterday, today, tomorrow, defaultPolicy); !got.Date.Equal(yesterday.Date) {
		t.Errorf("clock out joins the open record of yesterday, got %v", got.Date)
	}
	if got := ChooseDay(at(wib(), 2026, 12, 3, 21, 0), wib(), ActionIn, yesterday, today, tomorrow, defaultPolicy); !got.Date.Equal(today.Date) {
		t.Errorf("21:00 clock in is for today's shift, got %v", got.Date)
	}
	// a window that opens before midnight belongs to the next calendar day's shift
	early := &Shift{StartMin: 30, EndMin: 8 * 60}
	got := ChooseDay(at(wib(), 2026, 12, 3, 23, 0), wib(), ActionIn, Day{Date: day(2026, 12, 2), Shift: early}, Day{Date: day(2026, 12, 3), Shift: early}, Day{Date: day(2026, 12, 4), Shift: early}, defaultPolicy)
	if !got.Date.Equal(day(2026, 12, 4)) {
		t.Errorf("23:00 for a 00:30 shift is tomorrow's work date, got %v", got.Date)
	}
}

func TestBusinessDateFollowsTheCompanyZone(t *testing.T) {
	// 2026-12-02 16:30 UTC is 23:30 WIB, 00:30 WITA and 01:30 WIT on the next day.
	instant := time.Date(2026, 12, 2, 16, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		loc  *time.Location
		want string
	}{{wib(), "2026-12-02"}, {wita(), "2026-12-03"}, {wit(), "2026-12-03"}} {
		if got := WorkDate(instant, c.loc).Format("2006-01-02"); got != c.want {
			t.Errorf("%v: %s want %s", c.loc, got, c.want)
		}
	}
}

func TestValidTimezone(t *testing.T) {
	for _, ok := range []string{"Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura"} {
		if _, err := LoadZone(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "WIB", "Mars/Olympus", "Local", "../etc"} {
		if _, err := LoadZone(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
