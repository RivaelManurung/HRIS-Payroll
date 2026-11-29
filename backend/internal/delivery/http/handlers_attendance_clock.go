package http

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func clockPolicy(cfg map[string]interface{}) attendance.Policy {
	policy, _ := cfg["attendance.holiday_clock_policy"].(string)
	return attendance.Policy{
		BeforeMin:    int(num(cfg, "attendance.clock_in_window_before_min")),
		AfterMin:     int(num(cfg, "attendance.clock_out_window_after_min")),
		MinWorkMin:   int(num(cfg, "attendance.min_work_minutes")),
		HolidayAllow: policy == "allow",
	}
}

func (sh shiftRow) domain() *attendance.Shift {
	return &attendance.Shift{ID: sh.ID, Name: sh.Name, StartMin: sh.startM, EndMin: sh.endM, GraceMin: sh.Grace}
}

// loadClockDay gathers what the guards need for one work date of one employee.
func (s *Server) loadClockDay(companyID, ext string, date time.Time, cfg map[string]interface{}) (attendance.Day, error) {
	d := attendance.Day{Date: date}
	sh, err := s.shiftFor(companyID, ext, date, true)
	switch {
	case err == nil:
		d.Shift = sh.domain()
	case !errors.Is(err, sql.ErrNoRows):
		return d, err
	}
	saturdayRest, _ := cfg["overtime.saturday_is_rest_day"].(bool)
	d.RestDay = overtime.DayTypeFor(date, saturdayRest) != overtime.Workday

	var holiday sql.NullString
	if err := s.DB.QueryRow(`
		SELECT (SELECT h.name FROM holidays h WHERE h.date = $3 AND h.is_active AND (h.company_id IS NULL OR h.company_id = $1) ORDER BY h.company_id NULLS LAST LIMIT 1),
		       EXISTS (SELECT 1 FROM employee_requests r WHERE r.company_id = $1 AND r.employee_external_id = $2 AND r.type = 'overtime' AND r.status = 'approved' AND r.request_date = $3),
		       EXISTS (SELECT 1 FROM leave_requests l WHERE l.company_id = $1 AND l.employee_external_id = $2 AND l.status = 'approved'
		               AND l.start_date <= $3 AND l.end_date >= $3 AND NOT (COALESCE(l.is_half_day, FALSE) AND l.start_date = l.end_date))`,
		companyID, ext, date).Scan(&holiday, &d.OvertimeApproved, &d.OnLeave); err != nil {
		return d, err
	}
	d.Holiday = holiday.String

	var in, out sql.NullTime
	var startM, endM, graceM sql.NullInt64
	err = s.DB.QueryRow(`SELECT clock_in, clock_out, shift_start_min, shift_end_min, shift_grace_min FROM attendance_records
		WHERE company_id = $1 AND employee_external_id = $2 AND work_date = $3`, companyID, ext, date).Scan(&in, &out, &startM, &endM, &graceM)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	d.Record = &attendance.Record{}
	if in.Valid {
		d.Record.ClockIn = &in.Time
	}
	if out.Valid {
		d.Record.ClockOut = &out.Time
	}
	if startM.Valid && endM.Valid && graceM.Valid {
		d.RecordShift = &attendance.Shift{StartMin: int(startM.Int64), EndMin: int(endM.Int64), GraceMin: int(graceM.Int64)}
	}
	if d.RecordShift != nil && d.Shift != nil {
		d.RecordShift.ID, d.RecordShift.Name = d.Shift.ID, d.Shift.Name
	}
	return d, nil
}

type clockPlan struct {
	loc    *time.Location
	policy attendance.Policy
	day    attendance.Day
	now    time.Time
}

