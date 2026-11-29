package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/offboarding"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type offboardingView struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Kind         string `json:"kind"`
	LastDay      string `json:"last_working_date"`
	Reason       string `json:"reason"`
	Status       string `json:"status"`
	TasksDone    int    `json:"tasks_done"`
	TasksTotal   int    `json:"tasks_total"`
}

const offboardingSelect = `
	SELECT o.id::text, o.employee_external_id,
	       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = o.company_id
	                 AND es.employee_external_id = o.employee_external_id AND es.period_id IS NULL), o.employee_external_id),
	       o.kind, o.last_working_date::text, COALESCE(o.reason, ''), o.status,
	       (SELECT COUNT(*) FROM offboarding_tasks t WHERE t.offboarding_id = o.id AND t.done),
	       (SELECT COUNT(*) FROM offboarding_tasks t WHERE t.offboarding_id = o.id)
	FROM offboardings o`

func scanOffboarding(row interface{ Scan(...interface{}) error }) (offboardingView, error) {
	var v offboardingView
	err := row.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.Kind, &v.LastDay, &v.Reason, &v.Status, &v.TasksDone, &v.TasksTotal)
	return v, err
}

func (s *Server) HandleListOffboardings(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	query := offboardingSelect + ` WHERE o.company_id = $1`
	args := []interface{}{claims.CompanyID}
	if st := r.URL.Query().Get("status"); st == "in_progress" || st == "completed" || st == "cancelled" {
		query += ` AND o.status = $2`
		args = append(args, st)
	}
	page := pageOf(r, 200)
	if !s.setTotal(w, r, page, query, args) {
		return
	}
	paged, pagedArgs := page.withPage(query, `o.last_working_date DESC`, args)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat offboarding")
		return
	}
	defer rows.Close()
	list := []offboardingView{}
	for rows.Next() {
		v, err := scanOffboarding(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat offboarding")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandleGetOffboarding(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	v, err := scanOffboarding(s.DB.QueryRow(offboardingSelect+` WHERE o.id = $1::uuid AND o.company_id = $2`, id, claims.CompanyID))
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Offboarding tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}

	tasks := []map[string]interface{}{}
	rows, err := s.DB.Query(`SELECT id::text, title, done FROM offboarding_tasks WHERE offboarding_id = $1::uuid ORDER BY position, title`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var tid, title string
			var done bool
			if rows.Scan(&tid, &title, &done) == nil {
				tasks = append(tasks, map[string]interface{}{"id": tid, "title": title, "done": done})
			}
		}
	}

	cfg := s.loadSettings(claims.CompanyID)
	var base int64
	if err := scanOptional(s.DB.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2 ORDER BY effective_start_date DESC LIMIT 1`,
		claims.CompanyID, v.EmployeeID), &base); err != nil {
		internalError(w, r, err)
		return
	}
	var days float64
	if err := scanOptional(s.DB.QueryRow(`SELECT COALESCE(SUM(amount), 0)::float8 FROM leave_balance_ledgers l JOIN leave_types lt ON lt.id = l.leave_type_id
		WHERE l.company_id = $1 AND l.employee_external_id = $2 AND lt.is_paid AND lt.balance_mode <> 'unlimited'`, claims.CompanyID, v.EmployeeID), &days); err != nil {
		internalError(w, r, err)
		return
	}
	var loanLeft int64
	if err := scanOptional(s.DB.QueryRow(`SELECT COALESCE(SUM(l.principal - COALESCE((SELECT SUM(g.amount) FROM loan_ledger g
		WHERE g.loan_id = l.id AND g.kind IN ('payment', 'prepayment') AND g.component = 'principal'), 0)), 0)
		FROM loans l WHERE l.company_id = $1 AND l.employee_external_id = $2 AND l.status = 'active'`, claims.CompanyID, v.EmployeeID), &loanLeft); err != nil {
		internalError(w, r, err)
		return
	}
	var joinDate time.Time
	if err := scanOptional(s.DB.QueryRow(`SELECT join_date FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`,
		claims.CompanyID, v.EmployeeID), &joinDate); err != nil {
		internalError(w, r, err)
		return
	}
	lastDayTime, _ := time.Parse("2006-01-02", v.LastDay)
	severance := offboarding.CalculateSeverance(base, joinDate, lastDayTime, v.Kind, days, int(num(cfg, "payroll.unpaid_leave_divisor")))

	var pending int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM employee_requests WHERE company_id = $1 AND employee_external_id = $2 AND status = 'pending'`,
		claims.CompanyID, v.EmployeeID), &pending); err != nil {
		internalError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"offboarding": v, "tasks": tasks,
		"settlement": map[string]interface{}{
			"leave_balance_days":     days,
			"suggested_leave_payout": severance.LeavePayoutAmount,
			"loan_outstanding":       loanLeft,
			"pending_requests":       pending,
			"severance_total":        severance.TotalSeverance,
		},
		"severance": severance,
	})
}

