package approval

type Kind string

const (
	KindLeave         Kind = "leave"
	KindOvertime      Kind = "overtime"
	KindReimbursement Kind = "reimbursement"
	KindLoan          Kind = "loan"
)

// Relation describes how the requester relates to the person deciding.
type Relation struct {
	IsTeamMember bool
	IsSelf       bool
}

func ParseKind(s string) (Kind, bool) {
	switch k := Kind(s); k {
	case KindLeave, KindOvertime, KindReimbursement, KindLoan:
		return k, true
	}
	return "", false
}

func isMoney(k Kind) bool { return k == KindReimbursement || k == KindLoan }

// CanDecide takes a permission check so roles stay data, not code.
func CanDecide(has func(permission string) bool, kind Kind, rel Relation) bool {
	if rel.IsSelf {
		return false
	}
	switch {
	case has("approvals.decide_all"):
		return true
	case has("approvals.decide_team") && rel.IsTeamMember:
		return true
	case has("approvals.decide_money") && isMoney(kind):
		return true
	}
	return false
}
