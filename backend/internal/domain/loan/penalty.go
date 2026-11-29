package loan

import (
	"sort"
	"time"
)

const (
	PenaltyRatePerDay   = "RATE_PER_DAY"   // Value is basis points of the unpaid installment per late day.
	PenaltyFlatPerMonth = "FLAT_PER_MONTH" // Value is rupiah per started 30-day block late.
	penaltyMonthDays    = 30
)

type PenaltyRule struct {
	Enabled   bool
	Kind      string
	Value     int64
	GraceDays int
	CapPct    int // percent of principal; 0 means no cap
}

// Payment is money that settled an installment, by value date.
type Payment struct {
	Date   time.Time
	Amount int64
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(from, to time.Time) int { return int(dayOf(to).Sub(dayOf(from)).Hours() / 24) }

// AccruedPenalty is what late installments have cost up to asOf. It replays payments by date,
// so paying later never erases the days already late. Computed on read and never stored: the
// penalty is cash basis and only becomes money when a payment settles it.
func AccruedPenalty(rows []Row, payments []Payment, asOf time.Time, principal int64, r PenaltyRule) int64 {
	if !r.Enabled || r.Value <= 0 || len(rows) == 0 {
		return 0
	}
	pays := append([]Payment(nil), payments...)
	sort.Slice(pays, func(i, j int) bool { return pays[i].Date.Before(pays[j].Date) })
	paidAt := func(d time.Time) int64 {
		var sum int64
		for _, p := range pays {
			if !dayOf(p.Date).After(dayOf(d)) {
				sum += p.Amount
			}
		}
		return sum
	}

	var total, cum int64
	for _, row := range rows {
		cum += row.Total()
		cumDue := cum
		unpaidAt := func(d time.Time) int64 {
			u := cumDue - paidAt(d)
			if u > row.Total() {
				u = row.Total()
			}
			if u < 0 {
				u = 0
			}
			return u
		}
		start := dayOf(row.Due).AddDate(0, 0, r.GraceDays)
		if !start.Before(dayOf(asOf)) {
			continue
		}
		points := []time.Time{start}
		for _, p := range pays {
			if d := dayOf(p.Date); d.After(start) && d.Before(dayOf(asOf)) {
				points = append(points, d)
			}
		}
		points = append(points, dayOf(asOf))
		switch r.Kind {
		case PenaltyRatePerDay:
			for i := 0; i+1 < len(points); i++ {
				total += unpaidAt(points[i]) * r.Value * int64(daysBetween(points[i], points[i+1])) / 10000
			}
		case PenaltyFlatPerMonth:
			end := dayOf(asOf)
			for _, d := range points[1:] {
				if unpaidAt(d) == 0 {
					end = d
					break
				}
			}
			if late := daysBetween(start, end); late > 0 {
				total += r.Value * int64(1+(late-1)/penaltyMonthDays)
			}
		}
	}
	if r.CapPct > 0 {
		if limit := principal * int64(r.CapPct) / 100; total > limit {
			total = limit
		}
	}
	return total
}
