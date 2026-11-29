package http

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/attendance"
)

const minReviewReasonLen = 10

type deviceAdminView struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Status    string    `json:"status"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

// HandleListEmployeeDevices lists the bound and revoked devices of one employee. The digest itself is never returned.
func (s *Server) HandleListEmployeeDevices(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	ext := strings.TrimSpace(r.URL.Query().Get("employee_external_id"))
	if ext == "" {
		writeError(w, http.StatusBadRequest, "Karyawan wajib dipilih")
		return
	}
	rows, err := s.DB.Query(`SELECT id::text, label, status, first_seen, last_seen FROM employee_devices
		WHERE company_id = $1 AND employee_external_id = $2 ORDER BY last_seen DESC`, claims.CompanyID, ext)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []deviceAdminView{}
	for rows.Next() {
		var d deviceAdminView
		if err := rows.Scan(&d.ID, &d.Label, &d.Status, &d.FirstSeen, &d.LastSeen); err != nil {
			internalError(w, r, err)
			return
		}
		items = append(items, d)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

// HandleSetDeviceStatus revokes a device or allows it again.
func (s *Server) HandleSetDeviceStatus(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	revoke := strings.HasSuffix(r.URL.Path, "/revoke")
	status, action, msg := "bound", "ALLOW_DEVICE", "Perangkat diizinkan kembali"
	if revoke {
		status, action, msg = "revoked", "REVOKE_DEVICE", "Perangkat dicabut"
	}
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var ext string
	err = tx.QueryRow(`UPDATE employee_devices SET status = $3 WHERE id = $1::uuid AND company_id = $2 RETURNING employee_external_id`, id, claims.CompanyID, status).Scan(&ext)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "Perangkat tidak ditemukan")
			return
		}
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, action, "EmployeeDevice", id, map[string]interface{}{"employee_external_id": ext}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

type anomalyEvent struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind"`
	ServerTime     string   `json:"server_time"`
	GeofenceStatus string   `json:"geofence_status"`
	DistanceM      *int     `json:"distance_m"`
	DeviceStatus   string   `json:"device_status"`
	HasSelfie      bool     `json:"has_selfie"`
	Flags          []string `json:"flags"`
}

type anomalyView struct {
	RecordID     string         `json:"record_id"`
	Employee     string         `json:"employee_external_id"`
	Name         string         `json:"name"`
	WorkDate     string         `json:"work_date"`
	ClockIn      string         `json:"clock_in"`
	ClockOut     string         `json:"clock_out"`
	ReviewStatus string         `json:"review_status"`
	Flags        []string       `json:"flags"`
	Severity     string         `json:"severity"`
	ReviewReason string         `json:"review_reason,omitempty"`
	Events       []anomalyEvent `json:"events"`
}

