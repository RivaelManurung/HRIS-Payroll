package overtime

import (
	"testing"
	"time"
)

func TestDayTypeFor(t *testing.T) {
	cases := map[string]DayType{
		"2026-11-23": Workday, // Monday
		"2026-11-27": Workday, // Friday
		"2026-11-28": Holiday, // Saturday
		"2026-11-29": Holiday, // Sunday
	}
	for date, want := range cases {
		d, _ := time.Parse("2006-01-02", date)
		if got := DayTypeFor(d, true); got != want {
			t.Errorf("%s: got %s want %s", date, got, want)
		}
	}
}

func TestDayTypeForSixDayWeek(t *testing.T) {
	sat, _ := time.Parse("2006-01-02", "2026-11-28")
	if got := DayTypeFor(sat, false); got != Workday {
		t.Errorf("Saturday in a 6-day week is a workday, got %s", got)
	}
	sun, _ := time.Parse("2006-01-02", "2026-11-29")
	if got := DayTypeFor(sun, false); got != Holiday {
		t.Errorf("Sunday is always a rest day, got %s", got)
	}
}

func TestCalculateWorkday(t *testing.T) {
	// 17.300.000 / 173 = 100.000 per hour; 1h x1.5 + 2h x2.0 = 550.000
	res := Calculate(17_300_000, []OvertimeEntry{{DayType: Workday, Hours: 3}}, DefaultConfig())
	if res.HourlyRate != 100_000 || res.TotalAmount != 550_000 {
		t.Errorf("rate=%d total=%d", res.HourlyRate, res.TotalAmount)
	}
}

func TestCalculateHoliday(t *testing.T) {
	// 8h x2.0 = 1.600.000
	res := Calculate(17_300_000, []OvertimeEntry{{DayType: Holiday, Hours: 8}}, DefaultConfig())
	if res.TotalAmount != 1_600_000 {
		t.Errorf("total=%d", res.TotalAmount)
	}
}

func TestCalculateNothing(t *testing.T) {
	if res := Calculate(0, []OvertimeEntry{{DayType: Workday, Hours: 2}}, DefaultConfig()); res.TotalAmount != 0 {
		t.Errorf("zero wage must give zero, got %d", res.TotalAmount)
	}
}

func TestCalculateUsesConfiguredMultipliers(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WorkdayFirstHour = 2.0
	cfg.WorkdayNextHours = 3.0
	// 1h x2 + 2h x3 = 8 hourly rates of 100.000
	res := Calculate(17_300_000, []OvertimeEntry{{DayType: Workday, Hours: 3}}, cfg)
	if res.TotalAmount != 800_000 {
		t.Errorf("total=%d want 800000", res.TotalAmount)
	}
}

func TestCheckLimits(t *testing.T) {
	cases := []struct {
		name            string
		day, week       float64
		maxDay, maxWeek float64
		wantErr         bool
	}{
		{"within", 3, 10, 4, 18, false},
		{"exactly at the limits", 4, 18, 4, 18, false},
		{"day over", 4.5, 4.5, 4, 18, true},
		{"week over", 2, 18.5, 4, 18, true},
		{"setting above the law is cut to the law (day)", 5, 5, 8, 18, true},
		{"setting above the law is cut to the law (week)", 3, 30, 4, 40, true},
		{"stricter setting wins", 3, 3, 2, 18, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckLimits(c.day, c.week, c.maxDay, c.maxWeek)
			if (err != nil) != c.wantErr {
				t.Errorf("err=%v wantErr=%v", err, c.wantErr)
			}
		})
	}
}
