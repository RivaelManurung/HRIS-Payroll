package loan

import "time"

// Allocate applies a payment to interest first, then principal; the remainder is excess.
func Allocate(owedInterest, owedPrincipal, amount int64) (interest, principal, excess int64) {
	interest = min(amount, owedInterest)
	principal = min(amount-interest, owedPrincipal)
	excess = amount - interest - principal
	return
}

type Summary struct {
	PrincipalTotal, InterestTotal             int64
	PaidPrincipal, PaidInterest               int64
	OutstandingPrincipal, OutstandingInterest int64
	Arrears                                   int64
	NextDue                                   *time.Time
}

// Summarize compares cumulative payments with the schedule, not per-row status,
// so an overpaid installment covers later ones.
func Summarize(rows []Row, paidPrincipal, paidInterest int64, asOf time.Time) Summary {
	s := Summary{PaidPrincipal: paidPrincipal, PaidInterest: paidInterest}
	var dueTotal int64
	for _, r := range rows {
		s.PrincipalTotal += r.Principal
		s.InterestTotal += r.Interest
		if !r.Due.After(asOf) {
			dueTotal += r.Total()
		}
	}
	s.OutstandingPrincipal = s.PrincipalTotal - paidPrincipal
	s.OutstandingInterest = s.InterestTotal - paidInterest
	s.Arrears = max(0, dueTotal-(paidPrincipal+paidInterest))

	remaining := paidPrincipal + paidInterest
	for _, r := range rows {
		if remaining < r.Total() {
			due := r.Due
			s.NextDue = &due
			break
		}
		remaining -= r.Total()
	}
	return s
}
