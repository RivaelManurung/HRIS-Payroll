package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/domain/recruitment"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func claimsOf(r *http.Request) *auth.Claims {
	c, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	return c
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	return decodeBodyLimit(w, r, dst, 1<<20)
}

func decodeBodyLimit(w http.ResponseWriter, r *http.Request, dst interface{}, limit int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(dst); err != nil {
		if isBodyTooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "Data terlalu besar")
			return false
		}
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return false
	}
	return true
}

// listRows runs a query and returns each row as a map keyed by the given names (all columns scanned as text/null).
func (s *Server) listRows(query string, keys []string, args ...interface{}) ([]map[string]interface{}, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	for rows.Next() {
		vals := make([]*string, len(keys))
		ptrs := make([]interface{}, len(keys))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]interface{}{}
		for i, k := range keys {
			if vals[i] == nil {
				m[k] = ""
			} else {
				m[k] = *vals[i]
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Server) respondList(w http.ResponseWriter, query string, keys []string, args ...interface{}) {
	items, err := s.listRows(query, keys, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat data")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// ---- Requisitions ----

func (s *Server) HandleListRequisitions(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT q.id::text, q.title, COALESCE(d.name, ''), COALESCE(q.department_id::text, ''), q.headcount::text, q.monthly_budget::text, q.status, COALESCE(q.reason, ''), COALESCE(q.decision_note, ''),
		       (SELECT COUNT(*) FROM applications a JOIN job_postings p ON p.id = a.posting_id WHERE p.requisition_id = q.id AND a.stage = 'hired')::text,
		       COALESCE((SELECT u.name FROM users u WHERE u.id = q.created_by), '-'), to_char(q.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD'),
		       CASE WHEN NOT EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'requisition' AND ra.record_id = q.id) THEN 'none'
		            WHEN EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'requisition' AND ra.record_id = q.id AND ra.status = 'rejected') THEN 'rejected'
		            WHEN EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'requisition' AND ra.record_id = q.id AND ra.status = 'pending') THEN 'pending' ELSE 'approved' END,
		       COALESCE((SELECT ra.label FROM recruitment_approvals ra WHERE ra.kind = 'requisition' AND ra.record_id = q.id AND ra.status = 'pending' ORDER BY ra.position LIMIT 1), ''),
		       (EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'requisition' AND ra.record_id = q.id AND ra.status = 'pending'
		                  AND ra.position = (SELECT MIN(position) FROM recruitment_approvals x WHERE x.kind = 'requisition' AND x.record_id = q.id AND x.status = 'pending')
		                  AND ((ra.approver_type = 'user' AND ra.user_id::text = $2) OR (ra.approver_type = 'role' AND ra.role_id::text = $3))) AND q.created_by::text IS DISTINCT FROM $2)::text
		FROM requisitions q LEFT JOIN departments d ON d.id = q.department_id
		WHERE q.company_id = $1 AND ($4 = '' OR q.department_id::text = $4) ORDER BY q.created_at DESC LIMIT 200`,
		[]string{"id", "title", "department", "department_id", "headcount", "monthly_budget", "status", "reason", "decision_note", "hired", "created_by", "created_at", "approval_state", "approval_label", "can_decide"}, claimsOf(r).CompanyID, principalFrom(r.Context()).UserID, principalFrom(r.Context()).RoleID, r.URL.Query().Get("department_id"))
}

func (s *Server) HandleCreateRequisition(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Title        string  `json:"title"`
		DepartmentID *string `json:"department_id"`
		Headcount    int     `json:"headcount"`
		Budget       int64   `json:"monthly_budget"`
		Reason       string  `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 150 || in.Headcount < 1 || in.Headcount > 500 || in.Budget < 0 || in.Budget > 999_999_999_999 {
		writeError(w, http.StatusBadRequest, "Judul, jumlah (1-500), dan anggaran bulanan wajib valid")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRow(`INSERT INTO requisitions (company_id, title, department_id, headcount, monthly_budget, reason, created_by)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, NULLIF($6, ''), $7) RETURNING id::text`,
		c.CompanyID, in.Title, str(in.DepartmentID), in.Headcount, in.Budget, strings.TrimSpace(in.Reason), c.UserID).Scan(&id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Departemen tidak valid")
		return
	}
	if _, err := startApproval(tx, c.CompanyID, "requisition", id, str(in.DepartmentID), int64(in.Headcount)*in.Budget); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai alur persetujuan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan requisition")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_REQUISITION", "Requisition", id, map[string]interface{}{"title": in.Title}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Requisition dibuat", "id": id})
}

// HandleMoveRequisition handles approve, reject and close. Approving and rejecting need the approve permission.
func (s *Server) HandleMoveRequisition(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	pr := principalFrom(r.Context())
	if in.Status == "approved" || in.Status == "rejected" {
		var governed bool
		if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM recruitment_approvals WHERE kind = 'requisition' AND record_id = $1::uuid)`, chi.URLParam(r, "id")), &governed); err != nil {
			internalError(w, r, err)
			return
		}
		if governed {
			writeError(w, http.StatusConflict, "Requisition ini mengikuti alur persetujuan. Gunakan keputusan pada tahap persetujuan.")
			return
		}
	}
	needed := rbac.RecruitmentManage
	if in.Status == "approved" || in.Status == "rejected" {
		needed = rbac.RecruitmentApprove
	}
	if !pr.Has(needed) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak mengubah status requisition")
		return
	}
	if in.Status == "rejected" || in.Status == "closed" {
		if err := recruitment.ValidReason(in.Note); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow(`SELECT status FROM requisitions WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, chi.URLParam(r, "id"), c.CompanyID).Scan(&current); err != nil {
		writeError(w, http.StatusNotFound, "Requisition tidak ditemukan")
		return
	}
	if !recruitment.RequisitionCanMove(current, in.Status) {
		writeError(w, http.StatusConflict, "Status tidak dapat diubah dari "+current+" ke "+in.Status)
		return
	}
	if _, err := tx.Exec(`UPDATE requisitions SET status = $1, decided_by = $2, decision_note = NULLIF($3, '') WHERE id = $4::uuid`,
		in.Status, c.UserID, strings.TrimSpace(in.Note), chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan status")
		return
	}
	if in.Status == "closed" {
		if _, err := tx.Exec(`UPDATE job_postings SET status = 'closed' WHERE requisition_id = $1::uuid`, chi.URLParam(r, "id")); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan status")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "MOVE_REQUISITION", "Requisition", chi.URLParam(r, "id"), map[string]interface{}{"to": in.Status}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Status requisition diperbarui"})
}

