package payroll

type PeriodStatus string

const (
	StatusDraft      PeriodStatus = "draft"
	StatusCalculated PeriodStatus = "calculated"
	StatusReviewed   PeriodStatus = "reviewed"
	StatusApproved   PeriodStatus = "approved"
	StatusLocked     PeriodStatus = "locked"
	StatusPaid       PeriodStatus = "paid"
)

// approved -> calculated is the Finance "return" path as well as a recalculation.
var transitions = map[PeriodStatus][]PeriodStatus{
	StatusDraft:      {StatusCalculated},
	StatusCalculated: {StatusCalculated, StatusReviewed},
	StatusReviewed:   {StatusCalculated, StatusApproved},
	StatusApproved:   {StatusCalculated, StatusLocked},
	StatusLocked:     {StatusPaid},
}

func CanTransition(from, to PeriodStatus) bool {
	for _, next := range transitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// IsEditable reports whether period data may still change; locked periods back published payslips.
func (s PeriodStatus) IsEditable() bool {
	return s != StatusLocked && s != StatusPaid
}