// planClock resolves the work date for an action and evaluates the guards against it.
func (s *Server) planClock(companyID, ext string, action attendance.Action) (clockPlan, attendance.Verdict, error) {
	now := s.now()
	loc := s.companyZone(companyID)
	cfg := s.loadSettings(companyID)
	policy := clockPolicy(cfg)
	today := businessDate(now, loc)
	var days [3]attendance.Day
	for i, offset := range []int{-1, 0, 1} {
		if offset == 1 && action == attendance.ActionOut {
			continue
		}
		d, err := s.loadClockDay(companyID, ext, today.AddDate(0, 0, offset), cfg)
		if err != nil {
			return clockPlan{}, attendance.Verdict{}, err
		}
		days[i] = d
	}
	day := attendance.ChooseDay(now, loc, action, days[0], days[1], days[2], policy)
	return clockPlan{loc: loc, policy: policy, day: day, now: now}, attendance.Evaluate(now, loc, action, day, policy), nil
}

func writeClockError(w http.ResponseWriter, v attendance.Verdict, rec *recordView) {
	status := http.StatusUnprocessableEntity
	switch v.Code {
	case attendance.CodeAlreadyIn, attendance.CodeAlreadyOut, attendance.CodeNotClockedIn:
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]interface{}{"error": v.Message, "code": v.Code, "record": rec})
}

// loadRecordView returns the stored record for a work date, or nil.
func (s *Server) loadRecordView(companyID, ext string, date time.Time, loc *time.Location) *recordView {
	rows := s.queryRecords(companyID, ext, date, date, loc)
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func (s *Server) HandlePortalClock(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	action := attendance.Action(chi.URLParam(r, "action"))
	if action != attendance.ActionIn && action != attendance.ActionOut {
		writeError(w, http.StatusNotFound, "Aksi tidak dikenal")
		return
	}
	if wait, ok := s.allowClockAttempt(claims.CompanyID + ":" + claims.EmployeeExternalID); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan absen. Tunggu sebentar lalu coba lagi.", "code": "RATE_LIMITED"})
		return
	}
	body, err := readClockBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	plan, verdict, err := s.planClock(claims.CompanyID, claims.EmployeeExternalID, action)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !verdict.OK {
		s.rejectClock(w, r, claims, action, plan, verdict)
		return
	}
	if verdict.Replay {
		rec := s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc)
		writeJSON(w, http.StatusOK, map[string]interface{}{"message": clockMessage(action, rec), "replay": true, "record": rec})
		return
	}
	locked, err := lockedPeriodName(s.DB, claims.CompanyID, plan.day.Date)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if locked != "" {
		s.rejectClock(w, r, claims, action, plan, attendance.Verdict{Code: codePeriodLocked, Message: (&periodLockedError{Name: locked}).Error()})
		return
	}
	ev, rej, err := s.assessEvidence(r, claims, plan, body)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if rej != nil {
		s.failClock(w, r, claims, action, plan, ev, rej)
		return
	}
	if action == attendance.ActionIn {
		s.commitClockIn(w, r, claims, plan, verdict, ev)
		return
	}
	s.commitClockOut(w, r, claims, plan, verdict, ev)
}

func clockMessage(action attendance.Action, rec *recordView) string {
	if action == attendance.ActionIn {
		if rec != nil {
			return "Absen masuk tercatat pukul " + rec.ClockIn
		}
		return "Absen masuk tercatat"
	}
	if rec != nil {
		return "Absen pulang tercatat pukul " + rec.ClockOut
	}
	return "Absen pulang tercatat"
}

func (s *Server) rejectClock(w http.ResponseWriter, r *http.Request, claims *auth.Claims, action attendance.Action, plan clockPlan, v attendance.Verdict) {
	RecordAuditLog(s.DB, claims.UserID, "CLOCK_REJECTED", "Attendance", claims.EmployeeExternalID,
		map[string]interface{}{"code": v.Code, "action": string(action), "work_date": plan.day.Date.Format(dateLayout), "at": plan.now.UTC().Format(time.RFC3339)}, r.RemoteAddr)
	bare := &evidence{ip: r.RemoteAddr, ua: clientAgent(r), geo: attendance.GeofenceResult{Status: attendance.GeofenceDisabled}, device: attendance.DeviceResult{Status: attendance.DeviceStatusOff}}
	if err := insertAttendanceEvent(s.DB, claims, "rejected", v.Code, plan, bare, ""); err != nil {
		slog.Error("attendance event write failed", "code", v.Code, "error", err)
	}
	writeClockError(w, v, s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc))
}