// ---- Postings ----

func (s *Server) HandleListPostings(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT p.id::text, p.title, COALESCE(p.channel, ''), p.status, q.title, p.description, COALESCE(q.department_id::text, ''), COALESCE((SELECT d.name FROM departments d WHERE d.id = q.department_id), ''),
		       (SELECT COUNT(*) FROM applications a WHERE a.posting_id = p.id)::text
		FROM job_postings p JOIN requisitions q ON q.id = p.requisition_id
		WHERE p.company_id = $1 AND ($2 = '' OR q.department_id::text = $2) ORDER BY p.created_at DESC LIMIT 200`,
		[]string{"id", "title", "channel", "status", "requisition", "description", "department_id", "department", "applicants"}, claimsOf(r).CompanyID, r.URL.Query().Get("department_id"))
}

func (s *Server) HandleCreatePosting(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		RequisitionID string `json:"requisition_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		Channel       string `json:"channel"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if in.Title == "" || in.Description == "" || len(in.Title) > 150 {
		writeError(w, http.StatusBadRequest, "Judul dan deskripsi lowongan wajib diisi")
		return
	}
	var status string
	if err := s.DB.QueryRow(`SELECT status FROM requisitions WHERE id = $1::uuid AND company_id = $2`, in.RequisitionID, c.CompanyID).Scan(&status); err != nil {
		writeError(w, http.StatusBadRequest, "Requisition tidak ditemukan")
		return
	}
	if status != "approved" {
		writeError(w, http.StatusConflict, "Lowongan hanya dapat dibuat dari requisition yang sudah disetujui")
		return
	}
	var id string
	if err := s.DB.QueryRow(`INSERT INTO job_postings (company_id, requisition_id, title, description, channel) VALUES ($1, $2::uuid, $3, $4, NULLIF($5, '')) RETURNING id::text`,
		c.CompanyID, in.RequisitionID, in.Title, in.Description, strings.TrimSpace(in.Channel)).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat lowongan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_POSTING", "JobPosting", id, nil, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Lowongan dipublikasikan", "id": id})
}

