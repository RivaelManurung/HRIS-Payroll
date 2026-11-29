package attendance

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Rejection codes the portal maps to friendly text; they are a contract with the frontend.
const (
	CodeNotWorkday    = "NOT_WORKDAY"
	CodeHoliday       = "HOLIDAY"
	CodeOnLeave       = "ON_LEAVE"
	CodeOutsideWindow = "OUTSIDE_WINDOW"
	CodeTooSoon       = "TOO_SOON"
	CodeAlreadyIn     = "ALREADY_CLOCKED_IN"
	CodeAlreadyOut    = "ALREADY_CLOCKED_OUT"
	CodeNoShift       = "NO_SHIFT"
	CodeNotClockedIn  = "NOT_CLOCKED_IN"
)

// ReplayWindow is how long a repeated identical request is answered with the stored result instead of an error.
const ReplayWindow = 10 * time.Second

type Action string

const (
	ActionIn  Action = "in"
	ActionOut Action = "out"
)

// Shift times are minutes after midnight in the company zone; EndMin <= StartMin means the shift ends the next day.
type Shift struct {
	ID       string
	Name     string
	StartMin int
	EndMin   int
	GraceMin int
}

func (s Shift) Overnight() bool { return s.EndMin <= s.StartMin }

func (s Shift) DurationMin() int {
	if s.Overnight() {
		return 1440 - s.StartMin + s.EndMin
	}
	return s.EndMin - s.StartMin
}

// Span returns the absolute start and end of the shift whose work date is date (a calendar date held as UTC midnight).
func (s Shift) Span(date time.Time, loc *time.Location) (time.Time, time.Time) {
	y, m, d := date.Date()
	start := time.Date(y, m, d, s.StartMin/60, s.StartMin%60, 0, 0, loc)
	endDay := d
	if s.Overnight() {
		endDay++
	}
	return start, time.Date(y, m, endDay, s.EndMin/60, s.EndMin%60, 0, 0, loc)
}

type Policy struct {
	BeforeMin    int
	AfterMin     int
	MinWorkMin   int
	HolidayAllow bool
}

type Record struct {
	ClockIn  *time.Time
	ClockOut *time.Time
}

// Day is everything the guards need to know about one work date of one employee.
type Day struct {
	Date             time.Time
	Shift            *Shift
	RecordShift      *Shift // copy taken when the record was created; wins over Shift so edits never rewrite history
	RestDay          bool
	Holiday          string
	OvertimeApproved bool
	OnLeave          bool
	Record           *Record
}

type Verdict struct {
	OK      bool
	Replay  bool
	Code    string
	Message string
	Late    int
	Early   int
}

func (d Day) effectiveShift() *Shift {
	if d.Record != nil && d.RecordShift != nil {
		return d.RecordShift
	}
	return d.Shift
}

// LateAt counts from the shift start once the grace period has been exceeded.
func LateAt(in, start time.Time, grace int) int {
	if !in.After(start.Add(time.Duration(grace) * time.Minute)) {
		return 0
	}
	return int(in.Sub(start) / time.Minute)
}

func EarlyAt(out, end time.Time) int {
	if !out.Before(end) {
		return 0
	}
	return int(end.Sub(out) / time.Minute)
}

func reject(code, msg string) Verdict { return Verdict{Code: code, Message: msg} }

func hhmm(t time.Time, loc *time.Location) string { return t.In(loc).Format("15:04") }

