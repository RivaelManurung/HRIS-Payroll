package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const (
	maxDecisionNote   = 500
	correctionPending = "pending"
	notifyKind        = "attendance_correction"
)

var correctionStatuses = map[string]bool{"pending": true, "approved": true, "rejected": true, "cancelled": true}

type correctionRow struct {
	ID, Ext, Name, Reason, Status, RequestedBy, DecidedByName, Note string
	WorkDate, CreatedAt                                             time.Time
	In                                                              time.Time
	Out, DecidedAt                                                  sql.NullTime
	Original                                                        []byte
}

const correctionSelect = `SELECT c.id::text, c.employee_external_id, COALESCE(es.name, c.employee_external_id), c.reason, c.status, c.requested_by::text,
		COALESCE(du.name, ''), COALESCE(c.decision_note, ''), c.work_date, c.created_at, c.requested_clock_in, c.requested_clock_out, c.decided_at, c.original
	FROM attendance_correction_requests c
	LEFT JOIN employee_snapshots es ON es.company_id = c.company_id AND es.employee_external_id = c.employee_external_id AND es.period_id IS NULL
	LEFT JOIN users du ON du.id = c.decided_by`

func scanCorrection(sc interface{ Scan(...interface{}) error }) (correctionRow, error) {
	var c correctionRow
	err := sc.Scan(&c.ID, &c.Ext, &c.Name, &c.Reason, &c.Status, &c.RequestedBy, &c.DecidedByName, &c.Note, &c.WorkDate, &c.CreatedAt, &c.In, &c.Out, &c.DecidedAt, &c.Original)
	return c, err
}

func clockOf(t time.Time, loc *time.Location) string { return t.In(loc).Format("15:04") }

// snapshotView renders a stored before/after image with clock times in the company zone.
func snapshotView(raw []byte, loc *time.Location) interface{} {
	if len(raw) == 0 {
		return nil
	}
	var snap recordSnapshot
	if json.Unmarshal(raw, &snap) != nil || !snap.Exists {
		return map[string]interface{}{"exists": false}
	}
	v := map[string]interface{}{"exists": true, "late_minutes": snap.Late, "early_leave_minutes": snap.EarlyLeave, "source": snap.Source, "note": snap.Note,
		"clock_in": "", "clock_out": ""}
	if snap.ClockIn != nil {
		v["clock_in"] = clockOf(*snap.ClockIn, loc)
	}
	if snap.ClockOut != nil {
		v["clock_out"] = clockOf(*snap.ClockOut, loc)
	}
	return v
}

func correctionView(c correctionRow, loc *time.Location) map[string]interface{} {
	v := map[string]interface{}{
		"id": c.ID, "employee_id": c.Ext, "employee_name": c.Name, "work_date": c.WorkDate.Format(dateLayout), "reason": c.Reason, "status": c.Status,
		"requested_clock_in": clockOf(c.In, loc), "requested_clock_out": "", "original": snapshotView(c.Original, loc),
		"decided_by_name": c.DecidedByName, "decision_note": c.Note, "created_at": c.CreatedAt, "decided_at": nil,
	}
	if c.Out.Valid {
		v["requested_clock_out"] = clockOf(c.Out.Time, loc)
	}
	if c.DecidedAt.Valid {
		v["decided_at"] = c.DecidedAt.Time
	}
	return v
}

func (s *Server) notifyUser(q execer, userID, title, message, requestID string) error {
	_, err := q.Exec(`INSERT INTO notifications (id, user_id, title, message, channel, metadata_json) VALUES (uuid_generate_v4(), $1::uuid, $2, $3, 'in_app', $4::jsonb)`,
		userID, title, message, fmt.Sprintf(`{"kind":%q,"request_id":%q,"link":"/portal/attendance/corrections"}`, notifyKind, requestID))
	return err
}

func (s *Server) notifySupervisors(q execer, companyID, ext, title, message, requestID string) error {
	_, err := q.Exec(`INSERT INTO notifications (id, user_id, title, message, channel, metadata_json)
		SELECT uuid_generate_v4(), u.id, $1, $2, 'in_app', $3::jsonb FROM supervisor_mappings m
		JOIN users u ON u.company_id = m.company_id AND u.employee_external_id = m.supervisor_external_id
		WHERE m.company_id = $4 AND m.employee_external_id = $5`,
		title, message, fmt.Sprintf(`{"kind":%q,"request_id":%q,"link":"/admin/attendance?tab=corrections"}`, notifyKind, requestID), companyID, ext)
	return err
}

