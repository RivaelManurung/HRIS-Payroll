package approval

import (
	"testing"

	"sistem-payroll/backend/internal/domain/rbac"
)

func holder(role string) func(string) bool {
	set := rbac.SetOf(rbac.DefaultRolePermissions[role])
	return func(p string) bool { return set[p] }
}

func TestCanDecide(t *testing.T) {
	cases := []struct {
		name string
		role string
		kind Kind
		in   Relation
		want bool
	}{
		{"HR decides leave", "HR Payroll", KindLeave, Relation{}, true},
		{"HR decides overtime", "HR Payroll", KindOvertime, Relation{}, true},
		{"Super Admin decides loan", "Super Admin", KindLoan, Relation{}, true},
		{"supervisor decides team leave", "Supervisor", KindLeave, Relation{IsTeamMember: true}, true},
		{"supervisor decides team reimbursement", "Supervisor", KindReimbursement, Relation{IsTeamMember: true}, true},
		{"supervisor blocked outside team", "Supervisor", KindLeave, Relation{}, false},
		{"finance decides reimbursement", "Finance", KindReimbursement, Relation{}, true},
		{"finance decides loan", "Finance", KindLoan, Relation{}, true},
		{"finance blocked on leave", "Finance", KindLeave, Relation{}, false},
		{"finance blocked on overtime", "Finance", KindOvertime, Relation{}, false},
		{"approver decides reimbursement", "Approver", KindReimbursement, Relation{}, true},
		{"nobody approves own request", "HR Payroll", KindLeave, Relation{IsSelf: true}, false},
		{"supervisor not own", "Supervisor", KindLeave, Relation{IsTeamMember: true, IsSelf: true}, false},
		{"employee cannot decide", "Employee", KindLeave, Relation{IsTeamMember: true}, false},
		{"auditor cannot decide", "Auditor", KindLeave, Relation{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanDecide(holder(c.role), c.kind, c.in); got != c.want {
				t.Errorf("CanDecide=%v want %v", got, c.want)
			}
		})
	}
}

func TestParseKind(t *testing.T) {
	for _, k := range []string{"leave", "overtime", "reimbursement", "loan"} {
		if _, ok := ParseKind(k); !ok {
			t.Errorf("%s should parse", k)
		}
	}
	if _, ok := ParseKind("salary"); ok {
		t.Error("salary must not parse")
	}
}
