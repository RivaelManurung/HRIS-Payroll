package loan

import "time"

// CapDeduction limits what payroll may take for loans in one period: the share of gross pay the
// company allows for debt (less other deductions already taken), and never more than the net pay
// left before the loan, so a loan cannot push net pay below zero.
func CapDeduction(requested, gross, otherDeductions, netBeforeLoan int64, maxPercent float64) int64 {
	if requested <= 0 {
		return 0
	}
	room := int64(float64(gross)*maxPercent/100) - otherDeductions
	limit := min(room, netBeforeLoan)
	if limit < 0 {
		limit = 0
	}
	return min(requested, limit)
}

// Owed is what the schedule has billed up to asOf and payments have not covered, per component.
func Owed(rows []Row, paidPrincipal, paidInterest int64, asOf time.Time) (interest, principal int64) {
	var dueI, dueP int64
	for _, r := range rows {
		if r.Due.After(asOf) {
			continue
		}
		dueI += r.Interest
		dueP += r.Principal
	}
	return max(0, dueI-paidInterest), max(0, dueP-paidPrincipal)
}

// AllocateAll settles a payment interest first, then principal, then penalty; the rest is excess.
func AllocateAll(owedInterest, owedPrincipal, owedPenalty, amount int64) (interest, principal, penalty, excess int64) {
	take := func(owed int64) int64 {
		n := min(max(owed, 0), amount)
		amount -= n
		return n
	}
	interest, principal, penalty = take(owedInterest), take(owedPrincipal), take(owedPenalty)
	return interest, principal, penalty, amount
}

// AllocateAhead applies money beyond what is due to the installments that fall after asOf, oldest
// first, interest before principal within each. Money already paid ahead counts first, so a second
// advance payment continues where the first stopped.
func AllocateAhead(rows []Row, paidInterest, paidPrincipal int64, asOf time.Time, amount int64) (interest, principal, rest int64) {
	var dueI, dueP int64
	for _, r := range rows {
		if !r.Due.After(asOf) {
			dueI += r.Interest
			dueP += r.Principal
		}
	}
	surplusI, surplusP := max(0, paidInterest-dueI), max(0, paidPrincipal-dueP)
	left := amount
	uncovered := func(owed int64, surplus *int64) int64 {
		covered := min(owed, *surplus)
		*surplus -= covered
		return owed - covered
	}
	for _, r := range rows {
		if !r.Due.After(asOf) || left <= 0 {
			continue
		}
		i, p := uncovered(r.Interest, &surplusI), uncovered(r.Principal, &surplusP)
		ti := min(i, left)
		left -= ti
		tp := min(p, left)
		left -= tp
		interest += ti
		principal += tp
	}
	return interest, principal, left
}
