package loan

import "math"

const (
	EarlyKeepInterest = "KEEP_INTEREST" // paying ahead settles later installments as scheduled
	EarlyRecalculate  = "RECALCULATE"   // paying ahead reduces principal and the rest of the schedule is rebuilt

	ModeShortenTenor     = "SHORTEN_TENOR"      // keep the installment, fewer months
	ModeReduceInstalment = "REDUCE_INSTALLMENT" // keep the months, smaller installment
)

func ValidMode(m string) bool { return m == ModeShortenTenor || m == ModeReduceInstalment }

// shortenedTenor is the fewest months whose installment does not exceed `target`, so the borrower
// keeps paying about what they paid before. Interest is priced on the remaining principal.
func shortenedTenor(remaining, target int64, m Method, rateBps, fallback int) int {
	if target <= 0 {
		return fallback
	}
	switch {
	case rateBps <= 0 || m == MethodNone:
		return int((remaining + target - 1) / target)
	case m == MethodFlat:
		room := float64(target) - float64(remaining)*float64(rateBps)/bpsDivisor
		if room <= 0 {
			return fallback
		}
		return int(math.Ceil(float64(remaining) / room))
	case m == MethodAnnuity:
		r := float64(rateBps) / bpsDivisor
		share := float64(remaining) * r / float64(target)
		if share >= 1 {
			return fallback
		}
		return int(math.Ceil(-math.Log(1-share) / math.Log(1+r)))
	}
	return fallback
}

// Recalc rebuilds the installments still to come from the principal left. `old` are the rows being
// replaced, oldest first; their count caps the new tenor and the first due date keeps the existing
// cadence.
func Recalc(old []Row, remaining int64, mode string, m Method, rateBps int) []Row {
	if remaining <= 0 || len(old) == 0 {
		return nil
	}
	n := len(old)
	if mode == ModeShortenTenor {
		n = shortenedTenor(remaining, old[0].Total(), m, rateBps, n)
	}
	n = max(1, min(n, len(old)))
	if remaining < int64(n) {
		n = int(remaining)
	}
	return BuildSchedule(remaining, n, m, rateBps, old[0].Due)
}
