package http

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/recruitment"
)

// execer is satisfied by *sql.DB and *sql.Tx, so approvals can start inside the caller's transaction.
type execer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
	Query(query string, args ...interface{}) (*sql.Rows, error)
	QueryRow(query string, args ...interface{}) *sql.Row
}

const maxWorkflowSteps = 8

// startApproval copies the best-matching chain onto the record. It returns false when the tenant has no matching workflow,
// in which case the caller keeps the single-permission behaviour.
func startApproval(db execer, companyID, kind, recordID, departmentID string, amount int64) (bool, error) {
	rows, err := db.Query(`SELECT id::text, COALESCE(department_id::text, ''), min_amount FROM approval_workflows WHERE company_id = $1 AND kind = $2 AND is_active`, companyID, kind)
	if err != nil {
		return false, err
	}
	var all []recruitment.Workflow
	for rows.Next() {
		var w recruitment.Workflow
		if rows.Scan(&w.ID, &w.DepartmentID, &w.MinAmount) == nil {
			all = append(all, w)
		}
	}
	rows.Close()
	chosen := recruitment.SelectWorkflow(all, departmentID, amount)
	if chosen == nil {
		return false, nil
	}
	_, err = db.Exec(`INSERT INTO recruitment_approvals (company_id, kind, record_id, position, approver_type, role_id, user_id, label)
		SELECT $1, $2, $3::uuid, position, approver_type, role_id, user_id, label FROM approval_workflow_steps WHERE workflow_id = $4::uuid`, companyID, kind, recordID, chosen.ID)
	return err == nil, err
}

type approvalStep struct {
	ID, Label, Status, Note, DecidedBy, DecidedAt string
	Position                                      int
	step                                          recruitment.Step
}

