package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"sistem-payroll/backend/internal/domain/kpi"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/domain/recruitment"
)

func nameExpr(company, ext string) string {
	return "COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = " + company + " AND es.employee_external_id = " + ext + " AND es.period_id IS NULL LIMIT 1), " + ext + ")"
}

var cycleNext = map[string]string{"setup": "self_assessment", "self_assessment": "supervisor_review", "supervisor_review": "calibration"}

func (s *Server) HandleListKpiTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT t.id::text, t.name, COALESCE(t.description, ''),
		       COALESCE((SELECT json_agg(json_build_object('indicator', i.indicator, 'unit', i.unit, 'target_value', i.target_value, 'weight', i.weight, 'scoring_type', i.scoring_type) ORDER BY i.sort_order) FROM kpi_template_items i WHERE i.template_id = t.id), '[]'::json)
		FROM kpi_templates t WHERE t.company_id = $1 ORDER BY t.name`, claimsOf(r).CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat templat KPI")
		return
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	for rows.Next() {
		var id, name, desc string
		var items json.RawMessage
		if rows.Scan(&id, &name, &desc, &items) == nil {
			out = append(out, map[string]interface{}{"id": id, "name": name, "description": desc, "items": items})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandleCreateKpiTemplate(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Name        string             `json:"name"`
		Description string             `json:"description"`
		Items       []kpi.TemplateItem `json:"items"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if err := kpi.ValidateTemplate(in.Name, in.Items); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRow(`INSERT INTO kpi_templates (company_id, name, description) VALUES ($1, $2, NULLIF($3, '')) RETURNING id::text`, c.CompanyID, in.Name, strings.TrimSpace(in.Description)).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan templat")
		return
	}
	for i, it := range in.Items {
		if _, err := tx.Exec(`INSERT INTO kpi_template_items (template_id, indicator, unit, target_value, weight, scoring_type, sort_order) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, strings.TrimSpace(it.Indicator), strings.TrimSpace(it.Unit), it.TargetValue, it.Weight, it.ScoringType, i); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan indikator")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan templat")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_KPI_TEMPLATE", "KpiTemplate", id, map[string]interface{}{"name": in.Name, "items": len(in.Items)}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Templat dibuat", "id": id})
}

func (s *Server) HandleCreateKpiCycle(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Name       string `json:"name"`
		PeriodType string `json:"period_type"`
		Year       int    `json:"year"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) < 3 || len(in.Name) > 150 || in.Year < 2020 || in.Year > 2100 || (in.PeriodType != "quarterly" && in.PeriodType != "semester" && in.PeriodType != "annual") {
		writeError(w, http.StatusBadRequest, "Nama (3-150 karakter), jenis periode, dan tahun siklus wajib valid")
		return
	}
	var id string
	if err := s.DB.QueryRow(`INSERT INTO kpi_cycles (company_id, name, period_type, year, status, created_by) VALUES ($1, $2, $3, $4, 'setup', $5) RETURNING id::text`,
		c.CompanyID, in.Name, in.PeriodType, in.Year, c.UserID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat siklus")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_KPI_CYCLE", "KpiCycle", id, map[string]interface{}{"name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Siklus dibuat", "id": id})
}

func (s *Server) HandleGetKpiCycle(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	var name, ptype, status string
	var year int
	if err := s.DB.QueryRow(`SELECT name, period_type, year, status FROM kpi_cycles WHERE id = $1::uuid AND company_id = $2`, id, c.CompanyID).Scan(&name, &ptype, &year, &status); err != nil {
		writeError(w, http.StatusNotFound, "Siklus tidak ditemukan")
		return
	}
	rows, err := s.DB.Query(`
		SELECT a.id::text, a.employee_external_id, `+nameExpr("$2", "a.employee_external_id")+`, t.name, a.status,
		       COALESCE(res.final_score::text, ''), COALESCE(res.grade, ''), COALESCE(res.bonus_blocked, FALSE)
		FROM kpi_assignments a JOIN kpi_templates t ON t.id = a.template_id LEFT JOIN kpi_results res ON res.assignment_id = a.id
		WHERE a.cycle_id = $1::uuid ORDER BY 3`, id, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat penugasan")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var aid, ext, ename, tname, st, score, grade string
		var blocked bool
		if rows.Scan(&aid, &ext, &ename, &tname, &st, &score, &grade, &blocked) == nil {
			items = append(items, map[string]interface{}{"id": aid, "employee_id": ext, "employee_name": ename, "template": tname, "status": st, "final_score": score, "grade": grade, "bonus_blocked": blocked})
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"id": id, "name": name, "period_type": ptype, "year": year, "status": status, "assignments": items, "next": cycleNext[status]})
}

