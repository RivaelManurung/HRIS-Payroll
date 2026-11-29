package loan

import (
	"math"
	"time"
)

type Method string

const (
	MethodNone    Method = "NONE"
	MethodFlat    Method = "FLAT"
	MethodAnnuity Method = "ANNUITY"
)

func (m Method) Valid() bool {
	return m == MethodNone || m == MethodFlat || m == MethodAnnuity
}

type Row struct {
	Seq       int
	Due       time.Time
	Principal int64
	Interest  int64
}

func (r Row) Total() int64 { return r.Principal + r.Interest }

// bpsDivisor turns an annual rate in basis points into a monthly fraction (10000 * 12).
const bpsDivisor = 120_000

// BuildSchedule returns nil for invalid input; rateBps <= 0 behaves as MethodNone.
func BuildSchedule(principal int64, tenor int, m Method, rateBps int, start time.Time) []Row {
	parts := Schedule(principal, tenor)
	if parts == nil {
		return nil
	}
	due := DueMonths(start, tenor)
	rows := make([]Row, tenor)
	for i := range rows {
		rows[i] = Row{Seq: i + 1, Due: due[i], Principal: parts[i]}
	}
	if rateBps <= 0 {
		return rows
	}
	switch m {
	case MethodFlat:
		applyFlat(rows, principal, rateBps)
	case MethodAnnuity:
		applyAnnuity(rows, principal, rateBps)
	}
	return rows
}

func applyFlat(rows []Row, principal int64, rateBps int) {
	n := int64(len(rows))
	total := roundDiv(principal*int64(rateBps)*n, bpsDivisor)
	base := total / n
	for i := range rows {
		rows[i].Interest = base
	}
	rows[n-1].Interest += total - base*n
}

func applyAnnuity(rows []Row, principal int64, rateBps int) {
	n := len(rows)
	r := float64(rateBps) / bpsDivisor
	payment := int64(math.Round(float64(principal) * r / (1 - math.Pow(1+r, -float64(n)))))
	balance := principal
	for i := range rows {
		interest := roundDiv(balance*int64(rateBps), bpsDivisor)
		part := payment - interest
		if i == n-1 || part > balance {
			part = balance
		}
		rows[i].Principal, rows[i].Interest = part, interest
		balance -= part
	}
}

func roundDiv(num, den int64) int64 { return (num + den/2) / den }
