package bonus

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func TestServiceMonths(t *testing.T) {
	cases := []struct {
		join, ref string
		want      int
	}{
		{"2025-01-15", "2026-01-15", 12},
		{"2025-01-15", "2026-01-14", 11}, // one day short of the 12th month
		{"2026-03-31", "2026-04-30", 0},  // month-end join: not a full month yet
		{"2026-01-01", "2026-07-01", 6},
		{"2026-06-01", "2026-05-01", 0}, // joined after the reference date
		{"2020-02-29", "2024-02-29", 48},
	}
	for _, c := range cases {
		if got := ServiceMonths(d(c.join), d(c.ref)); got != c.want {
			t.Errorf("%s -> %s: got %d want %d", c.join, c.ref, got, c.want)
		}
	}
}

func TestTHR(t *testing.T) {
	cfg := THRConfig{Multiplier: 1, MinMonths: 1, FullMonths: 12}
	cases := []struct {
		name   string
		basis  int64
		months int
		cfg    THRConfig
		want   int64
	}{
		{"full year", 10_000_000, 12, cfg, 10_000_000},
		{"long service is capped", 10_000_000, 60, cfg, 10_000_000},
		{"half year is proportional", 10_000_000, 6, cfg, 5_000_000},
		{"below the minimum gets nothing", 10_000_000, 0, cfg, 0},
		{"multiplier applies", 10_000_000, 12, THRConfig{Multiplier: 2, MinMonths: 1, FullMonths: 12}, 20_000_000},
		{"stricter minimum", 10_000_000, 2, THRConfig{Multiplier: 1, MinMonths: 3, FullMonths: 12}, 0},
		{"rounding to whole rupiah", 10_000_001, 7, cfg, 5_833_334}, // 10.000.001 x 7/12 = 5.833.333,92
		{"custom full period", 12_000_000, 6, THRConfig{Multiplier: 1, MinMonths: 1, FullMonths: 6}, 12_000_000},
		{"zero basis", 0, 12, cfg, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := THR(c.basis, c.months, c.cfg); got != c.want {
				t.Errorf("got %d want %d", got, c.want)
			}
		})
	}
}

func TestGeneralBonus(t *testing.T) {
	if got := General(10_000_000, 2.5, 0); got != 25_000_000 {
		t.Errorf("multiplier bonus: %d", got)
	}
	if got := General(10_000_000, 2.5, 3_000_000); got != 3_000_000 {
		t.Errorf("a fixed amount wins over the multiplier: %d", got)
	}
	if got := General(0, 2, 0); got != 0 {
		t.Errorf("zero basis: %d", got)
	}
}