func isSupervisorOf(q execer, companyID, supervisorExt, ext string) (bool, error) {
	if supervisorExt == "" {
		return false, nil
	}
	var ok bool
	err := scanOptional(q.QueryRow(`SELECT EXISTS (SELECT 1 FROM supervisor_mappings WHERE company_id = $1 AND employee_external_id = $2 AND supervisor_external_id = $3)`,
		companyID, ext, supervisorExt), &ok)
	return ok, err
}

// HandlePortalSubmitCorrection files a correction request for the signed-in employee's own attendance.
func (s *Server) HandlePortalSubmitCorrection(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	var in struct {
		Date     string `json:"work_date"`
		ClockIn  string `json:"clock_in"`
		ClockOut string `json:"clock_out"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if n := reasonLength(in.Reason); n < minCorrectionReason || n > maxCorrectionReason {
		writeError(w, http.StatusBadRequest, "Alasan koreksi wajib diisi (minimal 10 karakter)")
		return
	}
	loc := s.companyZone(claims.CompanyID)
	today := businessDate(s.now(), loc)
	date, err := time.Parse(dateLayout, in.Date)
	if err != nil || date.After(today) {
		writeError(w, http.StatusBadRequest, "Tanggal tidak valid atau di masa depan")
		return
	}
	inMin, err := attendance.ParseClock(in.ClockIn)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Jam masuk wajib diisi dengan format HH:MM")
		return
	}
	outMin := -1
	if in.ClockOut != "" {
		if outMin, err = attendance.ParseClock(in.ClockOut); err != nil {
			writeError(w, http.StatusBadRequest, "Jam pulang tidak valid")
			return
		}
	}
	if earliest, days := s.correctionEarliest(claims.CompanyID, today); date.Before(earliest) {
		writeCorrectionWindow(w, days)
		return
	}
	shift, err := s.shiftForCorrection(claims.CompanyID, claims.EmployeeExternalID, date)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "Anda belum memiliki jadwal shift pada tanggal itu. Hubungi HR.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	clockIn, clockOut, problem := clockInstants(date, inMin, outMin, shift, loc)
	if problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	locked, err := lockedPeriodName(tx, claims.CompanyID, date)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if locked != "" {
		writePeriodLocked(w, &periodLockedError{Name: locked})
		return
	}
	_, original, err := loadSnapshotTx(tx, claims.CompanyID, claims.EmployeeExternalID, date, false)
	if err != nil {
		internalError(w, r, err)
		return
	}
	originalJSON, _ := json.Marshal(original)
	var out interface{}
	if clockOut != nil {
		out = *clockOut
	}
	var id string
	err = tx.QueryRow(`INSERT INTO attendance_correction_requests (company_id, employee_external_id, work_date, requested_clock_in, requested_clock_out, reason, requested_by, original)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8::jsonb) RETURNING id::text`,
		claims.CompanyID, claims.EmployeeExternalID, date, clockIn, out, in.Reason, claims.UserID, string(originalJSON)).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Sudah ada pengajuan koreksi yang menunggu keputusan untuk tanggal itu. Batalkan dulu bila ingin mengganti.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.notifySupervisors(tx, claims.CompanyID, claims.EmployeeExternalID, "Pengajuan koreksi absensi", "Ada pengajuan koreksi absensi tanggal "+in.Date+" yang menunggu keputusan.", id); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "SUBMIT_ATTENDANCE_CORRECTION", "AttendanceCorrection", id, map[string]interface{}{"date": in.Date, "reason": in.Reason}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	c, err := scanCorrection(s.DB.QueryRow(correctionSelect+` WHERE c.id = $1::uuid`, id))
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, correctionView(c, loc))
}

func (s *Server) queryCorrections(r *http.Request, where string, args []interface{}) ([]correctionRow, bool) {
	page := pageOf(r, 100)
	base := correctionSelect + ` WHERE ` + where
	rows, err := s.DB.Query(base+` ORDER BY c.created_at DESC, c.id`+fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2), append(append([]interface{}{}, args...), page.Limit, page.Offset)...)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var list []correctionRow
	for rows.Next() {
		c, err := scanCorrection(rows)
		if err != nil {
			return nil, false
		}
		list = append(list, c)
	}
	return list, rows.Err() == nil
}

func (s *Server) writeCorrectionList(w http.ResponseWriter, r *http.Request, companyID, where string, args []interface{}) {
	page := pageOf(r, 100)
	if !s.setTotal(w, r, page, correctionSelect+` WHERE `+where, args) {
		return
	}
	list, ok := s.queryCorrections(r, where, args)
	if !ok {
		internalError(w, r, errors.New("list attendance corrections"))
		return
	}
	loc := s.companyZone(companyID)
	out := make([]map[string]interface{}, 0, len(list))
	for _, c := range list {
		out = append(out, correctionView(c, loc))
	}
	writeJSON(w, http.StatusOK, out)
}

// HandlePortalListCorrections lists the signed-in employee's own requests.
func (s *Server) HandlePortalListCorrections(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	s.writeCorrectionList(w, r, claims.CompanyID, `c.company_id = $1 AND c.employee_external_id = $2`, []interface{}{claims.CompanyID, claims.EmployeeExternalID})
}

// HandlePortalCancelCorrection lets the owner withdraw a request that is still pending.
func (s *Server) HandlePortalCancelCorrection(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRow(`SELECT status FROM attendance_correction_requests WHERE id = $1::uuid AND company_id = $2 AND employee_external_id = $3 FOR UPDATE`,
		id, claims.CompanyID, claims.EmployeeExternalID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pengajuan koreksi tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if status != correctionPending {
		writeError(w, http.StatusConflict, "Pengajuan sudah diputuskan atau dibatalkan dan tidak dapat dibatalkan lagi")
		return
	}
	if _, err := tx.Exec(`UPDATE attendance_correction_requests SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid AND status = 'pending'`, id); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CANCEL_ATTENDANCE_CORRECTION", "AttendanceCorrection", id, map[string]interface{}{}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengajuan koreksi dibatalkan", "status": "cancelled"})
}

// HandleListCorrections lists requests the caller may decide: everyone's for attendance.manage, the team's for a supervisor.
func (s *Server) HandleListCorrections(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	where, args := "c.company_id = $1", []interface{}{claims.CompanyID}
	if !principalFrom(r.Context()).Has(rbac.AttendanceManage) {
		args = append(args, claims.EmployeeExternalID)
		where += fmt.Sprintf(` AND c.employee_external_id IN (SELECT employee_external_id FROM supervisor_mappings WHERE company_id = $1 AND supervisor_external_id = $%d)`, len(args))
	}
	q := r.URL.Query()
	if v := q.Get("status"); v != "" {
		if !correctionStatuses[v] {
			writeError(w, http.StatusBadRequest, "Status tidak dikenal")
			return
		}
		args = append(args, v)
		where += fmt.Sprintf(` AND c.status = $%d`, len(args))
	}
	if v := q.Get("employee"); v != "" {
		args = append(args, v)
		where += fmt.Sprintf(` AND c.employee_external_id = $%d`, len(args))
	}
	for key, op := range map[string]string{"from": ">=", "to": "<="} {
		if v := q.Get(key); v != "" {
			d, err := time.Parse(dateLayout, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "Tanggal tidak valid")
				return
			}
			args = append(args, d)
			where += fmt.Sprintf(` AND c.work_date %s $%d`, op, len(args))
		}
	}
	s.writeCorrectionList(w, r, claims.CompanyID, where, args)
}

// correctionAccess tells whether the caller may see a request: attendance.manage, or the direct supervisor.
func (s *Server) correctionAccess(r *http.Request, claims *auth.Claims, ext string) (bool, error) {
	if principalFrom(r.Context()).Has(rbac.AttendanceManage) {
		return true, nil
	}
	return isSupervisorOf(s.DB, claims.CompanyID, claims.EmployeeExternalID, ext)
}

func (s *Server) HandleGetCorrection(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	c, err := scanCorrection(s.DB.QueryRow(correctionSelect+` WHERE c.id = $1::uuid AND c.company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pengajuan koreksi tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	ok, err := s.correctionAccess(r, claims, c.Ext)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "Pengajuan koreksi tidak ditemukan")
		return
	}
	view := correctionView(c, s.companyZone(claims.CompanyID))
	view["can_decide"] = c.Status == correctionPending && c.RequestedBy != claims.UserID && c.Ext != claims.EmployeeExternalID
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) HandleApproveCorrection(w http.ResponseWriter, r *http.Request) {
	s.decideCorrection(w, r, "approved")
}

