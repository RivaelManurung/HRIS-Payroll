package recruitment

import (
	"testing"
	"time"
)

func TestRequisitionTransitions(t *testing.T) {
	ok := [][2]string{{"draft", "approved"}, {"draft", "rejected"}, {"approved", "closed"}}
	bad := [][2]string{{"approved", "draft"}, {"rejected", "approved"}, {"closed", "approved"}, {"draft", "closed"}, {"x", "approved"}}
	for _, c := range ok {
		if !RequisitionCanMove(c[0], c[1]) {
			t.Errorf("%v should be allowed", c)
		}
	}
	for _, c := range bad {
		if RequisitionCanMove(c[0], c[1]) {
			t.Errorf("%v should be refused", c)
		}
	}
}

func TestOfferTransitions(t *testing.T) {
	if !OfferCanMove("draft", "sent") || !OfferCanMove("sent", "accepted") || !OfferCanMove("sent", "declined") {
		t.Error("expected transitions refused")
	}
	if OfferCanMove("draft", "accepted") || OfferCanMove("accepted", "declined") {
		t.Error("an offer cannot be accepted before it is sent, nor changed once accepted")
	}
}

func TestValidateOffer(t *testing.T) {
	today := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	if err := ValidateOffer(10_000_000, today, today); err != nil {
		t.Errorf("valid offer refused: %v", err)
	}
	if ValidateOffer(0, today, today) == nil || ValidateOffer(-5, today, today) == nil || ValidateOffer(1_000_000_000_000, today, today) == nil {
		t.Error("salary bounds not enforced")
	}
	if ValidateOffer(10_000_000, today.AddDate(0, 0, -1), today) == nil {
		t.Error("start date in the past must be refused")
	}
}