func (s *Server) HandleAssignKpi(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	var in struct {
		TemplateID  string   `json:"template_id"`
		EmployeeIDs []string `json:"employee_ids"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if len(in.EmployeeIDs) == 0 || len(in.EmployeeIDs) > 500 {
		writeError(w, http.StatusBadRequest, "Pilih 1 sampai 500 karyawan")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRow(`SELECT status FROM kpi_cycles WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, c.CompanyID).Scan(&status); err != nil {
		writeError(w, http.StatusNotFound, "Siklus tidak ditemukan")
		return
	}
	if status != "setup" {
		writeError(w, http.StatusConflict, "Penugasan hanya dapat ditambah selagi siklus masih disiapkan")
		return
	}
	var tid string
	if err := tx.QueryRow(`SELECT id::text FROM kpi_templates WHERE id = $1::uuid AND company_id = $2`, in.TemplateID, c.CompanyID).Scan(&tid); err != nil {
		writeError(w, http.StatusBadRequest, "Templat tidak ditemukan")
		return
	}
	added, skipped := 0, 0
	for _, ext := range in.EmployeeIDs {
		var known bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL)`, c.CompanyID, ext), &known); err != nil {
			internalError(w, r, err)
			return
		}
		if !known {
			writeError(w, http.StatusBadRequest, "Karyawan tidak ditemukan: "+ext)
			return
		}
		var aid string
		err := tx.QueryRow(`INSERT INTO kpi_assignments (cycle_id, employee_external_id, template_id) VALUES ($1::uuid, $2, $3::uuid) ON CONFLICT (cycle_id, employee_external_id) DO NOTHING RETURNING id::text`, id, ext, tid).Scan(&aid)
		if err == sql.ErrNoRows {
			skipped++
			continue
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menugaskan KPI")
			return
		}
		if _, err := tx.Exec(`INSERT INTO kpi_scores (assignment_id, indicator, unit, target_value, weight, sort_order) SELECT $1::uuid, indicator, unit, target_value, weight, sort_order FROM kpi_template_items WHERE template_id = $2::uuid`, aid, tid); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyalin indikator")
			return
		}
		added++
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menugaskan KPI")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "ASSIGN_KPI", "KpiCycle", id, map[string]interface{}{"added": added, "skipped": skipped}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Penugasan disimpan", "added": added, "skipped": skipped})
}

func (s *Server) HandleAdvanceKpiCycle(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRow(`SELECT status FROM kpi_cycles WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, c.CompanyID).Scan(&status); err != nil {
		writeError(w, http.StatusNotFound, "Siklus tidak ditemukan")
		return
	}
	next, ok := cycleNext[status]
	if !ok {
		writeError(w, http.StatusConflict, "Siklus tidak dapat dimajukan dari tahap ini")
		return
	}
	var total, reviewed int
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'reviewed') FROM kpi_assignments WHERE cycle_id = $1::uuid`, id), &total, &reviewed); err != nil {
		internalError(w, r, err)
		return
	}
	if status == "setup" && total == 0 {
		writeError(w, http.StatusConflict, "Tugaskan KPI ke minimal satu karyawan sebelum siklus dimulai")
		return
	}
	if status == "supervisor_review" && reviewed < total {
		writeError(w, http.StatusConflict, "Masih ada penilaian atasan yang belum selesai")
		return
	}
	if _, err := tx.Exec(`UPDATE kpi_cycles SET status = $1, updated_at = NOW() WHERE id = $2::uuid`, next, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memajukan siklus")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memajukan siklus")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "ADVANCE_KPI_CYCLE", "KpiCycle", id, map[string]interface{}{"from": status, "to": next}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Siklus dimajukan", "status": next})
}

type kpiAccess struct {
	ID, CycleID, CycleStatus, Status, Employee string
	Self, Supervisor, Manage                   bool
}

// kpiAccessFor loads an assignment together with how the caller relates to it; ok is false when they may not see it at all.
func (s *Server) kpiAccessFor(r *http.Request, id string) (kpiAccess, bool) {
	c, p := claimsOf(r), principalFrom(r.Context())
	var a kpiAccess
	err := s.DB.QueryRow(`SELECT a.id::text, a.cycle_id::text, cy.status, a.status, a.employee_external_id,
		EXISTS (SELECT 1 FROM supervisor_mappings m WHERE m.company_id = cy.company_id AND m.employee_external_id = a.employee_external_id AND m.supervisor_external_id = $3)
		FROM kpi_assignments a JOIN kpi_cycles cy ON cy.id = a.cycle_id WHERE a.id = $1::uuid AND cy.company_id = $2`, id, c.CompanyID, c.EmployeeExternalID).
		Scan(&a.ID, &a.CycleID, &a.CycleStatus, &a.Status, &a.Employee, &a.Supervisor)
	if err != nil {
		return a, false
	}
	a.Self = c.EmployeeExternalID != "" && a.Employee == c.EmployeeExternalID
	a.Manage = p.Has(rbac.KpiManage)
	return a, a.Self || a.Supervisor || a.Manage || p.Has(rbac.KpiView)
}

func (s *Server) HandleGetKpiAssignment(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	a, ok := s.kpiAccessFor(r, chi.URLParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Penilaian tidak ditemukan")
		return
	}
	var name, cycle, tname string
	var calibrated sql.NullString
	var reason sql.NullString
	if err := scanOptional(s.DB.QueryRow(`SELECT `+nameExpr("$2", "a.employee_external_id")+`, cy.name, t.name, a.calibrated_score::text, a.calibration_reason
		FROM kpi_assignments a JOIN kpi_cycles cy ON cy.id = a.cycle_id JOIN kpi_templates t ON t.id = a.template_id WHERE a.id = $1::uuid`, a.ID, c.CompanyID), &name, &cycle, &tname, &calibrated, &reason); err != nil {
		internalError(w, r, err)
		return
	}
	rows, err := s.DB.Query(`SELECT id::text, indicator, unit, target_value, weight, actual_value, self_score, supervisor_score, COALESCE(comments, '') FROM kpi_scores WHERE assignment_id = $1::uuid ORDER BY sort_order, indicator`, a.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat indikator")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, ind, unit, comments string
		var target, weight, actual, self, sup float64
		if rows.Scan(&id, &ind, &unit, &target, &weight, &actual, &self, &sup, &comments) == nil {
			it := map[string]interface{}{"id": id, "indicator": ind, "unit": unit, "target_value": target, "weight": weight, "actual_value": actual, "self_score": self, "comments": comments}
			if a.Supervisor || a.Manage || a.CycleStatus == "finalized" || a.CycleStatus == "calibration" && !a.Self {
				it["supervisor_score"] = sup
			}
			items = append(items, it)
		}
	}
	out := map[string]interface{}{
		"id": a.ID, "employee_id": a.Employee, "employee_name": name, "cycle": cycle, "template": tname, "status": a.Status, "cycle_status": a.CycleStatus, "items": items,
		"can_self":         a.Self && a.CycleStatus == "self_assessment",
		"can_review":       (a.Supervisor || a.Manage) && !a.Self && a.CycleStatus == "supervisor_review",
		"can_calibrate":    a.Manage && !a.Self && a.CycleStatus == "calibration" && a.Status == "reviewed",
		"calibrated_score": calibrated.String, "calibration_reason": reason.String,
	}
	if a.CycleStatus == "finalized" {
		var raw, final, pts float64
		var grade, detail string
		var mult float64
		var blocked bool
		if s.DB.QueryRow(`SELECT raw_weighted_score, final_score, penalty_points, COALESCE(penalty_detail, ''), grade, bonus_multiplier, bonus_blocked FROM kpi_results WHERE assignment_id = $1::uuid`, a.ID).Scan(&raw, &final, &pts, &detail, &grade, &mult, &blocked) == nil {
			out["result"] = map[string]interface{}{"raw_score": raw, "final_score": final, "penalty_points": pts, "penalty_detail": detail, "grade": grade, "bonus_multiplier": mult, "bonus_blocked": blocked}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type scoreInput struct {
	ID              string  `json:"id"`
	ActualValue     float64 `json:"actual_value"`
	SelfScore       float64 `json:"self_score"`
	SupervisorScore float64 `json:"supervisor_score"`
	Comments        string  `json:"comments"`
}

// saveKpiScores stores one round of scoring. The payload must cover every indicator once, so "scored" never means "left at the default".
func (s *Server) saveKpiScores(w http.ResponseWriter, r *http.Request, self bool) {
	c := claimsOf(r)
	a, ok := s.kpiAccessFor(r, chi.URLParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Penilaian tidak ditemukan")
		return
	}
	switch {
	case self && !(a.Self && a.CycleStatus == "self_assessment"):
		writeError(w, http.StatusForbidden, "Penilaian diri hanya dapat diisi pemiliknya saat tahap penilaian diri")
		return
	case !self && (a.Self || !(a.Supervisor || a.Manage) || a.CycleStatus != "supervisor_review"):
		writeError(w, http.StatusForbidden, "Penilaian atasan hanya dapat diisi atasan langsung (bukan diri sendiri) saat tahap penilaian atasan")
		return
	}
	var in struct {
		Scores []scoreInput `json:"scores"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var cycleStatus string
	if err := tx.QueryRow(`SELECT cy.status FROM kpi_cycles cy JOIN kpi_assignments a ON a.cycle_id = cy.id WHERE a.id = $1::uuid FOR UPDATE OF cy`, a.ID).Scan(&cycleStatus); err != nil || cycleStatus != a.CycleStatus {
		writeError(w, http.StatusConflict, "Tahap siklus berubah, muat ulang halaman")
		return
	}
	var want int
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM kpi_scores WHERE assignment_id = $1::uuid`, a.ID), &want); err != nil {
		internalError(w, r, err)
		return
	}
	seen := map[string]bool{}
	for _, sc := range in.Scores {
		value := sc.SupervisorScore
		if self {
			value = sc.SelfScore
		}
		if seen[sc.ID] || value < 0 || value > 100 || sc.ActualValue < 0 || len(sc.Comments) > 1000 {
			writeError(w, http.StatusBadRequest, "Nilai harus 0 sampai 100 dan setiap indikator hanya diisi sekali")
			return
		}
		seen[sc.ID] = true
		col := "supervisor_score = $1"
		if self {
			col = "self_score = $1, actual_value = $4"
		}
		q := `UPDATE kpi_scores SET ` + col + `, comments = CASE WHEN $2 = '' THEN comments ELSE $2 END, updated_at = NOW() WHERE id = $3::uuid AND assignment_id = $5::uuid`
		args := []interface{}{value, strings.TrimSpace(sc.Comments), sc.ID, sc.ActualValue, a.ID}
		if !self {
			q = `UPDATE kpi_scores SET supervisor_score = $1, comments = CASE WHEN $2 = '' THEN comments ELSE $2 END, updated_at = NOW() WHERE id = $3::uuid AND assignment_id = $4::uuid`
			args = []interface{}{value, strings.TrimSpace(sc.Comments), sc.ID, a.ID}
		}
		res, err := tx.Exec(q, args...)
		if n, _ := res.RowsAffected(); err != nil || n != 1 {
			writeError(w, http.StatusBadRequest, "Indikator tidak termasuk penilaian ini")
			return
		}
	}
	if len(seen) != want {
		writeError(w, http.StatusBadRequest, "Semua indikator harus dinilai")
		return
	}
	newStatus := "reviewed"
	if self {
		newStatus = "self_done"
		if a.Status == "reviewed" {
			newStatus = "reviewed"
		}
	}
	if _, err := tx.Exec(`UPDATE kpi_assignments SET status = $1, updated_at = NOW() WHERE id = $2::uuid`, newStatus, a.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan penilaian")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan penilaian")
		return
	}
	action := "KPI_SUPERVISOR_REVIEW"
	if self {
		action = "KPI_SELF_ASSESSMENT"
	}
	RecordAuditLog(s.DB, c.UserID, action, "KpiAssignment", a.ID, nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Penilaian disimpan"})
}

func (s *Server) HandleKpiSelfScore(w http.ResponseWriter, r *http.Request) {
	s.saveKpiScores(w, r, true)
}
func (s *Server) HandleKpiReviewScore(w http.ResponseWriter, r *http.Request) {
	s.saveKpiScores(w, r, false)
}

func (s *Server) HandleCalibrateKpi(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	a, ok := s.kpiAccessFor(r, chi.URLParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Penilaian tidak ditemukan")
		return
	}
	if a.Self || !a.Manage || a.CycleStatus != "calibration" || a.Status != "reviewed" {
		writeError(w, http.StatusForbidden, "Kalibrasi hanya dapat dilakukan pengelola KPI (bukan untuk dirinya) saat tahap kalibrasi")
		return
	}
	var in struct {
		Score  float64 `json:"score"`
		Reason string  `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Score < 0 || in.Score > 100 {
		writeError(w, http.StatusBadRequest, "Nilai kalibrasi harus 0 sampai 100")
		return
	}
	if err := recruitment.ValidReason(in.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.Exec(`UPDATE kpi_assignments SET calibrated_score = $1, calibration_reason = $2, calibrated_by = $3, updated_at = NOW() WHERE id = $4::uuid`, in.Score, strings.TrimSpace(in.Reason), c.UserID, a.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kalibrasi")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "KPI_CALIBRATE", "KpiAssignment", a.ID, map[string]interface{}{"score": in.Score, "reason": strings.TrimSpace(in.Reason)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kalibrasi disimpan"})
}

