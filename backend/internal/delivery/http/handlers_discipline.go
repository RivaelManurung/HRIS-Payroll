package http

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/discipline"
	"sistem-payroll/backend/internal/domain/recruitment"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/pdf"
)

type disciplineView struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Kind         string `json:"kind"`
	Number       string `json:"document_number"`
	Issued       string `json:"issued_date"`
	ValidUntil   string `json:"valid_until"`
	Violation    string `json:"violation"`
	RevokeReason string `json:"revoke_reason"`
	State        string `json:"state"`
	CreatedBy    string `json:"created_by"`
	CreatedAt    string `json:"created_at"`
}

const disciplineSelect = `
	SELECT d.id::text, d.employee_external_id,
	       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = d.company_id
	                 AND es.employee_external_id = d.employee_external_id AND es.period_id IS NULL), d.employee_external_id),
	       d.kind, COALESCE(d.document_number, ''), d.issued_date, d.valid_until, d.violation, COALESCE(d.revoke_reason, ''), d.revoked_at IS NOT NULL,
	       COALESCE((SELECT u.name FROM users u WHERE u.id = d.created_by), '-'), to_char(d.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD')
	FROM disciplinary_cases d`

func scanDiscipline(row interface{ Scan(...interface{}) error }, now time.Time) (disciplineView, error) {
	var v disciplineView
	var issued, until time.Time
	var revoked bool
	if err := row.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.Kind, &v.Number, &issued, &until, &v.Violation, &v.RevokeReason, &revoked, &v.CreatedBy, &v.CreatedAt); err != nil {
		return v, err
	}
	v.Issued, v.ValidUntil = issued.Format(dateLayout), until.Format(dateLayout)
	switch {
	case revoked:
		v.State = "revoked"
	case until.Before(now):
		v.State = "expired"
	default:
		v.State = "active"
	}
	return v, nil
}

