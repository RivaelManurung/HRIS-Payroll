package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/domain/recruitment"
)

func (s *Server) HandleListInterviews(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT i.id::text, c.name, p.title, to_char(i.scheduled_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), i.interviewer,
		       COALESCE(i.score::text, ''), COALESCE(i.recommendation, ''), i.application_id::text,
		       COALESCE(q.department_id::text, ''), COALESCE((SELECT d.name FROM departments d WHERE d.id = q.department_id), ''), COALESCE(i.interviewer_user_id::text, '')
		FROM interviews i JOIN applications a ON a.id = i.application_id JOIN candidates c ON c.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id
		WHERE i.company_id = $1 AND ($2 = '' OR q.department_id::text = $2) ORDER BY i.scheduled_at DESC LIMIT 300`,
		[]string{"id", "candidate", "posting", "scheduled_at", "interviewer", "score", "recommendation", "application_id", "department_id", "department", "interviewer_user_id"}, claimsOf(r).CompanyID, r.URL.Query().Get("department_id"))
}

// HandleGetInterview returns the interview with the tenant's current criteria and any saved ratings.
func (s *Server) HandleGetInterview(w http.ResponseWriter, r *http.Request) { s.getInterview(w, r, "") }

// getInterview serves the scorecard; a non-empty assignee limits it to interviews assigned to that user.
func (s *Server) getInterview(w http.ResponseWriter, r *http.Request, assignee string) {
	c := claimsOf(r)
	var out struct {
		ID, Candidate, Posting, Scheduled, Interviewer, Score, Recommendation, Feedback string
		Scores                                                                          []byte
	}
	err := s.DB.QueryRow(`
		SELECT i.id::text, ca.name, p.title, to_char(i.scheduled_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), i.interviewer,
		       COALESCE(i.score::text, ''), COALESCE(i.recommendation, ''), COALESCE(i.feedback, ''), COALESCE(i.scores, '{}'::jsonb)
		FROM interviews i JOIN applications a ON a.id = i.application_id JOIN candidates ca ON ca.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id
		WHERE i.id = $1::uuid AND i.company_id = $2 AND ($3 = '' OR i.interviewer_user_id::text = $3)`, chi.URLParam(r, "id"), c.CompanyID, assignee).
		Scan(&out.ID, &out.Candidate, &out.Posting, &out.Scheduled, &out.Interviewer, &out.Score, &out.Recommendation, &out.Feedback, &out.Scores)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Interview tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	scores := map[string]int{}
	_ = json.Unmarshal(out.Scores, &scores)
	// Active criteria, plus any inactive one that already carries a rating so old results stay readable.
	rows, err := s.DB.Query(`SELECT id::text, name, is_active FROM interview_criteria WHERE company_id = $1 ORDER BY position, name`, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kriteria")
		return
	}
	defer rows.Close()
	criteria := []map[string]interface{}{}
	for rows.Next() {
		var id, name string
		var active bool
		if rows.Scan(&id, &name, &active) != nil {
			continue
		}
		if _, rated := scores[id]; active || rated {
			criteria = append(criteria, map[string]interface{}{"id": id, "name": name, "score": scores[id], "is_active": active})
		}
	}
	resp := map[string]interface{}{
		"id": out.ID, "candidate": out.Candidate, "posting": out.Posting, "scheduled_at": out.Scheduled, "interviewer": out.Interviewer,
		"score": out.Score, "recommendation": out.Recommendation, "feedback": out.Feedback, "criteria": criteria,
	}
	if assignee != "" && out.Score != "" && peerVisible(s.loadSettings(c.CompanyID)) {
		resp["peers"] = s.peerScores(c.CompanyID, out.ID)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) HandleScoreInterview(w http.ResponseWriter, r *http.Request) {
	s.scoreInterview(w, r, "")
}

func (s *Server) scoreInterview(w http.ResponseWriter, r *http.Request, assignee string) {
	c := claimsOf(r)
	var in struct {
		Scores         map[string]int `json:"scores"`
		Recommendation string         `json:"recommendation"`
		Feedback       string         `json:"feedback"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if !recruitment.ValidRecommendation(in.Recommendation) {
		writeError(w, http.StatusBadRequest, "Pilih rekomendasi pewawancara")
		return
	}
	var active []string
	rows, err := s.DB.Query(`SELECT id::text FROM interview_criteria WHERE company_id = $1 AND is_active`, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kriteria")
		return
	}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			active = append(active, id)
		}
	}
	rows.Close()
	avg, err := recruitment.AverageScore(in.Scores, active)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	blob, _ := json.Marshal(in.Scores)
	res, err := s.DB.Exec(`UPDATE interviews SET scores = $1::jsonb, score = $2, recommendation = $3, feedback = NULLIF($4, '') WHERE id = $5::uuid AND company_id = $6 AND ($7 = '' OR interviewer_user_id::text = $7)`,
		string(blob), avg, in.Recommendation, strings.TrimSpace(in.Feedback), chi.URLParam(r, "id"), c.CompanyID, assignee)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Interview tidak ditemukan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SCORE_INTERVIEW", "Interview", chi.URLParam(r, "id"), map[string]interface{}{"score": avg, "recommendation": in.Recommendation}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Penilaian disimpan"})
}

