package http

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"sistem-payroll/backend/internal/domain/attendance"
)

const (
	codePeriodLocked     = "PERIOD_LOCKED"
	codeCorrectionWindow = "CORRECTION_WINDOW"

	minCorrectionReason    = 10
	maxCorrectionReason    = 1000
	defaultCorrectionDays  = 7
	settingCorrectionDays  = "attendance.correction_max_days_back"
	historyKindCorrection  = "correction"
	historyKindHRCorrected = "hr_correction"
	historyKindClock       = "clock"
)

// periodLockedError is returned when a write would touch attendance of a locked or paid payroll period.
type periodLockedError struct{ Name string }

func (e *periodLockedError) Error() string {
	return "Absensi pada periode payroll " + e.Name + " sudah dikunci dan tidak dapat diubah."
}

func writePeriodLocked(w http.ResponseWriter, e *periodLockedError) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]interface{}{"error": e.Error(), "code": codePeriodLocked, "period": e.Name})
}

// lockedPeriodName asks the database function the trigger uses, so the application and the backstop agree.
func lockedPeriodName(q execer, companyID string, date time.Time) (string, error) {
	var name sql.NullString
	err := q.QueryRow(`SELECT attendance_locked_period($1::uuid, $2::date)`, companyID, date).Scan(&name)
	return name.String, err
}

// correctionEarliest is the oldest work date a correction may still touch, counted in the company zone.
func (s *Server) correctionEarliest(companyID string, today time.Time) (time.Time, int) {
	days := int(num(s.loadSettings(companyID), settingCorrectionDays))
	if days < 1 {
		days = defaultCorrectionDays
	}
	return today.AddDate(0, 0, -days), days
}

func writeCorrectionWindow(w http.ResponseWriter, days int) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]interface{}{
		"error": fmt.Sprintf("Koreksi hanya dapat dilakukan sampai %d hari ke belakang. Hubungi HR bila tanggalnya lebih lama.", days),
		"code":  codeCorrectionWindow,
	})
}

func reasonLength(reason string) int { return utf8.RuneCountInString(reason) }

// clockInstants turns the HH:MM values of a correction into timestamps on the work date; a shift that ends the next day
// lets the clock-out fall on that day. outMin < 0 means no clock-out.
func clockInstants(date time.Time, inMin, outMin int, shift attendance.Shift, loc *time.Location) (time.Time, *time.Time, string) {
	y, m, d := date.Date()
	in := time.Date(y, m, d, inMin/60, inMin%60, 0, 0, loc)
	if outMin < 0 {
		return in, nil, ""
	}
	out := time.Date(y, m, d, outMin/60, outMin%60, 0, 0, loc)
	if out.Before(in) && shift.Overnight() {
		out = out.AddDate(0, 0, 1)
	}
	if out.Before(in) {
		return in, nil, "Jam pulang lebih awal dari jam masuk"
	}
	return in, &out, ""
}

// recordSnapshot is the part of a daily record a before/after image keeps.
type recordSnapshot struct {
	Exists     bool       `json:"exists"`
	ClockIn    *time.Time `json:"clock_in"`
	ClockOut   *time.Time `json:"clock_out"`
	Late       int        `json:"late_minutes"`
	EarlyLeave int        `json:"early_leave_minutes"`
	Source     string     `json:"source"`
	Note       string     `json:"note"`
}

// loadSnapshotTx reads the record of one work date; the id is empty when the day has no record.
func loadSnapshotTx(q execer, companyID, ext string, date time.Time, forUpdate bool) (string, recordSnapshot, error) {
	query := `SELECT id::text, clock_in, clock_out, late_minutes, early_leave_minutes, source, COALESCE(note, '')
		FROM attendance_records WHERE company_id = $1 AND employee_external_id = $2 AND work_date = $3`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	var id string
	var in, out sql.NullTime
	snap := recordSnapshot{Exists: true}
	err := q.QueryRow(query, companyID, ext, date).Scan(&id, &in, &out, &snap.Late, &snap.EarlyLeave, &snap.Source, &snap.Note)
	if err == sql.ErrNoRows {
		return "", recordSnapshot{}, nil
	}
	if err != nil {
		return "", recordSnapshot{}, err
	}
	if in.Valid {
		snap.ClockIn = &in.Time
	}
	if out.Valid {
		snap.ClockOut = &out.Time
	}
	return id, snap, nil
}

func snapshotJSON(snap *recordSnapshot) interface{} {
	if snap == nil || !snap.Exists {
		return nil
	}
	b, _ := json.Marshal(snap)
	return string(b)
}

