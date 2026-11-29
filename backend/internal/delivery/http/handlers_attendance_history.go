package http

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func (s *Server) writeRecordHistory(w http.ResponseWriter, r *http.Request, companyID, recordID string) {
	rows, err := s.DB.Query(`SELECT h.id::text, h.change_kind, COALESCE(h.request_id::text, ''), h.before, h.after, COALESCE(u.name, ''), h.changed_at
		FROM attendance_record_history h LEFT JOIN users u ON u.id = h.changed_by
		WHERE h.record_id = $1::uuid AND h.company_id = $2 ORDER BY h.changed_at, h.id`, recordID, companyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	loc := s.companyZone(companyID)
	out := []map[string]interface{}{}
	for rows.Next() {
		var id, kind, request, by string
		var before, after []byte
		var at time.Time
		if err := rows.Scan(&id, &kind, &request, &before, &after, &by, &at); err != nil {
			internalError(w, r, err)
			return
		}
		out = append(out, map[string]interface{}{"id": id, "change_kind": kind, "request_id": request, "before": snapshotView(before, loc),
			"after": snapshotView(after, loc), "changed_by_name": by, "changed_at": at})
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleAdminRecordHistory shows a row's change trail to attendance viewers and to the employee's direct supervisor.
func (s *Server) HandleAdminRecordHistory(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	var ext string
	err := s.DB.QueryRow(`SELECT employee_external_id FROM attendance_records WHERE id = $1::uuid AND company_id = $2`, id, claims.CompanyID).Scan(&ext)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Data absensi tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	p := principalFrom(r.Context())
	if !p.Has(rbac.AttendanceView) && !p.Has(rbac.AttendanceManage) {
		ok, err := isSupervisorOf(s.DB, claims.CompanyID, claims.EmployeeExternalID, ext)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !ok {
			writeError(w, http.StatusForbidden, "Forbidden: Anda tidak memiliki hak akses untuk tindakan ini")
			return
		}
	}
	s.writeRecordHistory(w, r, claims.CompanyID, id)
}

// HandlePortalRecordHistory shows the trail of one of the employee's own rows.
func (s *Server) HandlePortalRecordHistory(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	var found bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM attendance_records WHERE id = $1::uuid AND company_id = $2 AND employee_external_id = $3)`,
		id, claims.CompanyID, claims.EmployeeExternalID), &found); err != nil {
		internalError(w, r, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Data absensi tidak ditemukan")
		return
	}
	s.writeRecordHistory(w, r, claims.CompanyID, id)
}
