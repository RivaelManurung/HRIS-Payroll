package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/bonus"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type bonusRunView struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	Period        string  `json:"period"`
	PeriodID      string  `json:"period_id"`
	ReferenceDate string  `json:"reference_date"`
	Multiplier    float64 `json:"multiplier"`
	FixedAmount   int64   `json:"fixed_amount"`
	Status        string  `json:"status"`
	Employees     int     `json:"employee_count"`
	Total         int64   `json:"total_amount"`
}

const bonusRunSelect = `
	SELECT r.id::text, r.kind, r.name, pp.name, pp.id::text, r.reference_date::text, r.multiplier::float8,
	       COALESCE(r.fixed_amount, 0), r.status,
	       (SELECT COUNT(*) FROM bonus_items i WHERE i.run_id = r.id AND NOT i.excluded AND i.amount > 0),
	       COALESCE((SELECT SUM(i.amount) FROM bonus_items i WHERE i.run_id = r.id AND NOT i.excluded), 0)
	FROM bonus_runs r JOIN payroll_periods pp ON pp.id = r.period_id`

func scanBonusRun(row interface{ Scan(...interface{}) error }) (bonusRunView, error) {
	var v bonusRunView
	err := row.Scan(&v.ID, &v.Kind, &v.Name, &v.Period, &v.PeriodID, &v.ReferenceDate, &v.Multiplier, &v.FixedAmount, &v.Status, &v.Employees, &v.Total)
	return v, err
}