// insertHistory appends one before/after row; before is nil when the day had no record.
func insertHistory(q execer, companyID, ext string, date time.Time, recordID string, before, after *recordSnapshot, kind, requestID, actorID string) error {
	var req, actor interface{}
	if requestID != "" {
		req = requestID
	}
	if actorID != "" {
		actor = actorID
	}
	_, err := q.Exec(`INSERT INTO attendance_record_history (record_id, company_id, employee_external_id, work_date, before, after, change_kind, request_id, changed_by)
		VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8::uuid, $9::uuid)`,
		recordID, companyID, ext, date, snapshotJSON(before), snapshotJSON(after), kind, req, actor)
	return err
}

// recordClockHistory logs a clock-in or clock-out inside the clock transaction.
func recordClockHistory(q execer, companyID, ext string, date time.Time, recordID string, before *recordSnapshot, actorID string) error {
	_, after, err := loadSnapshotTx(q, companyID, ext, date, false)
	if err != nil {
		return err
	}
	return insertHistory(q, companyID, ext, date, recordID, before, &after, historyKindClock, "", actorID)
}

type correctionWrite struct {
	CompanyID, Ext string
	Date           time.Time
	ClockIn        time.Time
	ClockOut       *time.Time
	Shift          attendance.Shift
	Loc            *time.Location
	Note           string
	ActorID        string
	Kind           string
	RequestID      string
	IP             string
	Now            time.Time
}

// writeCorrection is the single path that changes a daily record on someone's say-so (HR direct or approved request):
// lock check, before image, upsert with lateness recomputed from the shift, history row and evidence event, all in tx.
func writeCorrection(tx *sql.Tx, c correctionWrite) (string, error) {
	locked, err := lockedPeriodName(tx, c.CompanyID, c.Date)
	if err != nil {
		return "", err
	}
	if locked != "" {
		return "", &periodLockedError{Name: locked}
	}
	_, before, err := loadSnapshotTx(tx, c.CompanyID, c.Ext, c.Date, true)
	if err != nil {
		return "", err
	}
	start, end := c.Shift.Span(c.Date, c.Loc)
	early := 0
	var out interface{}
	if c.ClockOut != nil {
		out = *c.ClockOut
		early = attendance.EarlyAt(*c.ClockOut, end)
	}
	var recordID string
	err = tx.QueryRow(`
		INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes, early_leave_minutes, source, note, corrected_by,
			shift_id, shift_start_min, shift_end_min, shift_grace_min)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'correction', $8, $9, NULLIF($10, '')::uuid, $11, $12, $13)
		ON CONFLICT (company_id, employee_external_id, work_date) DO UPDATE SET clock_in = EXCLUDED.clock_in, clock_out = EXCLUDED.clock_out,
			late_minutes = EXCLUDED.late_minutes, early_leave_minutes = EXCLUDED.early_leave_minutes, source = 'correction', note = EXCLUDED.note,
			corrected_by = EXCLUDED.corrected_by, shift_id = EXCLUDED.shift_id, shift_start_min = EXCLUDED.shift_start_min,
			shift_end_min = EXCLUDED.shift_end_min, shift_grace_min = EXCLUDED.shift_grace_min, updated_at = CURRENT_TIMESTAMP
		RETURNING id::text`,
		c.CompanyID, c.Ext, c.Date, c.ClockIn, out, attendance.LateAt(c.ClockIn, start, c.Shift.GraceMin), early, c.Note, c.ActorID,
		c.Shift.ID, c.Shift.StartMin, c.Shift.EndMin, c.Shift.GraceMin).Scan(&recordID)
	if err != nil {
		return "", err
	}
	_, after, err := loadSnapshotTx(tx, c.CompanyID, c.Ext, c.Date, false)
	if err != nil {
		return "", err
	}
	var prior *recordSnapshot
	if before.Exists {
		prior = &before
	}
	if err := insertHistory(tx, c.CompanyID, c.Ext, c.Date, recordID, prior, &after, c.Kind, c.RequestID, c.ActorID); err != nil {
		return "", err
	}
	_, err = tx.Exec(`INSERT INTO attendance_events (company_id, employee_external_id, work_date, kind, result_code, server_time, geofence_status, device_status, ip, flags, record_id)
		VALUES ($1, $2, $3, 'correction', $4, $5, 'disabled', 'off', $6, '{}', $7::uuid)`,
		c.CompanyID, c.Ext, c.Date, c.Kind, c.Now, c.IP, recordID)
	return recordID, err
}