func TestAverageScore(t *testing.T) {
	got, err := AverageScore(map[string]int{"a": 5, "b": 4, "c": 4}, []string{"a", "b", "c"})
	if err != nil || got != 4.33 {
		t.Errorf("got %v %v, want 4.33", got, err)
	}
	cases := map[string]struct {
		scores map[string]int
		want   []string
	}{
		"missing criterion": {map[string]int{"a": 5}, []string{"a", "b"}},
		"out of range high": {map[string]int{"a": 6}, []string{"a"}},
		"out of range low":  {map[string]int{"a": 0}, []string{"a"}},
		"unknown criterion": {map[string]int{"a": 4, "z": 3}, []string{"a"}},
		"nothing to score":  {map[string]int{}, nil},
	}
	for name, c := range cases {
		if _, err := AverageScore(c.scores, c.want); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRecommendation(t *testing.T) {
	for _, ok := range []string{"proceed", "consider", "reject"} {
		if !ValidRecommendation(ok) {
			t.Errorf("%s refused", ok)
		}
	}
	if ValidRecommendation("") || ValidRecommendation("hire") {
		t.Error("unknown recommendation accepted")
	}
}

func TestSelectWorkflow(t *testing.T) {
	wfs := []Workflow{
		{ID: "default", DepartmentID: "", MinAmount: 0},
		{ID: "default-big", DepartmentID: "", MinAmount: 100_000_000},
		{ID: "eng", DepartmentID: "d-eng", MinAmount: 0},
		{ID: "eng-big", DepartmentID: "d-eng", MinAmount: 500_000_000},
	}
	cases := []struct {
		dept   string
		amount int64
		want   string
	}{
		{"d-eng", 10_000_000, "eng"},
		{"d-eng", 600_000_000, "eng-big"},
		{"d-fin", 10_000_000, "default"},
		{"d-fin", 150_000_000, "default-big"},
		{"", 5, "default"},
	}
	for _, c := range cases {
		got := SelectWorkflow(wfs, c.dept, c.amount)
		if got == nil || got.ID != c.want {
			t.Errorf("dept %q amount %d: got %v want %s", c.dept, c.amount, got, c.want)
		}
	}
	if SelectWorkflow(nil, "d", 1) != nil {
		t.Error("no workflows means no match")
	}
	if got := SelectWorkflow([]Workflow{{ID: "big", MinAmount: 10}}, "", 5); got != nil {
		t.Errorf("an amount below the minimum must not match: %v", got)
	}
}

func TestApprovalProgress(t *testing.T) {
	steps := []Step{{Position: 1, Status: "approved"}, {Position: 2, Status: "pending"}, {Position: 3, Status: "pending"}}
	if cur := CurrentStep(steps); cur == nil || cur.Position != 2 {
		t.Errorf("current = %v", cur)
	}
	if AllApproved(steps) {
		t.Error("not all approved")
	}
	steps[1].Status, steps[2].Status = "approved", "approved"
	if CurrentStep(steps) != nil || !AllApproved(steps) {
		t.Error("everything approved: no current step")
	}
	if AllApproved(nil) {
		t.Error("an empty chain is not an approved chain")
	}
	if !CanDecideStep(Step{ApproverType: "role", RoleID: "r1"}, "u1", "r1", "creator") {
		t.Error("holder of the role may decide")
	}
	if CanDecideStep(Step{ApproverType: "role", RoleID: "r1"}, "u1", "r2", "creator") {
		t.Error("another role may not decide")
	}
	if !CanDecideStep(Step{ApproverType: "user", UserID: "u1"}, "u1", "r9", "creator") {
		t.Error("the named user may decide")
	}
	if CanDecideStep(Step{ApproverType: "role", RoleID: "r1"}, "creator", "r1", "creator") {
		t.Error("nobody approves their own submission")
	}
}

func TestOfferResponseRules(t *testing.T) {
	if err := ValidateResponse("declined", "salary", "Gaji di bawah ekspektasi"); err != nil {
		t.Errorf("a declined offer with a category and reason is valid: %v", err)
	}
	for name, c := range map[string][3]string{
		"decline without reason":   {"declined", "salary", " "},
		"decline without category": {"declined", "", "alasan"},
		"decline unknown category": {"declined", "mood", "alasan"},
		"cancel without reason":    {"cancelled", "", ""},
		"unknown status":           {"hired", "", "x"},
	} {
		if ValidateResponse(c[0], c[1], c[2]) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if err := ValidateResponse("accepted", "", ""); err != nil {
		t.Errorf("the note on acceptance is optional: %v", err)
	}
	if err := ValidateResponse("cancelled", "", "Posisi ditutup"); err != nil {
		t.Errorf("cancel with a reason is valid: %v", err)
	}
}

func TestValidReason(t *testing.T) {
	if ValidReason("Anggaran sudah habis") != nil {
		t.Error("a clear reason must pass")
	}
	for name, v := range map[string]string{"empty": "", "spaces": "          ", "too short": "tidak", "nine chars": "123456789"} {
		if ValidReason(v) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	long := make([]rune, MaxReasonLength+1)
	for i := range long {
		long[i] = 'a'
	}
	if ValidReason(string(long)) == nil {
		t.Error("a reason over the limit must be refused")
	}
}

func TestStageNoteRules(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		min    int
		note   string
		wantOK bool
	}{
		{"not asked for", "none", 10, "", true},
		{"optional and empty", "optional", 10, "", true},
		{"optional but given, still bounded", "optional", 10, "x", true},
		{"required and empty", "required", 10, "", false},
		{"required and too short", "required", 10, "singkat", false},
		{"required and long enough", "required", 10, "Cocok dengan kebutuhan tim", true},
		{"a custom minimum", "required", 25, "Cocok dengan kebutuhan tim", true},
		{"a custom minimum not met", "required", 40, "Cocok dengan kebutuhan tim", false},
	}
	for _, c := range cases {
		if err := ValidateStageNote(c.mode, c.min, c.note); (err == nil) != c.wantOK {
			t.Errorf("%s: err=%v wantOK=%v", c.name, err, c.wantOK)
		}
	}
	long := make([]rune, MaxReasonLength+1)
	for i := range long {
		long[i] = 'a'
	}
	if ValidateStageNote("optional", 10, string(long)) == nil {
		t.Error("a note over the limit is refused whatever the mode")
	}
}

func TestDefaultStageRule(t *testing.T) {
	if m, n := DefaultStageRule("rejected"); m != "required" || n != MinReasonLength {
		t.Errorf("rejecting must need a reason by default: %s %d", m, n)
	}
	if m, _ := DefaultStageRule("screening"); m != "optional" {
		t.Errorf("other stages ask optionally: %s", m)
	}
}

func TestValidateStageRule(t *testing.T) {
	if ValidateStageRule("interview", "required", 15) != nil {
		t.Error("valid rule refused")
	}
	for name, c := range map[string][3]interface{}{
		"empty stage": {"", "required", 10}, "unknown mode": {"interview", "always", 10}, "minimum too small": {"interview", "required", 2}, "minimum too large": {"interview", "required", 501},
	} {
		if ValidateStageRule(c[0].(string), c[1].(string), c[2].(int)) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func stages() []Stage {
	return []Stage{
		{Key: "applied", Position: 1, Kind: KindStart, Active: true},
		{Key: "screening", Position: 2, Kind: KindNormal, Active: true},
		{Key: "psikotes", Position: 3, Kind: KindNormal, Active: true},
		{Key: "old", Position: 4, Kind: KindNormal, Active: false},
		{Key: "interview", Position: 5, Kind: KindInterview, Active: true},
		{Key: "offer", Position: 6, Kind: KindOffer, Active: true},
		{Key: "hired", Position: 7, Kind: KindHired, Active: true},
		{Key: "rejected", Position: 8, Kind: KindRejected, Active: true},
	}
}

func TestCanMoveCustomPipeline(t *testing.T) {
	ok := [][2]string{{"applied", "screening"}, {"screening", "psikotes"}, {"psikotes", "interview"}, {"interview", "offer"}, {"offer", "hired"}, {"applied", "rejected"}, {"psikotes", "rejected"}, {"offer", "rejected"}}
	bad := [][2]string{{"applied", "psikotes"}, {"applied", "offer"}, {"applied", "hired"}, {"interview", "hired"}, {"screening", "applied"}, {"interview", "psikotes"}, {"hired", "rejected"}, {"rejected", "applied"}, {"screening", "old"}, {"screening", "screening"}, {"screening", "ghost"}}
	for _, c := range ok {
		if !CanMove(stages(), c[0], c[1], false) {
			t.Errorf("%v should be allowed", c)
		}
	}
	for _, c := range bad {
		if CanMove(stages(), c[0], c[1], false) {
			t.Errorf("%v should be refused", c)
		}
	}
	// inactive stages are skipped when finding the "next" one
	if !CanMove(stages(), "psikotes", "interview", false) {
		t.Error("an inactive stage in between must not block the next step")
	}
}

func TestCanMoveWithSkipping(t *testing.T) {
	if !CanMove(stages(), "applied", "interview", true) || !CanMove(stages(), "screening", "offer", true) {
		t.Error("skipping forward is allowed when the tenant enables it")
	}
	if CanMove(stages(), "applied", "hired", true) {
		t.Error("hired is only reachable from an offer stage, skipping or not")
	}
	if CanMove(stages(), "offer", "screening", true) {
		t.Error("going backwards is never a skip")
	}
}

func TestValidateStageDefinition(t *testing.T) {
	if ValidateStageDefinition("psikotes", "Psikotes", KindNormal) != nil {
		t.Error("valid definition refused")
	}
	for name, c := range map[string][3]string{
		"upper-case key": {"Psikotes", "Psikotes", KindNormal}, "short key": {"p", "Psikotes", KindNormal}, "spaces": {"tes psiko", "Psikotes", KindNormal},
		"empty name": {"psikotes", " ", KindNormal}, "long name": {"psikotes", string(make([]byte, 61)), KindNormal}, "second start": {"awal", "Awal", KindStart},
		"second hired": {"diterima2", "Diterima", KindHired}, "unknown kind": {"psikotes", "Psikotes", "weird"},
	} {
		if ValidateStageDefinition(c[0], c[1], c[2]) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestKindsAllowingWork(t *testing.T) {
	if !AllowsInterviews(KindNormal) || !AllowsInterviews(KindInterview) || AllowsInterviews(KindStart) || AllowsInterviews(KindHired) || AllowsInterviews(KindRejected) {
		t.Error("interviews are scheduled in working stages only")
	}
	if !AllowsOffers(KindOffer) || AllowsOffers(KindNormal) || AllowsOffers(KindInterview) {
		t.Error("offers are made in offer stages only")
	}
}