func (s *Server) HandleCreateOffboarding(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Kind       string `json:"kind"`
		LastDay    string `json:"last_working_date"`
		Reason     string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	last, err := time.Parse(dateLayout, in.LastDay)
	valid := map[string]bool{"resign": true, "termination": true, "contract_end": true, "retirement": true, "other": true}
	if err != nil || !valid[in.Kind] {
		writeError(w, http.StatusBadRequest, "Jenis dan tanggal hari kerja terakhir wajib diisi dengan benar")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var ok bool
	if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active)`,
		claims.CompanyID, in.EmployeeID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}
	var id string
	err = tx.QueryRow(`INSERT INTO offboardings (id, company_id, employee_external_id, kind, last_working_date, reason, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, NULLIF($5, ''), $6) RETURNING id::text`,
		claims.CompanyID, in.EmployeeID, in.Kind, last, strings.TrimSpace(in.Reason), claims.UserID).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Karyawan ini sudah punya proses offboarding yang berjalan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat offboarding")
		return
	}
	if _, err := tx.Exec(`INSERT INTO offboarding_tasks (id, offboarding_id, title, position)
		SELECT uuid_generate_v4(), $1::uuid, title, position FROM offboarding_task_templates WHERE company_id = $2 AND is_active`, id, claims.CompanyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyalin checklist")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat offboarding")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_OFFBOARDING", "Offboarding", id, map[string]interface{}{"employee": in.EmployeeID, "kind": in.Kind}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Proses offboarding dimulai", "id": id})
}

func (s *Server) HandleToggleOffboardingTask(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Done bool `json:"done"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	res, err := s.DB.Exec(`UPDATE offboarding_tasks t SET done = $1, done_by = CASE WHEN $1 THEN $2::uuid END, done_at = CASE WHEN $1 THEN CURRENT_TIMESTAMP END
		FROM offboardings o WHERE t.id = $3::uuid AND t.offboarding_id = $4::uuid AND o.id = t.offboarding_id
		AND o.company_id = $5 AND o.status = 'in_progress'`, in.Done, claims.UserID, chi.URLParam(r, "taskId"), chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Tugas tidak ditemukan atau proses sudah selesai")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Tugas diperbarui"})
}

func (s *Server) HandleCancelOffboarding(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	reason, ok := requireReason(w, r)
	if !ok {
		return
	}
	res, err := s.DB.Exec(`UPDATE offboardings SET status = 'cancelled' WHERE id = $1::uuid AND company_id = $2 AND status = 'in_progress'`, chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Hanya proses yang sedang berjalan yang dapat dibatalkan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CANCEL_OFFBOARDING", "Offboarding", chi.URLParam(r, "id"), map[string]interface{}{"reason": reason}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Offboarding dibatalkan"})
}

// HandleCompleteOffboarding deactivates the employee and account once everything is settled.
func (s *Server) HandleCompleteOffboarding(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var ext, status string
	var last time.Time
	err = tx.QueryRow(`SELECT employee_external_id, status, last_working_date FROM offboardings WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, claims.CompanyID).Scan(&ext, &status, &last)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Offboarding tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if status != "in_progress" {
		writeError(w, http.StatusConflict, "Proses sudah tidak berjalan")
		return
	}

	var openTasks, loansLeft int
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM offboarding_tasks WHERE offboarding_id = $1::uuid AND NOT done`, id), &openTasks); err != nil {
		internalError(w, r, err)
		return
	}
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM loans l WHERE l.company_id = $1 AND l.employee_external_id = $2 AND l.status = 'active'`, claims.CompanyID, ext), &loansLeft); err != nil {
		internalError(w, r, err)
		return
	}

	var userID sql.NullString
	var isAdminAccount bool
	if err := scanOptional(tx.QueryRow(`SELECT u.id::text, r.name = 'Super Admin' FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.company_id = $1 AND u.employee_external_id = $2 AND u.is_active FOR UPDATE OF u`, claims.CompanyID, ext), &userID, &isAdminAccount); err != nil {
		internalError(w, r, err)
		return
	}
	var admins int
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.name = 'Super Admin' AND u.is_active`), &admins); err != nil {
		internalError(w, r, err)
		return
	}

	if err := offboarding.CanComplete(openTasks, loansLeft, isAdminAccount, admins); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	steps := []struct {
		query string
		args  []interface{}
	}{
		{`UPDATE employee_snapshots SET is_active = FALSE WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`, []interface{}{claims.CompanyID, ext}},
		{`UPDATE employment_contracts SET end_date = $3, end_reason = 'Offboarding' WHERE company_id = $1 AND employee_external_id = $2
		  AND start_date <= $3 AND (end_date IS NULL OR end_date > $3)`, []interface{}{claims.CompanyID, ext, last}},
		{`UPDATE users SET is_active = FALSE WHERE company_id = $1 AND employee_external_id = $2`, []interface{}{claims.CompanyID, ext}},
		{`UPDATE leave_requests SET status = 'cancelled' WHERE company_id = $1 AND employee_external_id = $2 AND status = 'pending'`, []interface{}{claims.CompanyID, ext}},
		{`UPDATE employee_requests SET status = 'cancelled' WHERE company_id = $1 AND employee_external_id = $2 AND status = 'pending'`, []interface{}{claims.CompanyID, ext}},
		{`UPDATE offboardings SET status = 'completed', completed_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, []interface{}{id}},
	}
	for _, st := range steps {
		if _, err := tx.Exec(st.query, st.args...); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyelesaikan offboarding")
			return
		}
	}
	var orphans int
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM supervisor_mappings WHERE company_id = $1 AND supervisor_external_id = $2`, claims.CompanyID, ext), &orphans); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyelesaikan offboarding")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "COMPLETE_OFFBOARDING", "Offboarding", id, map[string]interface{}{"employee": ext}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Offboarding selesai, karyawan dan akunnya dinonaktifkan", "orphaned_reports": orphans})
}