func (s *Server) HandleRejectCorrection(w http.ResponseWriter, r *http.Request) {
	s.decideCorrection(w, r, "rejected")
}

func (s *Server) decideCorrection(w http.ResponseWriter, r *http.Request, outcome string) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	note := strings.TrimSpace(body.Note)
	if outcome == "rejected" && reasonLength(note) < minCorrectionReason {
		writeError(w, http.StatusBadRequest, "Alasan penolakan wajib diisi (minimal 10 karakter)")
		return
	}
	if reasonLength(note) > maxDecisionNote {
		writeError(w, http.StatusBadRequest, "Catatan maksimal 500 karakter")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	c, err := scanCorrection(tx.QueryRow(correctionSelect+` WHERE c.id = $1::uuid AND c.company_id = $2 FOR UPDATE OF c`, chi.URLParam(r, "id"), claims.CompanyID))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pengajuan koreksi tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if c.RequestedBy == claims.UserID || c.Ext == claims.EmployeeExternalID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat memutuskan pengajuan koreksi milik sendiri. Minta atasan atau HR lain memutuskannya.")
		return
	}
	allowed := principalFrom(r.Context()).Has(rbac.AttendanceManage)
	if !allowed {
		if allowed, err = isSupervisorOf(tx, claims.CompanyID, claims.EmployeeExternalID, c.Ext); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "Anda bukan atasan langsung karyawan ini dan tidak memiliki izin mengelola kehadiran")
		return
	}
	if c.Status != correctionPending {
		writeError(w, http.StatusConflict, "Pengajuan sudah diputuskan atau dibatalkan")
		return
	}
	loc := s.companyZone(claims.CompanyID)
	if outcome == "approved" && !s.applyApproved(w, r, tx, claims, c, loc) {
		return
	}
	if _, err := tx.Exec(`UPDATE attendance_correction_requests SET status = $1, decided_by = $2::uuid, decided_at = CURRENT_TIMESTAMP, decision_note = NULLIF($3, ''), updated_at = CURRENT_TIMESTAMP
		WHERE id = $4::uuid AND status = 'pending'`, outcome, claims.UserID, note, c.ID); err != nil {
		internalError(w, r, err)
		return
	}
	title, action := "Koreksi absensi disetujui", "APPROVE_ATTENDANCE_CORRECTION"
	if outcome == "rejected" {
		title, action = "Koreksi absensi ditolak", "REJECT_ATTENDANCE_CORRECTION"
	}
	msg := "Pengajuan koreksi absensi tanggal " + c.WorkDate.Format(dateLayout) + ". " + note
	if err := s.notifyUser(tx, c.RequestedBy, title, strings.TrimSpace(msg), c.ID); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, action, "AttendanceCorrection", c.ID, map[string]interface{}{"employee": c.Ext, "date": c.WorkDate.Format(dateLayout), "note": note}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": title, "status": outcome})
}

// applyApproved writes the requested times into the record; it answers the error itself and reports whether to go on.
func (s *Server) applyApproved(w http.ResponseWriter, r *http.Request, tx *sql.Tx, claims *auth.Claims, c correctionRow, loc *time.Location) bool {
	shift, err := s.shiftForCorrection(claims.CompanyID, c.Ext, c.WorkDate)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "Karyawan belum memiliki jadwal shift pada tanggal itu. Atur shift terlebih dahulu.")
		return false
	}
	if err != nil {
		internalError(w, r, err)
		return false
	}
	var out *time.Time
	if c.Out.Valid {
		out = &c.Out.Time
	}
	_, err = writeCorrection(tx, correctionWrite{CompanyID: claims.CompanyID, Ext: c.Ext, Date: c.WorkDate, ClockIn: c.In, ClockOut: out, Shift: shift, Loc: loc,
		Note: c.Reason, ActorID: claims.UserID, Kind: historyKindCorrection, RequestID: c.ID, IP: r.RemoteAddr, Now: s.now()})
	var locked *periodLockedError
	if errors.As(err, &locked) {
		writePeriodLocked(w, locked)
		return false
	}
	if err != nil {
		internalError(w, r, err)
		return false
	}
	return true
}