// HandleListAttendanceAnomalies pages through records the evidence checks marked for review, with a compact summary of
// the evidence behind each. Selfies are not inlined; they are fetched one by one, which is audited.
func (s *Server) HandleListAttendanceAnomalies(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	q := r.URL.Query()
	status := q.Get("status")
	if status == "" {
		status = "needs_review"
	}
	if status != "needs_review" && status != "reviewed" && status != "all" {
		writeError(w, http.StatusBadRequest, "Status tidak dikenal")
		return
	}
	where, args := `a.company_id = $1 AND a.review_status <> 'ok'`, []interface{}{claims.CompanyID}
	if status != "all" {
		args = append(args, status)
		where += ` AND a.review_status = $2`
	}
	for _, f := range []struct{ param, op string }{{"from", ">="}, {"to", "<="}} {
		if v := q.Get(f.param); v != "" {
			d, err := time.Parse(dateLayout, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "Tanggal tidak valid (gunakan format TTTT-BB-HH)")
				return
			}
			args = append(args, d)
			where += ` AND a.work_date ` + f.op + ` $` + strconv.Itoa(len(args))
		}
	}
	base := `SELECT a.id::text, a.employee_external_id, COALESCE(e.name, a.employee_external_id), a.work_date, a.clock_in, a.clock_out, a.review_status, a.flags, COALESCE(a.review_reason, '')
		FROM attendance_records a
		LEFT JOIN employee_snapshots e ON e.company_id = a.company_id AND e.employee_external_id = a.employee_external_id AND e.period_id IS NULL
		WHERE ` + where
	page := pageOf(r, 25)
	if !s.setTotal(w, r, page, base, args) {
		return
	}
	query, pargs := page.withPage(base, "a.work_date DESC, a.id", args)
	rows, err := s.DB.Query(query, pargs...)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	loc := s.companyZone(claims.CompanyID)
	items := []anomalyView{}
	ids := []string{}
	for rows.Next() {
		var v anomalyView
		var d time.Time
		var in, out *time.Time
		var flags pq.StringArray
		if err := rows.Scan(&v.RecordID, &v.Employee, &v.Name, &d, &in, &out, &v.ReviewStatus, &flags, &v.ReviewReason); err != nil {
			internalError(w, r, err)
			return
		}
		v.WorkDate, v.Flags, v.Severity, v.Events = d.Format(dateLayout), flags, attendance.SeverityOf(flags), []anomalyEvent{}
		if in != nil {
			v.ClockIn = in.In(loc).Format("15:04")
		}
		if out != nil {
			v.ClockOut = out.In(loc).Format("15:04")
		}
		items = append(items, v)
		ids = append(ids, v.RecordID)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.attachAnomalyEvents(items, ids, claims.CompanyID, loc); err != nil {
		internalError(w, r, err)
		return
	}
	total, _ := strconv.Atoi(w.Header().Get("X-Total-Count"))
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total, "page": page.Offset/page.Limit + 1, "limit": page.Limit})
}

func (s *Server) attachAnomalyEvents(items []anomalyView, ids []string, companyID string, loc *time.Location) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.DB.Query(`SELECT record_id::text, id::text, kind, server_time, geofence_status, distance_m, device_status, selfie_ref IS NOT NULL, flags
		FROM attendance_events WHERE company_id = $1 AND record_id = ANY($2::uuid[]) ORDER BY server_time`, companyID, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[string]int{}
	for i, it := range items {
		index[it.RecordID] = i
	}
	for rows.Next() {
		var rec string
		var ev anomalyEvent
		var at time.Time
		var flags pq.StringArray
		if err := rows.Scan(&rec, &ev.ID, &ev.Kind, &at, &ev.GeofenceStatus, &ev.DistanceM, &ev.DeviceStatus, &ev.HasSelfie, &flags); err != nil {
			return err
		}
		ev.ServerTime, ev.Flags = at.In(loc).Format(time.RFC3339), flags
		items[index[rec]].Events = append(items[index[rec]].Events, ev)
	}
	return rows.Err()
}

// HandleReviewAttendanceAnomaly marks a flagged record as reviewed. Nobody reviews their own attendance.
func (s *Server) HandleReviewAttendanceAnomaly(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	recordID := chi.URLParam(r, "record_id")
	if !isUUID(recordID) {
		writeError(w, http.StatusNotFound, "Absensi tidak ditemukan")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len([]rune(in.Reason)) < minReviewReasonLen {
		writeError(w, http.StatusBadRequest, "Alasan tinjauan wajib diisi (minimal 10 karakter)")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var ext, status string
	var flags pq.StringArray
	err = tx.QueryRow(`SELECT employee_external_id, review_status, flags FROM attendance_records WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, recordID, claims.CompanyID).Scan(&ext, &status, &flags)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "Absensi tidak ditemukan")
			return
		}
		internalError(w, r, err)
		return
	}
	if claims.EmployeeExternalID != "" && claims.EmployeeExternalID == ext {
		writeError(w, http.StatusForbidden, "Anda tidak dapat meninjau absensi Anda sendiri")
		return
	}
	if status != "needs_review" {
		writeError(w, http.StatusConflict, "Absensi ini tidak sedang menunggu tinjauan")
		return
	}
	if _, err := tx.Exec(`UPDATE attendance_records SET review_status = 'reviewed', reviewed_by = $2::uuid, reviewed_at = $3, review_reason = $4, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`,
		recordID, claims.UserID, s.now(), in.Reason); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "REVIEW_ATTENDANCE_ANOMALY", "Attendance", recordID,
		map[string]interface{}{"employee_external_id": ext, "flags": []string(flags), "reason": in.Reason}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Absensi ditandai sudah ditinjau"})
}
