package attendance

import (
	"testing"
	"time"
)

func TestLateMinutes(t *testing.T) {
	cases := []struct {
		name             string
		in, start, grace int
		want             int
	}{
		{"on time", 480, 480, 10, 0},
		{"inside grace", 488, 480, 10, 0},
		{"exactly at grace", 490, 480, 10, 0},
		{"one minute past grace counts from the start", 491, 480, 10, 11},
		{"early", 450, 480, 10, 0},
		{"no grace", 481, 480, 0, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LateMinutes(c.in, c.start, c.grace); got != c.want {
				t.Errorf("got %d want %d", got, c.want)
			}
		})
	}
}

func TestEarlyLeaveMinutes(t *testing.T) {
	if got := EarlyLeaveMinutes(1000, 1020); got != 20 {
		t.Errorf("got %d", got)
	}
	if got := EarlyLeaveMinutes(1030, 1020); got != 0 {
		t.Errorf("staying later is not early: %d", got)
	}
}

func TestStatus(t *testing.T) {
	cases := []struct {
		name                            string
		workday, leave, clockedIn, past bool
		late                            int
		want                            string
	}{
		{"weekend", false, false, false, true, 0, StatusOff},
		{"weekend with a clock-in still counts", false, false, true, true, 0, StatusPresent},
		{"on leave", true, true, false, true, 0, StatusLeave},
		{"present", true, false, true, true, 0, StatusPresent},
		{"late", true, false, true, true, 12, StatusLate},
		{"no clock-in after the day is over", true, false, false, true, 0, StatusAbsent},
		{"no clock-in yet today", true, false, false, false, 0, StatusPending},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Status(c.workday, c.leave, c.clockedIn, c.late, c.past); got != c.want {
				t.Errorf("got %s want %s", got, c.want)
			}
		})
	}
}

func TestMinutesOfDayAndWorked(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	in := time.Date(2026, 11, 27, 8, 5, 0, 0, loc)
	if got := MinutesOfDay(in.UTC(), loc); got != 485 {
		t.Errorf("minutes of day in local time = %d", got)
	}
	out := time.Date(2026, 11, 27, 17, 20, 0, 0, loc)
	if got := WorkedMinutes(in, out); got != 555 {
		t.Errorf("worked = %d", got)
	}
	if got := WorkedMinutes(out, in); got != 0 {
		t.Errorf("clock-out before clock-in must not go negative: %d", got)
	}
}

func TestParseClock(t *testing.T) {
	if m, err := ParseClock("08:30"); err != nil || m != 510 {
		t.Errorf("got %d %v", m, err)
	}
	for _, bad := range []string{"8:30pm", "24:00", "12:60", "", "abc"} {
		if _, err := ParseClock(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestCountAbsent(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	workdays := []time.Time{d("2026-11-02"), d("2026-11-03"), d("2026-11-04"), d("2026-11-05"), d("2026-11-06")}
	clocked := map[string]bool{"2026-11-02": true}
	leave := func(day time.Time) bool { return day.Format("2006-01-02") == "2026-11-03" }

	if got := CountAbsent(workdays, d("2026-10-01"), clocked, leave); got != 3 {
		t.Errorf("clocked 1, leave 1 of 5 leaves 3 absent, got %d", got)
	}
	if got := CountAbsent(workdays, d("2026-11-05"), clocked, leave); got != 2 {
		t.Errorf("days before the join date are not absences, got %d", got)
	}
	if got := CountAbsent(nil, d("2026-10-01"), clocked, leave); got != 0 {
		t.Errorf("no workdays, got %d", got)
	}
}