func (s *Server) HandleListDiscipline(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	query := disciplineSelect + ` WHERE d.company_id = $1`
	args := []interface{}{claims.CompanyID}
	if ext := r.URL.Query().Get("employee"); ext != "" {
		query += ` AND d.employee_external_id = $2`
		args = append(args, ext)
	}
	page := pageOf(r, 300)
	if !s.setTotal(w, r, page, query, args) {
		return
	}
	paged, pagedArgs := page.withPage(query, `d.issued_date DESC`, args)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat tindakan disiplin")
		return
	}
	defer rows.Close()
	now, filter := today(), r.URL.Query().Get("state")
	items := []disciplineView{}
	for rows.Next() {
		v, err := scanDiscipline(rows, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat tindakan disiplin")
			return
		}
		if filter == "" || filter == "all" || v.State == filter {
			items = append(items, v)
		}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) HandleGetDiscipline(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	v, err := scanDiscipline(s.DB.QueryRow(disciplineSelect+` WHERE d.id = $1::uuid AND d.company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID), today())
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Tindakan disiplin tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) HandleCreateDiscipline(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Kind       string `json:"kind"`
		Number     string `json:"document_number"`
		Issued     string `json:"issued_date"`
		Violation  string `json:"violation"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	issued, err := time.Parse(dateLayout, in.Issued)
	in.Violation = strings.TrimSpace(in.Violation)
	if err != nil || in.Violation == "" || len(in.Violation) > 2000 {
		writeError(w, http.StatusBadRequest, "Tanggal terbit dan uraian pelanggaran wajib diisi")
		return
	}
	if issued.After(today()) {
		writeError(w, http.StatusBadRequest, "Tanggal terbit tidak boleh di masa depan")
		return
	}
	cfg := s.loadSettings(claims.CompanyID)
	months := int(num(cfg, "ir.warning_valid_months"))
	require, _ := cfg["ir.require_escalation"].(bool)

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var ok bool
	if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active FOR UPDATE)`,
		claims.CompanyID, in.EmployeeID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}

	var active []discipline.Kind
	rows, err := tx.Query(`SELECT kind FROM disciplinary_cases WHERE company_id = $1 AND employee_external_id = $2
		AND revoked_at IS NULL AND valid_until >= $3`, claims.CompanyID, in.EmployeeID, issued)
	if err == nil {
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil {
				active = append(active, discipline.Kind(k))
			}
		}
		rows.Close()
	}
	if err := discipline.CheckEscalation(discipline.Kind(in.Kind), active, require); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	until := discipline.ValidUntil(issued, months)
	var id string
	if err := tx.QueryRow(`INSERT INTO disciplinary_cases (id, company_id, employee_external_id, kind, document_number, issued_date, valid_until, violation, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8) RETURNING id::text`,
		claims.CompanyID, in.EmployeeID, in.Kind, strings.TrimSpace(in.Number), issued, until, in.Violation, claims.UserID).Scan(&id); err != nil {
		writeError(w, http.StatusBadRequest, "Jenis tindakan tidak valid")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan tindakan disiplin")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_DISCIPLINE", "Employee", in.EmployeeID, map[string]interface{}{"kind": in.Kind}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Tindakan disiplin dicatat", "id": id})
}

func (s *Server) HandleRevokeDiscipline(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if err := recruitment.ValidReason(in.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.DB.Exec(`UPDATE disciplinary_cases SET revoked_at = CURRENT_TIMESTAMP, revoke_reason = $1
		WHERE id = $2::uuid AND company_id = $3 AND revoked_at IS NULL`, strings.TrimSpace(in.Reason), chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Tindakan tidak ditemukan atau sudah dicabut")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "REVOKE_DISCIPLINE", "DisciplinaryCase", chi.URLParam(r, "id"), nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Tindakan disiplin dicabut"})
}

type bipartiteView struct {
	ID                 string `json:"id"`
	CaseNumber         string `json:"case_number"`
	MeetingDate        string `json:"meeting_date"`
	Agenda             string `json:"agenda"`
	EmployerReps       string `json:"employer_reps"`
	EmployeeReps       string `json:"employee_reps"`
	EmployeeExternalID string `json:"employee_external_id"`
	EmployeeName       string `json:"employee_name"`
	DisputeType        string `json:"dispute_type"`
	Summary            string `json:"summary"`
	AgreementStatus    string `json:"agreement_status"`
	AgreementTerms     string `json:"agreement_terms"`
	CreatedAt          string `json:"created_at"`
}

func (s *Server) HandleListBipartite(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT b.id::text, b.case_number, to_char(b.meeting_date, 'YYYY-MM-DD'), b.agenda,
		       b.employer_reps, b.employee_reps, COALESCE(b.employee_external_id, ''),
		       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = b.company_id AND es.employee_external_id = b.employee_external_id AND es.period_id IS NULL LIMIT 1), b.employee_external_id),
		       b.dispute_type, b.summary, b.agreement_status, COALESCE(b.agreement_terms, ''),
		       to_char(b.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM bipartite_meetings b
		WHERE b.company_id = $1
		ORDER BY b.meeting_date DESC, b.created_at DESC`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat risalah bipartit")
		return
	}
	defer rows.Close()

	items := []bipartiteView{}
	for rows.Next() {
		var v bipartiteView
		if err := rows.Scan(&v.ID, &v.CaseNumber, &v.MeetingDate, &v.Agenda, &v.EmployerReps, &v.EmployeeReps, &v.EmployeeExternalID, &v.EmployeeName, &v.DisputeType, &v.Summary, &v.AgreementStatus, &v.AgreementTerms, &v.CreatedAt); err == nil {
			items = append(items, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func (s *Server) HandleCreateBipartite(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		CaseNumber         string `json:"case_number"`
		MeetingDate        string `json:"meeting_date"`
		Agenda             string `json:"agenda"`
		EmployerReps       string `json:"employer_reps"`
		EmployeeReps       string `json:"employee_reps"`
		EmployeeExternalID string `json:"employee_external_id"`
		DisputeType        string `json:"dispute_type"`
		Summary            string `json:"summary"`
		AgreementStatus    string `json:"agreement_status"`
		AgreementTerms     string `json:"agreement_terms"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.CaseNumber) == "" || strings.TrimSpace(in.Agenda) == "" || strings.TrimSpace(in.MeetingDate) == "" {
		writeError(w, http.StatusBadRequest, "Nomor kasus, tanggal perundingan, dan agenda wajib diisi")
		return
	}

	date, err := time.Parse("2006-01-02", in.MeetingDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Format tanggal tidak valid (harus YYYY-MM-DD)")
		return
	}

	dispute := in.DisputeType
	if dispute == "" {
		dispute = "phk"
	}
	status := in.AgreementStatus
	if status == "" {
		status = "sepakat"
	}

	var newID string
	err = s.DB.QueryRow(`
		INSERT INTO bipartite_meetings (
			company_id, case_number, meeting_date, agenda, employer_reps, employee_reps,
			employee_external_id, dispute_type, summary, agreement_status, agreement_terms, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, NULLIF($11, ''), $12)
		RETURNING id::text`,
		claims.CompanyID, strings.TrimSpace(in.CaseNumber), date, strings.TrimSpace(in.Agenda),
		strings.TrimSpace(in.EmployerReps), strings.TrimSpace(in.EmployeeReps), strings.TrimSpace(in.EmployeeExternalID),
		dispute, strings.TrimSpace(in.Summary), status, strings.TrimSpace(in.AgreementTerms), claims.UserID).Scan(&newID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "CREATE_BIPARTITE_MEETING", "BipartiteMeeting", newID, map[string]interface{}{"case": in.CaseNumber}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]interface{}{"id": newID, "message": "Risalah perundingan bipartit berhasil dicatat"})
}

func (s *Server) HandleBipartiteRisalahPDF(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")

	comp, err := s.loadCompany(claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}

	var (
		caseNum, agenda, employerReps, employeeReps, empID, empName string
		disputeType, summary, agreementStatus, agreementTerms       string
		mDate                                                       time.Time
	)

	err = s.DB.QueryRow(`
		SELECT b.case_number, b.meeting_date, b.agenda, b.employer_reps, b.employee_reps,
		       COALESCE(b.employee_external_id, ''),
		       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = b.company_id AND es.employee_external_id = b.employee_external_id AND es.period_id IS NULL LIMIT 1), b.employee_external_id),
		       b.dispute_type, b.summary, b.agreement_status, COALESCE(b.agreement_terms, '')
		FROM bipartite_meetings b
		WHERE b.id = $1::uuid AND b.company_id = $2`, id, claims.CompanyID).
		Scan(&caseNum, &mDate, &agenda, &employerReps, &employeeReps, &empID, &empName, &disputeType, &summary, &agreementStatus, &agreementTerms)
	if err != nil {
		writeError(w, http.StatusNotFound, "Risalah bipartit tidak ditemukan")
		return
	}

	pdfBytes, err := pdf.GenerateRisalahBipartit(pdf.BipartiteRisalahData{
		CaseNumber:      caseNum,
		MeetingDate:     mDate.Format("02 January 2006"),
		Agenda:          agenda,
		CompanyName:     comp.LegalName,
		CompanyAddress:  comp.Address + ", " + comp.City,
		EmployerReps:    employerReps,
		EmployeeReps:    employeeReps,
		EmployeeID:      empID,
		EmployeeName:    empName,
		DisputeType:     disputeType,
		Summary:         summary,
		AgreementStatus: agreementStatus,
		AgreementTerms:  agreementTerms,
	})
	if err != nil {
		internalError(w, r, err)
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "DOWNLOAD_BIPARTITE_PDF", "BipartiteMeeting", id, nil, r.RemoteAddr)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"Risalah_Bipartit_%s.pdf\"", strings.ReplaceAll(caseNum, "/", "_")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}
