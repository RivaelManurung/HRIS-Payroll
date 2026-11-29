package overtime

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// DayType specifies whether the overtime occurred on a regular working day or a holiday/rest day
type DayType string

const (
	Workday DayType = "workday"
	Holiday DayType = "holiday"
)

// Config provides the parameters for calculating overtime pay according to PP 35/2021
// TODO-VERIFY: Divisor 173 and multipliers according to PP 35/2021
type Config struct {
	HourlyDivisor    float64 `json:"hourly_divisor"` // Default: 173.0 (TODO-VERIFY)
	WorkdayFirstHour float64 `json:"workday_first_hour"`
	WorkdayNextHours float64 `json:"workday_next_hours"`
	RestFirst8Hours  float64 `json:"rest_first_8_hours"`
	Rest9thHour      float64 `json:"rest_9th_hour"`
	Rest10thPlus     float64 `json:"rest_10th_plus"`
}

// DefaultConfig returns the Indonesian standard overtime configuration
func DefaultConfig() Config {
	return Config{
		HourlyDivisor:    173.0,
		WorkdayFirstHour: 1.5,
		WorkdayNextHours: 2.0,
		RestFirst8Hours:  2.0,
		Rest9thHour:      3.0,
		Rest10thPlus:     4.0,
	}
}

// OvertimeEntry represents one approved overtime submission
type OvertimeEntry struct {
	DayType DayType `json:"day_type"`
	Hours   float64 `json:"hours"`
}

// Result holds the details of the calculated overtime pay
type Result struct {
	WageBase    int64   `json:"wage_base"` // Base Salary + Fixed Allowances
	HourlyRate  int64   `json:"hourly_rate"`
	TotalHours  float64 `json:"total_hours"`
	TotalAmount int64   `json:"total_amount"`
}

// Calculate computes overtime pay based on PP 35/2021 rules
func Calculate(wageBase int64, entries []OvertimeEntry, cfg Config) Result {
	if wageBase <= 0 || len(entries) == 0 {
		return Result{WageBase: wageBase}
	}

	def := DefaultConfig()
	pick := func(v, fallback float64) float64 {
		if v <= 0 {
			return fallback
		}
		return v
	}
	divisor := pick(cfg.HourlyDivisor, def.HourlyDivisor)
	wdFirst, wdNext := pick(cfg.WorkdayFirstHour, def.WorkdayFirstHour), pick(cfg.WorkdayNextHours, def.WorkdayNextHours)
	rest8, rest9, rest10 := pick(cfg.RestFirst8Hours, def.RestFirst8Hours), pick(cfg.Rest9thHour, def.Rest9thHour), pick(cfg.Rest10thPlus, def.Rest10thPlus)

	hourlyRate := float64(wageBase) / divisor
	var totalOvertimePay float64
	var totalHours float64

	for _, entry := range entries {
		if entry.Hours <= 0 {
			continue
		}
		totalHours += entry.Hours

		if entry.DayType == Workday {
			// Workday rules (PP 35/2021 Art 31):
			// First hour: 1.5x hourly rate (TODO-VERIFY)
			// Subsequent hours: 2.0x hourly rate (TODO-VERIFY)
			if entry.Hours <= 1.0 {
				totalOvertimePay += entry.Hours * wdFirst * hourlyRate
			} else {
				totalOvertimePay += 1.0 * wdFirst * hourlyRate
				remaining := entry.Hours - 1.0
				totalOvertimePay += remaining * wdNext * hourlyRate
			}
		} else {
			// Holiday / Rest Day rules (PP 35/2021 Art 31 for 5-day work week):
			// Hours 1 to 8: 2.0x hourly rate (TODO-VERIFY)
			// Hour 9: 3.0x hourly rate (TODO-VERIFY)
			// Hour 10+: 4.0x hourly rate (TODO-VERIFY)
			if entry.Hours <= 8.0 {
				totalOvertimePay += entry.Hours * rest8 * hourlyRate
			} else if entry.Hours <= 9.0 {
				totalOvertimePay += 8.0 * rest8 * hourlyRate
				totalOvertimePay += (entry.Hours - 8.0) * rest9 * hourlyRate
			} else {
				totalOvertimePay += 8.0 * rest8 * hourlyRate
				totalOvertimePay += 1.0 * rest9 * hourlyRate
				totalOvertimePay += (entry.Hours - 9.0) * rest10 * hourlyRate
			}
		}
	}

	return Result{
		WageBase:    wageBase,
		HourlyRate:  int64(math.Round(hourlyRate)),
		TotalHours:  totalHours,
		TotalAmount: int64(math.Round(totalOvertimePay)),
	}
}

// DayTypeFor treats Sunday as a rest day, and Saturday too when saturdayIsRest (5-day week).
// National holidays are not considered here.
func DayTypeFor(date time.Time, saturdayIsRest bool) DayType {
	switch date.Weekday() {
	case time.Sunday:
		return Holiday
	case time.Saturday:
		if saturdayIsRest {
			return Holiday
		}
	}
	return Workday
}

// Statutory ceilings of PP 35/2021 Article 26(1); settings may lower them but never raise them.
const (
	LegalMaxHoursPerDay  = 4.0
	LegalMaxHoursPerWeek = 18.0
)

// CheckLimits refuses workday overtime that would take a day or an ISO week past its limit. The totals already include
// the new request. Rest-day and holiday overtime is outside the limits (PP 35/2021 Article 26(2)), so callers skip it.
func CheckLimits(dayTotal, weekTotal, maxPerDay, maxPerWeek float64) error {
	maxPerDay = min(maxPerDay, LegalMaxHoursPerDay)
	maxPerWeek = min(maxPerWeek, LegalMaxHoursPerWeek)
	if dayTotal > maxPerDay {
		return fmt.Errorf("Lembur pada hari itu menjadi %s jam, melebihi batas %s jam per hari", trimHours(dayTotal), trimHours(maxPerDay))
	}
	if weekTotal > maxPerWeek {
		return fmt.Errorf("Lembur pada minggu itu menjadi %s jam, melebihi batas %s jam per minggu", trimHours(weekTotal), trimHours(maxPerWeek))
	}
	return nil
}

func trimHours(h float64) string { return strconv.FormatFloat(h, 'f', -1, 64) }