func (s *Server) HandleClosePosting(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Note string `json:"note"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := recruitment.ValidReason(in.Note); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.DB.Exec(`UPDATE job_postings SET status = 'closed' WHERE id = $1::uuid AND company_id = $2 AND status = 'open'`, chi.URLParam(r, "id"), c.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Lowongan tidak ditemukan atau sudah ditutup")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CLOSE_POSTING", "JobPosting", chi.URLParam(r, "id"), map[string]interface{}{"reason": strings.TrimSpace(in.Note)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Lowongan ditutup"})
}

// ---- Candidates ----

// ---- Applications (pipeline) ----

func (s *Server) HandleListApplications(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT a.id::text, c.name, c.email, p.title, a.stage, COALESCE(a.reject_reason, ''), a.candidate_id::text, a.posting_id::text,
		       COALESCE(q.department_id::text, ''), COALESCE((SELECT d.name FROM departments d WHERE d.id = q.department_id), ''), ps.name, ps.kind
		FROM applications a JOIN pipeline_stages ps ON ps.company_id = a.company_id AND ps.key = a.stage JOIN candidates c ON c.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id
		WHERE a.company_id = $1 AND ($2 = '' OR q.department_id::text = $2) ORDER BY a.created_at DESC LIMIT 500`,
		[]string{"id", "candidate", "email", "posting", "stage", "reject_reason", "candidate_id", "posting_id", "department_id", "department", "stage_name", "stage_kind"}, claimsOf(r).CompanyID, r.URL.Query().Get("department_id"))
}

func (s *Server) HandleCreateApplication(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		PostingID   string `json:"posting_id"`
		CandidateID string `json:"candidate_id"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	var open bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM job_postings WHERE id = $1::uuid AND company_id = $2 AND status = 'open')
		AND EXISTS (SELECT 1 FROM candidates WHERE id = $3::uuid AND company_id = $2)`, in.PostingID, c.CompanyID, in.CandidateID), &open); err != nil {
		internalError(w, r, err)
		return
	}
	if !open {
		writeError(w, http.StatusBadRequest, "Lowongan terbuka atau kandidat tidak ditemukan")
		return
	}
	var id string
	err := s.DB.QueryRow(`INSERT INTO applications (company_id, posting_id, candidate_id) VALUES ($1, $2::uuid, $3::uuid) RETURNING id::text`, c.CompanyID, in.PostingID, in.CandidateID).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Kandidat sudah melamar lowongan ini")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan lamaran")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Lamaran ditambahkan", "id": id})
}

// ---- Interviews ----

func (s *Server) HandleCreateInterview(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		ApplicationID     string `json:"application_id"`
		ScheduledAt       string `json:"scheduled_at"`
		Interviewer       string `json:"interviewer"`
		InterviewerUserID string `json:"interviewer_user_id"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.InterviewerUserID != "" {
		if err := s.DB.QueryRow(`SELECT name FROM users WHERE id = $1::uuid AND company_id = $2 AND is_active`, in.InterviewerUserID, c.CompanyID).Scan(&in.Interviewer); err != nil {
			writeError(w, http.StatusBadRequest, "Pewawancara tidak ditemukan atau tidak aktif")
			return
		}
	}
	at, err := time.ParseInLocation("2006-01-02 15:04", in.ScheduledAt, jakarta())
	in.Interviewer = strings.TrimSpace(in.Interviewer)
	if err != nil || in.Interviewer == "" || len(in.Interviewer) > 255 {
		writeError(w, http.StatusBadRequest, "Jadwal (YYYY-MM-DD HH:MM) dan pewawancara wajib diisi")
		return
	}
	var stage string
	if err := s.DB.QueryRow(`SELECT stage FROM applications WHERE id = $1::uuid AND company_id = $2`, in.ApplicationID, c.CompanyID).Scan(&stage); err != nil {
		writeError(w, http.StatusBadRequest, "Lamaran tidak ditemukan")
		return
	}
	kind, err := s.stageKind(c.CompanyID, stage)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !recruitment.AllowsInterviews(kind) {
		writeError(w, http.StatusConflict, "Interview hanya dapat dijadwalkan untuk kandidat pada tahap screening atau interview")
		return
	}
	var id string
	if err := s.DB.QueryRow(`INSERT INTO interviews (company_id, application_id, scheduled_at, interviewer, interviewer_user_id) VALUES ($1, $2::uuid, $3, $4, NULLIF($5, '')::uuid) RETURNING id::text`,
		c.CompanyID, in.ApplicationID, at, in.Interviewer, in.InterviewerUserID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menjadwalkan interview")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Interview dijadwalkan", "id": id})
}

// ---- Offers ----

func (s *Server) HandleListOffers(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT o.id::text, c.name, c.email, p.title, o.monthly_salary::text, o.start_date::text, o.status, o.application_id::text, COALESCE(o.letter_number, ''), COALESCE((SELECT u.name FROM users u WHERE u.id = o.created_by), '-'), to_char(o.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD'),
		       CASE WHEN NOT EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'offer' AND ra.record_id = o.id) THEN 'none'
		            WHEN EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'offer' AND ra.record_id = o.id AND ra.status = 'rejected') THEN 'rejected'
		            WHEN EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'offer' AND ra.record_id = o.id AND ra.status = 'pending') THEN 'pending' ELSE 'approved' END,
		       COALESCE((SELECT ra.label FROM recruitment_approvals ra WHERE ra.kind = 'offer' AND ra.record_id = o.id AND ra.status = 'pending' ORDER BY ra.position LIMIT 1), ''),
		       (EXISTS (SELECT 1 FROM recruitment_approvals ra WHERE ra.kind = 'offer' AND ra.record_id = o.id AND ra.status = 'pending'
		                  AND ra.position = (SELECT MIN(position) FROM recruitment_approvals x WHERE x.kind = 'offer' AND x.record_id = o.id AND x.status = 'pending')
		                  AND ((ra.approver_type = 'user' AND ra.user_id::text = $2) OR (ra.approver_type = 'role' AND ra.role_id::text = $3))) AND o.created_by::text IS DISTINCT FROM $2)::text
		FROM offers o JOIN applications a ON a.id = o.application_id JOIN candidates c ON c.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id
		WHERE o.company_id = $1 ORDER BY o.created_at DESC LIMIT 300`,
		[]string{"id", "candidate", "email", "posting", "monthly_salary", "start_date", "status", "application_id", "letter_number", "created_by", "created_at", "approval_state", "approval_label", "can_decide"}, claimsOf(r).CompanyID, principalFrom(r.Context()).UserID, principalFrom(r.Context()).RoleID)
}