// HandlePortalKpi lists the caller's own assessments and those of the people they supervise.
func (s *Server) HandlePortalKpi(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	rows, err := s.DB.Query(`
		SELECT a.id::text, `+nameExpr("$1", "a.employee_external_id")+`, cy.name, cy.status, a.status, a.employee_external_id = $2,
		       COALESCE(res.grade, ''), COALESCE(res.final_score::text, '')
		FROM kpi_assignments a JOIN kpi_cycles cy ON cy.id = a.cycle_id LEFT JOIN kpi_results res ON res.assignment_id = a.id
		WHERE cy.company_id = $1 AND $2 <> '' AND (a.employee_external_id = $2 OR EXISTS (SELECT 1 FROM supervisor_mappings m WHERE m.company_id = cy.company_id
		      AND m.employee_external_id = a.employee_external_id AND m.supervisor_external_id = $2))
		ORDER BY cy.created_at DESC, 2`, c.CompanyID, c.EmployeeExternalID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat KPI")
		return
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	for rows.Next() {
		var id, name, cycle, cst, st, grade, score string
		var mine bool
		if rows.Scan(&id, &name, &cycle, &cst, &st, &mine, &grade, &score) == nil {
			out = append(out, map[string]interface{}{"id": id, "employee_name": name, "cycle": cycle, "cycle_status": cst, "status": st, "mine": mine, "grade": grade, "final_score": score})
		}
	}
	writeJSON(w, http.StatusOK, out)
}
