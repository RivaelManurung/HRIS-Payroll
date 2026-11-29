package http

import (
	"database/sql"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/approval"
	"sistem-payroll/backend/internal/domain/candidate"
)

// HandleUploadLeaveAttachment stores a supporting file (for example a doctor's note) before the leave request is submitted.
func (s *Server) HandleUploadLeaveAttachment(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	if c.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	var in struct {
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		Data        string `json:"data_base64"`
	}
	if !decodeBodyLimit(w, r, &in, 8<<20) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Isi berkas tidak valid")
		return
	}
	if err := candidate.ValidateDocument("other", in.ContentType, in.Filename, data); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var id string
	if err := s.DB.QueryRow(`INSERT INTO leave_attachments (company_id, employee_external_id, filename, content_type, size_bytes, data) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
		c.CompanyID, c.EmployeeExternalID, strings.TrimSpace(in.Filename), in.ContentType, len(data), data).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan lampiran")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "message": "Lampiran diunggah"})
}

// HandleLeaveAttachment serves the attachment to the request's owner or to anyone who may decide it; every download is audited.
func (s *Server) HandleLeaveAttachment(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	items, _, err := s.scopedRequests(r, approval.KindLeave, id)
	if err != nil || len(items) == 0 {
		writeError(w, http.StatusNotFound, "Pengajuan tidak ditemukan")
		return
	}
	var name, typ string
	var data []byte
	err = s.DB.QueryRow(`SELECT a.filename, a.content_type, a.data FROM leave_requests lr JOIN leave_attachments a ON a.id = lr.attachment_id WHERE lr.id = $1::uuid AND lr.company_id = $2`, id, c.CompanyID).Scan(&name, &typ, &data)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Pengajuan ini tidak memiliki lampiran")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat lampiran")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "DOWNLOAD_LEAVE_ATTACHMENT", "LeaveRequest", id, map[string]interface{}{"file": name}, r.RemoteAddr)
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(name)+`"`)
	_, _ = w.Write(data)
}