func (s *Server) HandleCreateOffer(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		ApplicationID string `json:"application_id"`
		Salary        int64  `json:"monthly_salary"`
		StartDate     string `json:"start_date"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	start, err := time.Parse(dateLayout, in.StartDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal mulai tidak valid")
		return
	}
	if err := recruitment.ValidateOffer(in.Salary, start, today()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var stage string
	if err := s.DB.QueryRow(`SELECT stage FROM applications WHERE id = $1::uuid AND company_id = $2`, in.ApplicationID, c.CompanyID).Scan(&stage); err != nil {
		writeError(w, http.StatusBadRequest, "Lamaran tidak ditemukan")
		return
	}
	kind, err := s.stageKind(c.CompanyID, stage)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !recruitment.AllowsOffers(kind) {
		writeError(w, http.StatusConflict, "Penawaran hanya dapat dibuat untuk kandidat pada tahap offering")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	// Serialise numbering per company; the unique index on (company_id, letter_number) is the backstop.
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1 || 'offer-letter'))`, c.CompanyID); err != nil {
		internalError(w, r, err)
		return
	}
	var id string
	err = tx.QueryRow(`INSERT INTO offers (company_id, application_id, monthly_salary, start_date, created_by, letter_number)
		VALUES ($1, $2::uuid, $3, $4, $5, 'OFR/' || to_char(CURRENT_DATE, 'YYYY') || '/' || lpad((SELECT COUNT(*) + 1 FROM offers WHERE company_id = $1 AND to_char(created_at, 'YYYY') = to_char(CURRENT_DATE, 'YYYY'))::text, 4, '0'))
		RETURNING id::text`, c.CompanyID, in.ApplicationID, in.Salary, start, c.UserID).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Kandidat ini sudah memiliki penawaran yang berjalan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat penawaran")
		return
	}
	var deptID string
	if err := scanOptional(tx.QueryRow(`SELECT COALESCE(q.department_id::text, '') FROM applications a JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id WHERE a.id = $1::uuid`, in.ApplicationID), &deptID); err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := startApproval(tx, c.CompanyID, "offer", id, deptID, in.Salary); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai alur persetujuan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat penawaran")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_OFFER", "Offer", id, map[string]interface{}{"salary": in.Salary}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Penawaran dibuat", "id": id})
}