// Evaluate decides whether a clock action is allowed at now. The order matters: a repeated request is answered before
// the day rules, so a double click never turns into an error.
func Evaluate(now time.Time, loc *time.Location, action Action, d Day, p Policy) Verdict {
	rec := d.Record
	switch action {
	case ActionIn:
		if rec != nil && rec.ClockIn != nil {
			if now.Sub(*rec.ClockIn) <= ReplayWindow {
				return Verdict{OK: true, Replay: true}
			}
			return reject(CodeAlreadyIn, "Anda sudah absen masuk pukul "+hhmm(*rec.ClockIn, loc)+".")
		}
	case ActionOut:
		if rec == nil || rec.ClockIn == nil {
			return reject(CodeNotClockedIn, "Anda belum absen masuk, jadi belum bisa absen pulang.")
		}
		if rec.ClockOut != nil {
			if now.Sub(*rec.ClockOut) <= ReplayWindow {
				return Verdict{OK: true, Replay: true}
			}
			return reject(CodeAlreadyOut, "Anda sudah absen pulang pukul "+hhmm(*rec.ClockOut, loc)+".")
		}
	}
	shift := d.effectiveShift()
	if shift == nil {
		return reject(CodeNoShift, "Anda belum memiliki jadwal shift. Hubungi HR untuk mengatur shift Anda.")
	}
	start, end := shift.Span(d.Date, loc)
	if action == ActionIn {
		if v, blocked := dayRule(d, p); blocked {
			return v
		}
		if d.OnLeave {
			return reject(CodeOnLeave, "Anda sedang cuti yang sudah disetujui pada tanggal ini, jadi tidak perlu absen.")
		}
		if now.Before(start.Add(-time.Duration(p.BeforeMin) * time.Minute)) {
			return reject(CodeOutsideWindow, "Absen masuk baru dibuka pukul "+hhmm(start.Add(-time.Duration(p.BeforeMin)*time.Minute), loc)+".")
		}
		if now.After(end) {
			return reject(CodeOutsideWindow, "Shift Anda sudah berakhir pukul "+hhmm(end, loc)+". Hubungi HR bila Anda lupa absen.")
		}
		return Verdict{OK: true, Late: LateAt(now, start, shift.GraceMin)}
	}
	if closes := end.Add(time.Duration(p.AfterMin) * time.Minute); now.After(closes) {
		return reject(CodeOutsideWindow, "Batas absen pulang sudah lewat (pukul "+hhmm(closes, loc)+"). Hubungi HR untuk koreksi.")
	}
	if now.Sub(*rec.ClockIn) < time.Duration(p.MinWorkMin)*time.Minute {
		return reject(CodeTooSoon, fmt.Sprintf("Absen pulang baru bisa dilakukan minimal %d menit setelah absen masuk.", p.MinWorkMin))
	}
	return Verdict{OK: true, Early: EarlyAt(now, end)}
}

func dayRule(d Day, p Policy) (Verdict, bool) {
	if d.Holiday == "" && !d.RestDay {
		return Verdict{}, false
	}
	if d.OvertimeApproved || (d.Holiday != "" && p.HolidayAllow) {
		return Verdict{}, false
	}
	if d.Holiday != "" {
		return reject(CodeHoliday, "Hari ini libur ("+d.Holiday+"). Absen di hari libur hanya bisa bila lembur Anda sudah disetujui."), true
	}
	return reject(CodeNotWorkday, "Hari ini bukan hari kerja. Absen di luar hari kerja hanya bisa bila lembur Anda sudah disetujui."), true
}

// ChooseDay picks the work date a clock action at now belongs to: today's shift normally, the shift that started
// yesterday when it is still running, or the next calendar day's shift when its window already opened.
func ChooseDay(now time.Time, loc *time.Location, action Action, prev, today, next Day, p Policy) Day {
	if action == ActionOut {
		return chooseForOut(now, loc, prev, today, p)
	}
	for _, d := range []Day{today, prev, next} {
		if inWindow(now, loc, d, p) {
			return d
		}
	}
	return today
}

func inWindow(now time.Time, loc *time.Location, d Day, p Policy) bool {
	shift := d.effectiveShift()
	if shift == nil {
		return false
	}
	start, end := shift.Span(d.Date, loc)
	return !now.Before(start.Add(-time.Duration(p.BeforeMin)*time.Minute)) && !now.After(end)
}

func chooseForOut(now time.Time, loc *time.Location, prev, today Day, p Policy) Day {
	open := func(d Day) bool { return d.Record != nil && d.Record.ClockIn != nil && d.Record.ClockOut == nil }
	if open(today) {
		return today
	}
	if open(prev) {
		if shift := prev.effectiveShift(); shift != nil {
			if _, end := shift.Span(prev.Date, loc); !now.After(end.Add(time.Duration(p.AfterMin) * time.Minute)) {
				return prev
			}
		}
	}
	if today.Record != nil && today.Record.ClockIn != nil {
		return today
	}
	if prev.Record != nil && prev.Record.ClockOut != nil && now.Sub(*prev.Record.ClockOut) <= ReplayWindow {
		return prev
	}
	return today
}

// WorkDate is the calendar date of instant t in the company zone, held as UTC midnight.
func WorkDate(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

var zonePattern = regexp.MustCompile(`^(UTC|[A-Za-z_]+(/[A-Za-z0-9_+\-]+)+)$`)

// LoadZone accepts an IANA zone name only; short names such as WIB and the process-local zone are refused.
func LoadZone(name string) (*time.Location, error) {
	if len(name) > 64 || !zonePattern.MatchString(name) {
		return nil, errors.New("Zona waktu harus berupa nama IANA, misalnya Asia/Jakarta, Asia/Makassar, atau Asia/Jayapura")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("Zona waktu tidak dikenal: " + name)
	}
	return loc, nil
}