func (s *Server) commitClockIn(w http.ResponseWriter, r *http.Request, claims *auth.Claims, plan clockPlan, v attendance.Verdict, ev *evidence) {
	shift := plan.day.Shift
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRow(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, late_minutes, source, shift_id, shift_start_min, shift_end_min, shift_grace_min)
		VALUES ($1, $2, $3, $4, $5, 'self', NULLIF($6, '')::uuid, $7, $8, $9)
		ON CONFLICT (company_id, employee_external_id, work_date) DO NOTHING RETURNING id::text`,
		claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.now, v.Late, shift.ID, shift.StartMin, shift.EndMin, shift.GraceMin).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		s.answerRace(w, r, claims, attendance.ActionIn, plan)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CLOCK_IN", "Attendance", id,
		map[string]interface{}{"work_date": plan.day.Date.Format(dateLayout), "late_minutes": v.Late, "shift": shift.Name}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := recordClockHistory(tx, claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, id, nil, claims.UserID); err != nil {
		internalError(w, r, err)
		return
	}
	if !s.saveEvidence(w, r, tx, claims, attendance.ActionIn, "clock_in", plan, ev, id) {
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	rec := s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc)
	writeJSON(w, http.StatusCreated, map[string]interface{}{"message": clockMessage(attendance.ActionIn, rec), "record": rec, "evidence": evidenceView(ev)})
}

func (s *Server) commitClockOut(w http.ResponseWriter, r *http.Request, claims *auth.Claims, plan clockPlan, v attendance.Verdict, ev *evidence) {
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	_, prior, err := loadSnapshotTx(tx, claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, true)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var id string
	err = tx.QueryRow(`UPDATE attendance_records SET clock_out = $4, early_leave_minutes = $5, updated_at = CURRENT_TIMESTAMP
		WHERE company_id = $1 AND employee_external_id = $2 AND work_date = $3 AND clock_in IS NOT NULL AND clock_out IS NULL RETURNING id::text`,
		claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.now, v.Early).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		s.answerRace(w, r, claims, attendance.ActionOut, plan)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CLOCK_OUT", "Attendance", id,
		map[string]interface{}{"work_date": plan.day.Date.Format(dateLayout), "early_leave_minutes": v.Early}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := recordClockHistory(tx, claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, id, &prior, claims.UserID); err != nil {
		internalError(w, r, err)
		return
	}
	if !s.saveEvidence(w, r, tx, claims, attendance.ActionOut, "clock_out", plan, ev, id) {
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	rec := s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": clockMessage(attendance.ActionOut, rec), "record": rec, "evidence": evidenceView(ev)})
}

// saveEvidence stores the evidence inside the clock transaction. A selfie that was claimed in the meantime aborts the
// clock (the deferred rollback undoes the record) and is answered as a rejection.
func (s *Server) saveEvidence(w http.ResponseWriter, r *http.Request, tx *sql.Tx, claims *auth.Claims, action attendance.Action, kind string, plan clockPlan, ev *evidence, recordID string) bool {
	err := s.persistEvidenceTx(tx, r, claims, kind, plan, ev, recordID)
	if err == nil {
		return true
	}
	if errors.Is(err, errSelfieUnavailable) {
		tx.Rollback()
		s.failClock(w, r, claims, action, plan, ev, &clockRejection{http.StatusUnprocessableEntity, attendance.CodeSelfieInvalid, "Foto selfie tidak valid atau sudah kedaluwarsa. Ambil foto lagi."})
		return false
	}
	internalError(w, r, err)
	return false
}

// answerRace handles a concurrent request that won the write: the loser re-evaluates against the stored record, so a
// double click gets the same result and a genuine duplicate gets the structured 409.
func (s *Server) answerRace(w http.ResponseWriter, r *http.Request, claims *auth.Claims, action attendance.Action, plan clockPlan) {
	d, err := s.loadClockDay(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, s.loadSettings(claims.CompanyID))
	if err != nil {
		internalError(w, r, err)
		return
	}
	v := attendance.Evaluate(s.now(), plan.loc, action, d, plan.policy)
	rec := s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc)
	if v.OK {
		writeJSON(w, http.StatusOK, map[string]interface{}{"message": clockMessage(action, rec), "replay": true, "record": rec})
		return
	}
	writeClockError(w, v, rec)
}

type windowView struct {
	ClockInOpens   string `json:"clock_in_opens"`
	ClockInCloses  string `json:"clock_in_closes"`
	ClockOutCloses string `json:"clock_out_closes"`
}

type dayView struct {
	Kind             string `json:"kind"` // workday, rest_day, holiday
	HolidayName      string `json:"holiday_name,omitempty"`
	OnLeave          bool   `json:"on_leave"`
	OvertimeApproved bool   `json:"overtime_approved"`
}

// HandlePortalAttendanceToday is what the clock screen renders: the server time, the work date in the company
// zone, the shift, the kind of day, the clock windows and which button is allowed, with the reason when none is.
func (s *Server) HandlePortalAttendanceToday(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	plan, in, err := s.planClock(claims.CompanyID, claims.EmployeeExternalID, attendance.ActionIn)
	if err != nil {
		internalError(w, r, err)
		return
	}
	state, reasonCode, reason := "clock_in", "", ""
	if !in.OK || in.Replay {
		outPlan, out, err := s.planClock(claims.CompanyID, claims.EmployeeExternalID, attendance.ActionOut)
		if err != nil {
			internalError(w, r, err)
			return
		}
		switch {
		case out.OK && !out.Replay:
			plan, state = outPlan, "clock_out"
		case in.Code == attendance.CodeAlreadyIn || in.Replay:
			plan, state, reasonCode, reason = outPlan, "none", out.Code, out.Message
			if out.OK {
				reasonCode, reason = attendance.CodeAlreadyOut, "Absen hari ini sudah lengkap."
			}
		default:
			state, reasonCode, reason = "none", in.Code, in.Message
		}
	}
	day := plan.day
	view := map[string]interface{}{
		"server_time": plan.now.In(plan.loc).Format(time.RFC3339),
		"timezone":    plan.loc.String(),
		"work_date":   day.Date.Format(dateLayout),
		"day":         dayViewOf(day),
		"action":      state,
		"reason_code": reasonCode,
		"reason":      reason,
		"record":      s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, day.Date, plan.loc),
		"shift":       nil,
		"window":      nil,
	}
	policy, err := s.evidencePolicyView(claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	view["evidence"] = policy
	if sh := effectiveShiftOf(day); sh != nil {
		start, end := sh.Span(day.Date, plan.loc)
		view["shift"] = map[string]interface{}{"name": sh.Name, "start": clockText(sh.StartMin), "end": clockText(sh.EndMin), "grace_minutes": sh.GraceMin, "overnight": sh.Overnight()}
		view["window"] = windowView{
			ClockInOpens:   start.Add(-time.Duration(plan.policy.BeforeMin) * time.Minute).Format(time.RFC3339),
			ClockInCloses:  end.Format(time.RFC3339),
			ClockOutCloses: end.Add(time.Duration(plan.policy.AfterMin) * time.Minute).Format(time.RFC3339),
		}
	}
	writeJSON(w, http.StatusOK, view)
}

func effectiveShiftOf(d attendance.Day) *attendance.Shift {
	if d.Record != nil && d.RecordShift != nil {
		return d.RecordShift
	}
	return d.Shift
}

func dayViewOf(d attendance.Day) dayView {
	v := dayView{Kind: "workday", OnLeave: d.OnLeave, OvertimeApproved: d.OvertimeApproved, HolidayName: d.Holiday}
	switch {
	case d.Holiday != "":
		v.Kind = "holiday"
	case d.RestDay:
		v.Kind = "rest_day"
	}
	return v
}