// HandleMoveOffer: sending needs the approve permission, because it commits the company to a salary.
func (s *Server) HandleMoveOffer(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Status   string `json:"status"`
		Category string `json:"category"`
		Note     string `json:"note"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Status != "sent" {
		if err := recruitment.ValidateResponse(in.Status, in.Category, in.Note); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	steps, _ := s.loadApprovalSteps(s.DB, c.CompanyID, "offer", chi.URLParam(r, "id"))
	needed := rbac.RecruitmentManage
	if in.Status == "sent" && len(steps) == 0 {
		needed = rbac.RecruitmentApprove
	}
	if !principalFrom(r.Context()).Has(needed) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak mengubah status penawaran")
		return
	}
	if in.Status == "sent" && len(steps) > 0 && !recruitment.AllApproved(plainSteps(steps)) {
		writeError(w, http.StatusConflict, "Penawaran belum disetujui seluruh tahap persetujuan")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow(`SELECT status FROM offers WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, chi.URLParam(r, "id"), c.CompanyID).Scan(&current); err != nil {
		writeError(w, http.StatusNotFound, "Penawaran tidak ditemukan")
		return
	}
	if !recruitment.OfferCanMove(current, in.Status) {
		writeError(w, http.StatusConflict, "Status penawaran tidak dapat diubah dari "+current+" ke "+in.Status)
		return
	}
	if _, err := tx.Exec(`UPDATE offers SET status = $1::varchar, response_category = NULLIF($3::varchar, ''), response_note = NULLIF($4::text, ''),
		responded_by = CASE WHEN $1::varchar = 'sent' THEN responded_by ELSE $5::uuid END, responded_at = CASE WHEN $1::varchar = 'sent' THEN responded_at ELSE CURRENT_TIMESTAMP END
		WHERE id = $2::uuid`, in.Status, chi.URLParam(r, "id"), in.Category, in.Note, c.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan status")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan status")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "MOVE_OFFER", "Offer", chi.URLParam(r, "id"), map[string]interface{}{"to": in.Status, "category": in.Category, "note": in.Note}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Status penawaran diperbarui"})
}

// ---- Manpower plan ----

func (s *Server) HandleListManpower(w http.ResponseWriter, r *http.Request) {
	year := today().Year()
	if y := r.URL.Query().Get("year"); y != "" {
		if n, err := time.Parse("2006", y); err == nil {
			year = n.Year()
		}
	}
	s.respondList(w, `
		SELECT d.id::text, d.name, COALESCE(m.planned_headcount::text, ''),
		       (SELECT COUNT(*) FROM employee_snapshots e WHERE e.company_id = d.company_id AND e.period_id IS NULL AND e.is_active AND e.department_id = d.id)::text,
		       COALESCE((SELECT SUM(q.headcount) FROM requisitions q WHERE q.company_id = d.company_id AND q.department_id = d.id AND q.status = 'approved'), 0)::text
		FROM departments d LEFT JOIN manpower_plans m ON m.department_id = d.id AND m.year = $2
		WHERE d.company_id = $1 AND d.is_active ORDER BY d.name`,
		[]string{"department_id", "department", "planned", "actual", "open_requisitions"}, claimsOf(r).CompanyID, year)
}

func (s *Server) HandleSaveManpower(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Year         int    `json:"year"`
		DepartmentID string `json:"department_id"`
		Planned      int    `json:"planned_headcount"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Year < 2000 || in.Year > 2100 || in.Planned < 0 || in.Planned > 100000 {
		writeError(w, http.StatusBadRequest, "Tahun dan jumlah rencana tidak valid")
		return
	}
	var ok bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM departments WHERE id = $1::uuid AND company_id = $2)`, in.DepartmentID, c.CompanyID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Departemen tidak ditemukan")
		return
	}
	if _, err := s.DB.Exec(`INSERT INTO manpower_plans (company_id, year, department_id, planned_headcount) VALUES ($1, $2, $3::uuid, $4)
		ON CONFLICT (company_id, year, department_id) DO UPDATE SET planned_headcount = EXCLUDED.planned_headcount`, c.CompanyID, in.Year, in.DepartmentID, in.Planned); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan rencana")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_MANPOWER", "Department", in.DepartmentID, map[string]interface{}{"year": in.Year, "planned": in.Planned}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Rencana disimpan"})
}

// requireReason reads the written reason that every hard-to-undo action carries; it answers 400 itself when the reason is missing or out of range.
func requireReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	if err := recruitment.ValidReason(body.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return strings.TrimSpace(body.Reason), true
}
