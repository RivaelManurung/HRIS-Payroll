package recruitment

import (
	"errors"
	"math"
	"regexp"
	"time"
	"unicode/utf8"
)

const MaxSalary int64 = 999_999_999_999

var requisitionMoves = map[string][]string{"draft": {"approved", "rejected"}, "approved": {"closed"}}
var offerMoves = map[string][]string{"draft": {"sent", "cancelled"}, "sent": {"accepted", "declined", "cancelled"}}

func can(table map[string][]string, from, to string) bool {
	for _, t := range table[from] {
		if t == to {
			return true
		}
	}
	return false
}

func RequisitionCanMove(from, to string) bool { return can(requisitionMoves, from, to) }
func OfferCanMove(from, to string) bool       { return can(offerMoves, from, to) }

func ValidateOffer(salary int64, start, today time.Time) error {
	if salary < 1 || salary > MaxSalary {
		return errors.New("Gaji penawaran harus antara 1 dan 999.999.999.999")
	}
	if start.Before(today) {
		return errors.New("Tanggal mulai tidak boleh di masa lalu")
	}
	return nil
}

var recommendations = map[string]bool{"proceed": true, "consider": true, "reject": true}

func ValidRecommendation(r string) bool { return recommendations[r] }

// AverageScore averages 1-5 ratings and demands one rating for every active criterion, no more and no less.
func AverageScore(scores map[string]int, criteria []string) (float64, error) {
	if len(criteria) == 0 {
		return 0, errors.New("Belum ada kriteria penilaian")
	}
	if len(scores) != len(criteria) {
		return 0, errors.New("Semua kriteria harus dinilai")
	}
	total := 0
	for _, id := range criteria {
		v, ok := scores[id]
		if !ok {
			return 0, errors.New("Semua kriteria harus dinilai")
		}
		if v < 1 || v > 5 {
			return 0, errors.New("Nilai tiap kriteria harus 1 sampai 5")
		}
		total += v
	}
	return math.Round(float64(total)/float64(len(criteria))*100) / 100, nil
}

// Workflow is a tenant-defined approval chain. An empty DepartmentID makes it the company-wide default.
type Workflow struct {
	ID           string
	DepartmentID string
	MinAmount    int64
}

// SelectWorkflow picks the most specific chain: one for the record's department beats a company-wide one, and a higher amount tier beats a lower one.
func SelectWorkflow(all []Workflow, departmentID string, amount int64) *Workflow {
	var best *Workflow
	rank := func(w Workflow) int64 {
		r := w.MinAmount
		if w.DepartmentID != "" {
			r += 1 << 60
		}
		return r
	}
	for i := range all {
		w := all[i]
		if amount < w.MinAmount || (w.DepartmentID != "" && w.DepartmentID != departmentID) {
			continue
		}
		if best == nil || rank(w) > rank(*best) {
			best = &w
		}
	}
	return best
}

type Step struct {
	Position     int
	ApproverType string // "role" or "user"
	RoleID       string
	UserID       string
	Status       string // pending, approved, rejected
}

func CurrentStep(steps []Step) *Step {
	for i := range steps {
		if steps[i].Status == "pending" {
			return &steps[i]
		}
		if steps[i].Status == "rejected" {
			return nil
		}
	}
	return nil
}

func AllApproved(steps []Step) bool {
	if len(steps) == 0 {
		return false
	}
	for _, s := range steps {
		if s.Status != "approved" {
			return false
		}
	}
	return true
}

// CanDecideStep: the step's role holder or named user may decide, but never the person who submitted the record.
func CanDecideStep(step Step, userID, userRoleID, submitterID string) bool {
	if userID == submitterID {
		return false
	}
	if step.ApproverType == "user" {
		return step.UserID == userID
	}
	return step.RoleID != "" && step.RoleID == userRoleID
}

var declineCategories = map[string]bool{"salary": true, "competing_offer": true, "personal": true, "role_mismatch": true, "other": true}

func ValidDeclineCategory(c string) bool { return declineCategories[c] }

