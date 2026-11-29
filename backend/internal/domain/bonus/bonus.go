package bonus

import (
	"math"
	"time"
)

type THRConfig struct {
	Multiplier float64 // months of wage paid at full eligibility
	MinMonths  int     // below this much service, nothing is paid
	FullMonths int     // service at or above this earns the full amount
}

// ServiceMonths counts completed months of service at the reference date.
func ServiceMonths(join, ref time.Time) int {
	if !ref.After(join) {
		return 0
	}
	months := (ref.Year()-join.Year())*12 + int(ref.Month()) - int(join.Month())
	if ref.Day() < join.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

// THR pays the multiplier times the wage basis, scaled by service up to FullMonths.
func THR(basis int64, serviceMonths int, cfg THRConfig) int64 {
	if basis <= 0 || serviceMonths < cfg.MinMonths || serviceMonths <= 0 {
		return 0
	}
	full := cfg.FullMonths
	if full <= 0 {
		full = 12
	}
	ratio := math.Min(1, float64(serviceMonths)/float64(full))
	return int64(math.Round(float64(basis) * cfg.Multiplier * ratio))
}

// General is the multiplier times the basis, or the fixed amount when one is set.
func General(basis int64, multiplier float64, fixed int64) int64 {
	if fixed > 0 {
		return fixed
	}
	if basis <= 0 {
		return 0
	}
	return int64(math.Round(float64(basis) * multiplier))
}