func (s *Server) loadApprovalSteps(db execer, companyID, kind, recordID string) ([]approvalStep, error) {
	rows, err := db.Query(`
		SELECT ra.id::text, ra.position, ra.approver_type, COALESCE(ra.role_id::text, ''), COALESCE(ra.user_id::text, ''), ra.label, ra.status, COALESCE(ra.note, ''),
		       COALESCE((SELECT u.name FROM users u WHERE u.id = ra.decided_by), ''), COALESCE(to_char(ra.decided_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), '')
		FROM recruitment_approvals ra WHERE ra.company_id = $1 AND ra.kind = $2 AND ra.record_id = $3::uuid ORDER BY ra.position`, companyID, kind, recordID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []approvalStep
	for rows.Next() {
		var a approvalStep
		if err := rows.Scan(&a.ID, &a.Position, &a.step.ApproverType, &a.step.RoleID, &a.step.UserID, &a.Label, &a.Status, &a.Note, &a.DecidedBy, &a.DecidedAt); err != nil {
			return nil, err
		}
		a.step.Position, a.step.Status = a.Position, a.Status
		out = append(out, a)
	}
	return out, rows.Err()
}

func plainSteps(in []approvalStep) []recruitment.Step {
	out := make([]recruitment.Step, len(in))
	for i, a := range in {
		out[i] = a.step
	}
	return out
}

func recordSubmitter(db execer, kind, recordID string) (string, error) {
	table := map[string]string{"requisition": "requisitions", "offer": "offers"}[kind]
	var id sql.NullString
	if table != "" {
		if err := scanOptional(db.QueryRow(`SELECT created_by::text FROM `+table+` WHERE id = $1::uuid`, recordID), &id); err != nil {
			return "", err
		}
	}
	return id.String, nil
}

func (s *Server) HandleGetApproval(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	steps, err := s.loadApprovalSteps(s.DB, c.CompanyID, kind, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat persetujuan")
		return
	}
	pr := principalFrom(r.Context())
	cur := recruitment.CurrentStep(plainSteps(steps))
	submitter, err := recordSubmitter(s.DB, kind, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	canDecide := cur != nil && recruitment.CanDecideStep(*cur, pr.UserID, pr.RoleID, submitter)
	items := make([]map[string]interface{}, 0, len(steps))
	for _, a := range steps {
		items = append(items, map[string]interface{}{"position": a.Position, "label": a.Label, "status": a.Status, "note": a.Note, "decided_by": a.DecidedBy, "decided_at": a.DecidedAt})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"steps": items, "can_decide": canDecide})
}

// HandleDecideApproval records the current step's decision. The last approval finishes the record; a rejection ends it.
func (s *Server) HandleDecideApproval(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	if kind != "requisition" && kind != "offer" {
		writeError(w, http.StatusNotFound, "Jenis persetujuan tidak dikenal")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Decision != "approve" && in.Decision != "reject" {
		writeError(w, http.StatusBadRequest, "Keputusan harus setuju atau tolak")
		return
	}
	if in.Decision == "reject" {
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
	table := map[string]string{"requisition": "requisitions", "offer": "offers"}[kind]
	var recStatus string
	if err := tx.QueryRow(`SELECT status FROM `+table+` WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, c.CompanyID).Scan(&recStatus); err != nil {
		writeError(w, http.StatusNotFound, "Data tidak ditemukan")
		return
	}
	steps, err := s.loadApprovalSteps(tx, c.CompanyID, kind, id)
	if err != nil || len(steps) == 0 {
		writeError(w, http.StatusConflict, "Data ini tidak memakai alur persetujuan")
		return
	}
	cur := recruitment.CurrentStep(plainSteps(steps))
	if cur == nil {
		writeError(w, http.StatusConflict, "Persetujuan sudah selesai")
		return
	}
	pr := principalFrom(r.Context())
	submitter, err := recordSubmitter(tx, kind, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !recruitment.CanDecideStep(*cur, pr.UserID, pr.RoleID, submitter) {
		writeError(w, http.StatusForbidden, "Anda bukan penyetuju pada tahap ini")
		return
	}
	status := "approved"
	if in.Decision == "reject" {
		status = "rejected"
	}
	if _, err := tx.Exec(`UPDATE recruitment_approvals SET status = $1, decided_by = $2, decided_at = CURRENT_TIMESTAMP, note = NULLIF($3, '')
		WHERE kind = $4 AND record_id = $5::uuid AND position = $6`, status, c.UserID, in.Note, kind, id, cur.Position); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan keputusan")
		return
	}
	switch {
	case status == "rejected" && kind == "requisition":
		_, err = tx.Exec(`UPDATE requisitions SET status = 'rejected', decided_by = $1, decision_note = $2 WHERE id = $3::uuid`, c.UserID, in.Note, id)
	case status == "rejected" && kind == "offer":
		_, err = tx.Exec(`UPDATE offers SET status = 'cancelled' WHERE id = $1::uuid`, id)
	case status == "approved" && kind == "requisition" && cur.Position == steps[len(steps)-1].Position:
		_, err = tx.Exec(`UPDATE requisitions SET status = 'approved', decided_by = $1 WHERE id = $2::uuid`, c.UserID, id)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui status")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan keputusan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "DECIDE_APPROVAL", kind, id, map[string]interface{}{"decision": in.Decision, "step": cur.Position}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Keputusan dicatat"})
}

// ---- Workflow definitions (settings) ----

type workflowStepIn struct {
	ApproverType string `json:"approver_type"`
	RoleID       string `json:"role_id"`
	UserID       string `json:"user_id"`
	Label        string `json:"label"`
}

type workflowIn struct {
	Kind         string           `json:"kind"`
	Name         string           `json:"name"`
	DepartmentID string           `json:"department_id"`
	MinAmount    int64            `json:"min_amount"`
	Active       *bool            `json:"is_active"`
	Steps        []workflowStepIn `json:"steps"`
}

func (s *Server) HandleListWorkflows(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	rows, err := s.DB.Query(`
		SELECT w.id::text, w.kind, w.name, COALESCE(w.department_id::text, ''), COALESCE(d.name, 'Semua departemen'), w.min_amount, w.is_active
		FROM approval_workflows w LEFT JOIN departments d ON d.id = w.department_id WHERE w.company_id = $1 ORDER BY w.kind, w.name`, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat alur persetujuan")
		return
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	ids := []string{}
	for rows.Next() {
		var id, kind, name, deptID, deptName string
		var min int64
		var active bool
		if rows.Scan(&id, &kind, &name, &deptID, &deptName, &min, &active) == nil {
			out = append(out, map[string]interface{}{"id": id, "kind": kind, "name": name, "department_id": deptID, "department": deptName, "min_amount": min, "is_active": active})
			ids = append(ids, id)
		}
	}
	for i, id := range ids {
		steps, _ := s.listRows(`SELECT position::text, approver_type, COALESCE(role_id::text, ''), COALESCE(user_id::text, ''), label,
			COALESCE((SELECT r.name FROM roles r WHERE r.id = s.role_id), (SELECT u.name FROM users u WHERE u.id = s.user_id), '')
			FROM approval_workflow_steps s WHERE workflow_id = $1::uuid ORDER BY position`, []string{"position", "approver_type", "role_id", "user_id", "label", "approver"}, id)
		out[i]["steps"] = steps
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) validateWorkflow(c string, in *workflowIn, creating bool) string {
	in.Name = strings.TrimSpace(in.Name)
	if creating && in.Kind != "requisition" && in.Kind != "offer" {
		return "Jenis alur harus requisition atau penawaran"
	}
	if in.Name == "" || len(in.Name) > 100 || in.MinAmount < 0 || in.MinAmount > 999_999_999_999 {
		return "Nama alur dan nominal minimal wajib valid"
	}
	if len(in.Steps) == 0 || len(in.Steps) > maxWorkflowSteps {
		return "Alur harus memiliki 1 sampai 8 tahap persetujuan"
	}
	for i := range in.Steps {
		st := &in.Steps[i]
		st.Label = strings.TrimSpace(st.Label)
		if st.Label == "" || len(st.Label) > 100 {
			return "Setiap tahap wajib memiliki nama"
		}
		var ok bool
		var qerr error
		switch st.ApproverType {
		case "role":
			qerr = scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM roles WHERE id = $1::uuid)`, st.RoleID), &ok)
		case "user":
			qerr = scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1::uuid AND company_id = $2 AND is_active)`, st.UserID, c), &ok)
		}
		if qerr != nil {
			return internalErrorMessage
		}
		if !ok {
			return "Penyetuju pada tahap " + st.Label + " tidak valid"
		}
	}
	return ""
}

func (s *Server) saveWorkflow(w http.ResponseWriter, r *http.Request, id string) {
	c := claimsOf(r)
	var in workflowIn
	if !decodeBody(w, r, &in) {
		return
	}
	if msg := s.validateWorkflow(c.CompanyID, &in, id == ""); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if id == "" {
		err = tx.QueryRow(`INSERT INTO approval_workflows (company_id, kind, name, department_id, min_amount, is_active) VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6) RETURNING id::text`,
			c.CompanyID, in.Kind, in.Name, in.DepartmentID, in.MinAmount, active).Scan(&id)
	} else {
		var res sql.Result
		res, err = tx.Exec(`UPDATE approval_workflows SET name = $1, department_id = NULLIF($2, '')::uuid, min_amount = $3, is_active = $4 WHERE id = $5::uuid AND company_id = $6`,
			in.Name, in.DepartmentID, in.MinAmount, active, id, c.CompanyID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Alur tidak ditemukan")
				return
			}
			_, err = tx.Exec(`DELETE FROM approval_workflow_steps WHERE workflow_id = $1::uuid`, id)
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama alur sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Departemen tidak valid")
		return
	}
	for i, st := range in.Steps {
		if _, err := tx.Exec(`INSERT INTO approval_workflow_steps (workflow_id, position, approver_type, role_id, user_id, label) VALUES ($1::uuid, $2, $3, NULLIF($4, '')::uuid, NULLIF($5, '')::uuid, $6)`,
			id, i+1, st.ApproverType, st.RoleID, st.UserID, st.Label); err != nil {
			writeError(w, http.StatusBadRequest, "Tahap persetujuan tidak valid")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan alur")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_APPROVAL_WORKFLOW", "ApprovalWorkflow", id, map[string]interface{}{"name": in.Name, "steps": len(in.Steps)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Alur persetujuan disimpan", "id": id})
}

func (s *Server) HandleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	s.saveWorkflow(w, r, "")
}
func (s *Server) HandleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	s.saveWorkflow(w, r, chi.URLParam(r, "id"))
}

// HandleApproverOptions lists who can be named in a workflow step, without needing the role or user management permissions.
func (s *Server) HandleApproverOptions(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	roles, err := s.listRows(`SELECT id::text, name FROM roles ORDER BY name`, []string{"id", "name"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat peran")
		return
	}
	users, err := s.listRows(`SELECT u.id::text, u.name, r.name FROM users u JOIN roles r ON r.id = u.role_id WHERE u.company_id = $1 AND u.is_active ORDER BY u.name`, []string{"id", "name", "role"}, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pengguna")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"roles": roles, "users": users})
}

// HandleGetOffer returns one offer with its approval chain and the recorded response.
func (s *Server) HandleGetOffer(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	rows, err := s.listRows(`
		SELECT o.id::text, ca.name, ca.email, p.title, COALESCE(d.name, ''), o.monthly_salary::text, o.start_date::text, o.status, COALESCE(o.letter_number, ''),
		       COALESCE((SELECT u.name FROM users u WHERE u.id = o.created_by), '-'), to_char(o.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
		       COALESCE(o.response_category, ''), COALESCE(o.response_note, ''), COALESCE((SELECT u.name FROM users u WHERE u.id = o.responded_by), ''),
		       COALESCE(to_char(o.responded_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), ''), a.id::text, ca.id::text
		FROM offers o JOIN applications a ON a.id = o.application_id JOIN candidates ca ON ca.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id
		JOIN requisitions q ON q.id = p.requisition_id LEFT JOIN departments d ON d.id = q.department_id
		WHERE o.id = $1::uuid AND o.company_id = $2`,
		[]string{"id", "candidate", "email", "posting", "department", "monthly_salary", "start_date", "status", "letter_number", "created_by", "created_at",
			"response_category", "response_note", "responded_by", "responded_at", "application_id", "candidate_id"}, chi.URLParam(r, "id"), c.CompanyID)
	if err != nil || len(rows) == 0 {
		writeError(w, http.StatusNotFound, "Penawaran tidak ditemukan")
		return
	}
	out := rows[0]
	steps, _ := s.loadApprovalSteps(s.DB, c.CompanyID, "offer", chi.URLParam(r, "id"))
	items := make([]map[string]interface{}, 0, len(steps))
	for _, a := range steps {
		items = append(items, map[string]interface{}{"position": a.Position, "label": a.Label, "status": a.Status, "note": a.Note, "decided_by": a.DecidedBy, "decided_at": a.DecidedAt})
	}
	pr := principalFrom(r.Context())
	cur := recruitment.CurrentStep(plainSteps(steps))
	out["steps"] = items
	submitter, err := recordSubmitter(s.DB, "offer", chi.URLParam(r, "id"))
	if err != nil {
		internalError(w, r, err)
		return
	}
	out["can_decide"] = cur != nil && recruitment.CanDecideStep(*cur, pr.UserID, pr.RoleID, submitter)
	writeJSON(w, http.StatusOK, out)
}