// ValidateResponse covers the outcomes recorded after an offer is sent. Declining and cancelling are hard to undo, so they need a reason;
// accepting only takes an optional note.
func ValidateResponse(status, category, note string) error {
	note = trimSpace(note)
	switch status {
	case "accepted":
		return nil
	case "declined":
		if !ValidDeclineCategory(category) {
			return errors.New("Pilih kategori alasan kandidat menolak")
		}
		return ValidReason(note)
	case "cancelled":
		return ValidReason(note)
	}
	return errors.New("Status tidak dikenal")
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

const (
	MinReasonLength = 10
	MaxReasonLength = 500
)

// ValidReason is the rule for every explanation attached to a hard-to-undo decision (reject, decline, cancel, close).
func ValidReason(text string) error {
	text = trimSpace(text)
	n := utf8.RuneCountInString(text)
	if n < MinReasonLength {
		return errors.New("Alasan wajib diisi (minimal 10 karakter)")
	}
	if n > MaxReasonLength {
		return errors.New("Alasan maksimal 500 karakter")
	}
	return nil
}

// DefaultStageRule is what a tenant gets until it configures a stage: rejecting needs a written reason, other moves may carry a note.
func DefaultStageRule(stage string) (mode string, minLength int) {
	if stage == "rejected" {
		return "required", MinReasonLength
	}
	return "optional", MinReasonLength
}

func ValidateStageRule(stage, mode string, minLength int) error {
	if stage == "" {
		return errors.New("Tahap tidak dikenal")
	}
	if mode != "none" && mode != "optional" && mode != "required" {
		return errors.New("Mode catatan harus tidak ada, opsional, atau wajib")
	}
	if minLength < 3 || minLength > MaxReasonLength {
		return errors.New("Panjang minimal catatan harus 3 sampai 500 karakter")
	}
	return nil
}

// ValidateStageNote applies a tenant's rule for the note on moving a candidate into a stage.
func ValidateStageNote(mode string, minLength int, note string) error {
	note = trimSpace(note)
	if utf8.RuneCountInString(note) > MaxReasonLength {
		return errors.New("Catatan maksimal 500 karakter")
	}
	if mode == "required" && utf8.RuneCountInString(note) < minLength {
		return errors.New("Catatan wajib diisi (minimal " + itoa(minLength) + " karakter)")
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	d := ""
	for n > 0 {
		d = string(rune('0'+n%10)) + d
		n /= 10
	}
	return d
}

// Stage kinds give a custom stage its meaning, whatever the tenant calls it.
const (
	KindStart     = "start"
	KindNormal    = "normal"
	KindInterview = "interview"
	KindOffer     = "offer"
	KindHired     = "hired"
	KindRejected  = "rejected"
)

type Stage struct {
	Key      string
	Position int
	Kind     string
	Active   bool
}

func (s Stage) terminal() bool { return s.Kind == KindHired || s.Kind == KindRejected }

// CanMove decides a candidate's next step in the tenant's own pipeline: forward to the next active stage (or any later one when skipping is enabled),
// hired only from an offer stage, and rejection from any stage that is not already final.
func CanMove(stages []Stage, from, to string, allowSkip bool) bool {
	byKey := map[string]Stage{}
	for _, s := range stages {
		byKey[s.Key] = s
	}
	f, okF := byKey[from]
	t, okT := byKey[to]
	if !okF || !okT || f.terminal() || !t.Active || from == to {
		return false
	}
	switch t.Kind {
	case KindRejected:
		return true
	case KindHired:
		return f.Kind == KindOffer
	case KindStart:
		return false
	}
	if t.Position <= f.Position {
		return false
	}
	if allowSkip {
		return true
	}
	for _, s := range stages {
		if s.Active && !s.terminal() && s.Position > f.Position && s.Position < t.Position {
			return false
		}
	}
	return true
}

var stageKey = regexp.MustCompile(`^[a-z0-9_]{2,30}$`)

// ValidateStageDefinition checks a new custom stage. The start, hired and rejected stages exist once per pipeline, so they cannot be added.
func ValidateStageDefinition(key, name, kind string) error {
	if !stageKey.MatchString(key) {
		return errors.New("Kode tahap harus huruf kecil, angka, atau garis bawah (2-30 karakter)")
	}
	name = trimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return errors.New("Nama tahap wajib diisi (maksimal 60 karakter)")
	}
	if kind != KindNormal && kind != KindInterview && kind != KindOffer {
		return errors.New("Tahap baru harus berjenis umum, interview, atau penawaran")
	}
	return nil
}

func AllowsInterviews(kind string) bool { return kind == KindNormal || kind == KindInterview }
func AllowsOffers(kind string) bool     { return kind == KindOffer }