// ---- Criteria ----

func (s *Server) HandleListCriteria(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `SELECT id::text, name, position::text, is_active::text FROM interview_criteria WHERE company_id = $1 ORDER BY position, name`,
		[]string{"id", "name", "position", "is_active"}, claimsOf(r).CompanyID)
}

func (s *Server) saveCriterion(w http.ResponseWriter, r *http.Request, id string) {
	c := claimsOf(r)
	var in struct {
		Name     string `json:"name"`
		Position int    `json:"position"`
		Active   *bool  `json:"is_active"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 || in.Position < 0 || in.Position > 99 {
		writeError(w, http.StatusBadRequest, "Nama kriteria wajib diisi (maksimal 80 karakter)")
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	var err error
	if id == "" {
		err = s.DB.QueryRow(`INSERT INTO interview_criteria (company_id, name, position, is_active) VALUES ($1, $2, $3, $4) RETURNING id::text`, c.CompanyID, in.Name, in.Position, active).Scan(&id)
	} else {
		var res sql.Result
		if res, err = s.DB.Exec(`UPDATE interview_criteria SET name = $1, position = $2, is_active = $3 WHERE id = $4::uuid AND company_id = $5`, in.Name, in.Position, active, id, c.CompanyID); err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Kriteria tidak ditemukan")
				return
			}
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama kriteria sudah ada")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_INTERVIEW_CRITERION", "InterviewCriterion", id, map[string]interface{}{"name": in.Name, "active": active}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kriteria disimpan", "id": id})
}

func (s *Server) HandleCreateCriterion(w http.ResponseWriter, r *http.Request) {
	s.saveCriterion(w, r, "")
}
func (s *Server) HandleUpdateCriterion(w http.ResponseWriter, r *http.Request) {
	s.saveCriterion(w, r, chi.URLParam(r, "id"))
}

// ---- Interviewer self-service: only the interviews assigned to the caller ----

func (s *Server) interviewerOnly(w http.ResponseWriter, r *http.Request) (string, bool) {
	pr := principalFrom(r.Context())
	if !pr.Has(rbac.RecruitmentInterview) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak mewawancarai kandidat")
		return "", false
	}
	return pr.UserID, true
}

func (s *Server) HandleMyInterviews(w http.ResponseWriter, r *http.Request) {
	uid, ok := s.interviewerOnly(w, r)
	if !ok {
		return
	}
	s.respondList(w, `
		SELECT i.id::text, c.name, p.title, to_char(i.scheduled_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), COALESCE(i.score::text, ''), COALESCE(i.recommendation, ''),
		       COALESCE((SELECT d.name FROM departments d WHERE d.id = q.department_id), '')
		FROM interviews i JOIN applications a ON a.id = i.application_id JOIN candidates c ON c.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id
		WHERE i.company_id = $1 AND i.interviewer_user_id::text = $2 ORDER BY (i.score IS NOT NULL), i.scheduled_at DESC LIMIT 200`,
		[]string{"id", "candidate", "posting", "scheduled_at", "score", "recommendation", "department"}, claimsOf(r).CompanyID, uid)
}

func (s *Server) HandleMyInterview(w http.ResponseWriter, r *http.Request) {
	if uid, ok := s.interviewerOnly(w, r); ok {
		s.getInterview(w, r, uid)
	}
}

func (s *Server) HandleMyInterviewScore(w http.ResponseWriter, r *http.Request) {
	if uid, ok := s.interviewerOnly(w, r); ok {
		s.scoreInterview(w, r, uid)
	}
}

// HandleInterviewers lists active users who may be assigned to interview, with the department of their employee record.
func (s *Server) HandleInterviewers(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT u.id::text, u.name, r.name, COALESCE(es.department, '')
		FROM users u JOIN roles r ON r.id = u.role_id
		JOIN role_permissions rp ON rp.role_id = u.role_id AND rp.permission = $2
		LEFT JOIN employee_snapshots es ON es.company_id = u.company_id AND es.employee_external_id = u.employee_external_id AND es.period_id IS NULL
		WHERE u.company_id = $1 AND u.is_active ORDER BY u.name`,
		[]string{"id", "name", "role", "department"}, claimsOf(r).CompanyID, rbac.RecruitmentInterview)
}

// peerScores lists the other interviewers' submitted results for the same application.
func (s *Server) peerScores(companyID, interviewID string) []map[string]string {
	rows, err := s.DB.Query(`SELECT o.interviewer, o.score::text, COALESCE(o.recommendation, ''), COALESCE(o.feedback, '')
		FROM interviews i JOIN interviews o ON o.application_id = i.application_id AND o.id <> i.id AND o.score IS NOT NULL
		WHERE i.id = $1::uuid AND i.company_id = $2 ORDER BY o.scheduled_at`, interviewID, companyID)
	out := []map[string]string{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var who, score, rec, fb string
		if rows.Scan(&who, &score, &rec, &fb) == nil {
			out = append(out, map[string]string{"interviewer": who, "score": score, "recommendation": rec, "feedback": fb})
		}
	}
	return out
}

func peerVisible(cfg map[string]interface{}) bool {
	v, _ := cfg["interview.peer_scores_visible"].(bool)
	return v
}