func (s *Server) HandleListBonusRuns(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(bonusRunSelect+` WHERE r.company_id = $1 ORDER BY r.created_at DESC LIMIT 100`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat THR dan bonus")
		return
	}
	defer rows.Close()
	list := []bonusRunView{}
	for rows.Next() {
		v, err := scanBonusRun(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat THR dan bonus")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandleGetBonusRun(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	run, err := scanBonusRun(s.DB.QueryRow(bonusRunSelect+` WHERE r.id = $1::uuid AND r.company_id = $2`, id, claims.CompanyID))
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "THR atau bonus tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	rows, err := s.DB.Query(`
		SELECT i.id::text, i.employee_external_id,
		       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = $2
		                 AND es.employee_external_id = i.employee_external_id AND es.period_id IS NULL), i.employee_external_id),
		       i.service_months, i.basis_amount, i.amount, i.excluded, COALESCE(i.notes, '')
		FROM bonus_items i WHERE i.run_id = $1::uuid ORDER BY 3`, id, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat rincian")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var itemID, ext, name, notes string
		var months int
		var basis, amount int64
		var excluded bool
		if err := rows.Scan(&itemID, &ext, &name, &months, &basis, &amount, &excluded, &notes); err != nil {
			internalError(w, r, err)
			return
		}
		items = append(items, map[string]interface{}{
			"id": itemID, "employee_id": ext, "employee_name": name, "service_months": months,
			"basis_amount": basis, "amount": amount, "excluded": excluded, "notes": notes,
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"run": run, "items": items})
}

func (s *Server) HandleCreateBonusRun(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Kind        string   `json:"kind"`
		Name        string   `json:"name"`
		PeriodID    string   `json:"period_id"`
		Reference   string   `json:"reference_date"`
		Multiplier  *float64 `json:"multiplier"`
		FixedAmount int64    `json:"fixed_amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	ref, err := time.Parse("2006-01-02", in.Reference)
	if (in.Kind != "thr" && in.Kind != "bonus") || in.Name == "" || len(in.Name) > 150 || err != nil {
		writeError(w, http.StatusBadRequest, "Jenis, nama, dan tanggal acuan wajib diisi dengan benar")
		return
	}
	if in.FixedAmount < 0 || in.FixedAmount > maxSalary {
		writeError(w, http.StatusBadRequest, "Nominal tetap tidak valid")
		return
	}

	cfg := s.loadSettings(claims.CompanyID)
	multiplier := num(cfg, "thr.multiplier")
	if in.Kind == "bonus" {
		multiplier = 0
	}
	if in.Multiplier != nil {
		multiplier = *in.Multiplier
	}
	if multiplier < 0 || multiplier > 100 || (in.Kind == "bonus" && multiplier == 0 && in.FixedAmount == 0) {
		writeError(w, http.StatusBadRequest, "Isi pengali atau nominal tetap untuk bonus")
		return
	}
	includeAllowances, _ := cfg["thr.include_fixed_allowances"].(bool)
	thrCfg := bonus.THRConfig{Multiplier: multiplier, MinMonths: int(num(cfg, "thr.min_service_months")), FullMonths: int(num(cfg, "thr.full_service_months"))}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, code, msg := lockEditablePeriod(tx, in.PeriodID, claims.CompanyID); code != 0 {
		writeError(w, code, msg)
		return
	}

	var runID string
	err = tx.QueryRow(`INSERT INTO bonus_runs (id, company_id, kind, name, period_id, reference_date, multiplier, fixed_amount, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4::uuid, $5, $6, NULLIF($7::bigint, 0), $8) RETURNING id::text`,
		claims.CompanyID, in.Kind, in.Name, in.PeriodID, ref, multiplier, in.FixedAmount, claims.UserID).Scan(&runID)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Sudah ada THR yang aktif untuk periode ini")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat THR atau bonus")
		return
	}

	rows, err := tx.Query(`
		SELECT e.employee_external_id, e.join_date,
		       COALESCE((SELECT s.base_salary FROM salary_structures s WHERE s.company_id = e.company_id
		                 AND s.employee_external_id = e.employee_external_id AND s.effective_start_date <= $2
		                 ORDER BY s.effective_start_date DESC LIMIT 1), 0),
		       COALESCE((SELECT SUM(ec.amount) FROM employee_compensations ec JOIN pay_components pc ON pc.id = ec.pay_component_id
		                 WHERE ec.company_id = e.company_id AND ec.employee_external_id = e.employee_external_id
		                 AND pc.type = 'fixed_allowance' AND ec.effective_start <= $2
		                 AND (ec.effective_end IS NULL OR ec.effective_end >= $2)), 0)
		FROM employee_snapshots e
		WHERE e.company_id = $1 AND e.period_id IS NULL AND e.is_active AND e.join_date <= $2`, claims.CompanyID, ref)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca karyawan")
		return
	}
	type candidate struct {
		ext        string
		join       time.Time
		base, fixd int64
	}
	var people []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.ext, &c.join, &c.base, &c.fixd); err != nil {
			rows.Close()
			internalError(w, r, err)
			return
		}
		people = append(people, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	for _, c := range people {
		basis := c.base
		if in.Kind == "thr" && includeAllowances {
			basis += c.fixd
		}
		months := bonus.ServiceMonths(c.join, ref)
		var amount int64
		note := ""
		if in.Kind == "thr" {
			amount = bonus.THR(basis, months, thrCfg)
			if amount == 0 {
				note = "Masa kerja belum memenuhi syarat"
			}
		} else {
			amount = bonus.General(basis, multiplier, in.FixedAmount)
		}
		if _, err := tx.Exec(`INSERT INTO bonus_items (id, run_id, employee_external_id, service_months, basis_amount, amount, excluded, notes)
			VALUES (uuid_generate_v4(), $1::uuid, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
			runID, c.ext, months, basis, amount, amount == 0, note); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan rincian")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat THR atau bonus")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_BONUS_RUN", "BonusRun", runID, map[string]interface{}{"kind": in.Kind, "employees": len(people)}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Perhitungan dibuat sebagai draf", "id": runID})
}

// lockDraftRun loads a run under a row lock and requires the wanted status.
func lockRun(tx *sql.Tx, id, companyID string) (status, kind, name, periodID string, err error) {
	err = tx.QueryRow(`SELECT status, kind, name, period_id::text FROM bonus_runs WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, companyID).
		Scan(&status, &kind, &name, &periodID)
	return
}

func (s *Server) HandleUpdateBonusItem(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Excluded *bool  `json:"excluded"`
		Amount   *int64 `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Excluded == nil && in.Amount == nil) {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if in.Amount != nil && (*in.Amount < 0 || *in.Amount > maxSalary) {
		writeError(w, http.StatusBadRequest, "Nominal tidak valid")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	status, _, _, _, err := lockRun(tx, chi.URLParam(r, "id"), claims.CompanyID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "THR atau bonus tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if status != "draft" {
		writeError(w, http.StatusConflict, "Rincian hanya dapat diubah selama masih draf")
		return
	}
	var ext string
	var oldAmount int64
	var oldExcluded bool
	err = tx.QueryRow(`SELECT employee_external_id, amount, excluded FROM bonus_items WHERE id = $1::uuid AND run_id = $2::uuid FOR UPDATE`,
		chi.URLParam(r, "itemId"), chi.URLParam(r, "id")).Scan(&ext, &oldAmount, &oldExcluded)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Rincian tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Rincian tidak valid")
		return
	}
	newAmount, newExcluded := oldAmount, oldExcluded
	if in.Amount != nil {
		newAmount = *in.Amount
	}
	if in.Excluded != nil {
		newExcluded = *in.Excluded
	}
	if _, err := tx.Exec(`UPDATE bonus_items SET excluded = $1, amount = $2 WHERE id = $3::uuid`, newExcluded, newAmount, chi.URLParam(r, "itemId")); err != nil {
		writeError(w, http.StatusBadRequest, "Rincian tidak valid")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_BONUS_ITEM", "BonusRun", chi.URLParam(r, "id"), map[string]interface{}{
		"item": chi.URLParam(r, "itemId"), "employee": ext,
		"amount_before": oldAmount, "amount_after": newAmount, "excluded_before": oldExcluded, "excluded_after": newExcluded,
	}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Rincian diperbarui"})
}

func (s *Server) HandleApplyBonusRun(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	status, kind, name, periodID, err := lockRun(tx, id, claims.CompanyID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "THR atau bonus tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if status != "draft" {
		writeError(w, http.StatusConflict, "Hanya draf yang dapat diterapkan")
		return
	}
	if _, code, msg := lockEditablePeriod(tx, periodID, claims.CompanyID); code != 0 {
		writeError(w, code, msg)
		return
	}
	component := "BONUS"
	if kind == "thr" {
		component = "THR"
	}
	res, err := tx.Exec(`
		INSERT INTO variable_inputs (id, period_id, employee_external_id, pay_component_id, amount, source, source_ref_id, notes)
		SELECT uuid_generate_v4(), $1::uuid, i.employee_external_id, pc.id, i.amount, 'bonus', i.id::text, $4
		FROM bonus_items i, pay_components pc
		WHERE i.run_id = $2::uuid AND NOT i.excluded AND i.amount > 0 AND pc.company_id = $3 AND pc.code = $5`,
		periodID, id, claims.CompanyID, name, component)
	if err != nil {
		writeError(w, http.StatusConflict, "Gagal menerapkan ke periode payroll")
		return
	}
	applied, _ := res.RowsAffected()
	if _, err := tx.Exec(`UPDATE bonus_runs SET status = 'applied', applied_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui status")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menerapkan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "APPLY_BONUS_RUN", "BonusRun", id, map[string]interface{}{"employees": applied}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Diterapkan ke periode payroll. Hitung ulang periode agar hasilnya masuk.", "applied_count": applied})
}

func (s *Server) HandleCancelBonusRun(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	reason, ok := requireReason(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	status, _, _, periodID, err := lockRun(tx, id, claims.CompanyID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "THR atau bonus tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	switch status {
	case "cancelled":
		writeError(w, http.StatusConflict, "Sudah dibatalkan")
		return
	case "applied":
		if _, code, msg := lockEditablePeriod(tx, periodID, claims.CompanyID); code != 0 {
			writeError(w, code, msg)
			return
		}
		if _, err := tx.Exec(`DELETE FROM variable_inputs WHERE source = 'bonus' AND period_id = $1::uuid
			AND source_ref_id IN (SELECT id::text FROM bonus_items WHERE run_id = $2::uuid)`, periodID, id); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menarik kembali input")
			return
		}
	}
	if _, err := tx.Exec(`UPDATE bonus_runs SET status = 'cancelled' WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membatalkan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membatalkan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CANCEL_BONUS_RUN", "BonusRun", id, map[string]interface{}{"reason": reason}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Dibatalkan"})
}
