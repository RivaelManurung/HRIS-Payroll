package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
)

// HandleOrgDetail describes one department or office: who works there, how they report, which positions exist and what is being recruited.
func (s *Server) HandleOrgDetail(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	showCost := principalFrom(r.Context()).Has(rbac.PayrollView)
	column := map[string]string{"department": "department_id", "office": "office_id"}[kind]
	if column == "" {
		writeError(w, http.StatusNotFound, "Jenis unit tidak dikenal")
		return
	}

	var info []map[string]interface{}
	var err error
	if kind == "department" {
		info, err = s.listRows(`
			SELECT d.id::text, COALESCE(d.code, ''), d.name, COALESCE(d.parent_id::text, ''), COALESCE(p.name, ''), COALESCE(d.head_external_id, ''),
			       COALESCE((SELECT h.name FROM employee_snapshots h WHERE h.company_id = d.company_id AND h.employee_external_id = d.head_external_id AND h.period_id IS NULL), ''),
			       d.is_active::text
			FROM departments d LEFT JOIN departments p ON p.id = d.parent_id WHERE d.id = $1::uuid AND d.company_id = $2`,
			[]string{"id", "code", "name", "parent_id", "parent", "head_id", "head", "is_active"}, id, c.CompanyID)
	} else {
		info, err = s.listRows(`SELECT o.id::text, COALESCE(o.code, ''), o.name, COALESCE(o.address, ''), COALESCE(o.city, ''), o.is_active::text FROM offices o WHERE o.id = $1::uuid AND o.company_id = $2`,
			[]string{"id", "code", "name", "address", "city", "is_active"}, id, c.CompanyID)
	}
	if err != nil || len(info) == 0 {
		writeError(w, http.StatusNotFound, "Unit tidak ditemukan")
		return
	}

	salaryCol := `''`
	if showCost {
		salaryCol = `(` + latestSalary + `)::text`
	}
	employees, err := s.listRows(`
		SELECT e.employee_external_id, e.name, COALESCE(e.job_title, ''), e.employment_status, COALESCE(e.manager_external_id, ''),
		       COALESCE((SELECT m.name FROM employee_snapshots m WHERE m.company_id = e.company_id AND m.employee_external_id = e.manager_external_id AND m.period_id IS NULL), ''),
		       e.join_date::text, COALESCE(d.name, ''), COALESCE(o.name, ''), `+salaryCol+`
		FROM employee_snapshots e LEFT JOIN departments d ON d.id = e.department_id LEFT JOIN offices o ON o.id = e.office_id
		WHERE e.company_id = $1 AND e.`+column+` = $2::uuid AND e.period_id IS NULL AND e.is_active ORDER BY e.name`,
		[]string{"employee_id", "name", "job_title", "employment_status", "manager_id", "manager", "join_date", "department", "office", "base_salary"}, c.CompanyID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
		return
	}
	positions, _ := s.listRows(`SELECT COALESCE(NULLIF(e.job_title, ''), 'Tanpa jabatan'), COUNT(*)::text FROM employee_snapshots e
		WHERE e.company_id = $1 AND e.`+column+` = $2::uuid AND e.period_id IS NULL AND e.is_active GROUP BY 1 ORDER BY COUNT(*) DESC, 1`,
		[]string{"job_title", "count"}, c.CompanyID, id)

	out := map[string]interface{}{"kind": kind, "info": info[0], "employees": employees, "positions": positions, "show_salary": showCost}
	if kind == "department" {
		out["children"], _ = s.listRows(`SELECT d.id::text, d.name, (SELECT COUNT(*) FROM employee_snapshots e WHERE e.department_id = d.id AND e.period_id IS NULL AND e.is_active)::text
			FROM departments d WHERE d.parent_id = $1::uuid AND d.company_id = $2 AND d.is_active ORDER BY d.name`, []string{"id", "name", "headcount"}, id, c.CompanyID)
		if principalFrom(r.Context()).Has(rbac.RecruitmentView) {
			out["openings"], _ = s.listRows(`SELECT q.id::text, q.title, q.headcount::text,
				(SELECT COUNT(*) FROM applications a JOIN job_postings p ON p.id = a.posting_id WHERE p.requisition_id = q.id AND a.stage = 'hired')::text
				FROM requisitions q WHERE q.company_id = $1 AND q.department_id = $2::uuid AND q.status = 'approved' ORDER BY q.created_at DESC`,
				[]string{"id", "title", "headcount", "hired"}, c.CompanyID, id)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
