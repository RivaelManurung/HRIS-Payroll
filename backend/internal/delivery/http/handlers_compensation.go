package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

var componentCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,29}$`)

var allowanceTypes = map[string]bool{"fixed_allowance": true, "variable_allowance": true}

type componentView struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	IsTaxable     bool   `json:"is_taxable"`
	IsBPJSBase    bool   `json:"is_bpjs_base"`
	DefaultAmount int64  `json:"default_amount"`
	Editable      bool   `json:"editable"`
	Active        bool   `json:"is_active"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     string `json:"created_at"`
	Assigned      int    `json:"assigned_count"`
}

func (s *Server) HandleListComponents(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT pc.id::text, pc.code, pc.name, pc.type, COALESCE(pc.is_taxable, TRUE), COALESCE(pc.is_bpjs_base, FALSE),
		       COALESCE(pc.default_amount, 0), pc.is_active, COALESCE((SELECT u.name FROM users u WHERE u.id = pc.created_by), 'Sistem'), to_char(pc.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD'),
		       (SELECT COUNT(*) FROM employee_compensations ec WHERE ec.pay_component_id = pc.id AND ec.effective_end IS NULL)
		FROM pay_components pc WHERE pc.company_id = $1 ORDER BY pc.type, pc.name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat komponen")
		return
	}
	defer rows.Close()
	list := []componentView{}
	for rows.Next() {
		var c componentView
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Type, &c.IsTaxable, &c.IsBPJSBase, &c.DefaultAmount, &c.Active, &c.CreatedBy, &c.CreatedAt, &c.Assigned); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat komponen")
			return
		}
		c.Editable = allowanceTypes[c.Type]
		list = append(list, c)
	}
	writeJSON(w, http.StatusOK, list)
}

type componentInput struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	IsTaxable     bool   `json:"is_taxable"`
	IsBPJSBase    bool   `json:"is_bpjs_base"`
	DefaultAmount int64  `json:"default_amount"`
	Active        *bool  `json:"is_active"`
}

func (in *componentInput) validate(creating bool) string {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 {
		return "Nama komponen wajib diisi (maksimal 150 karakter)"
	}
	if in.DefaultAmount < 0 || in.DefaultAmount > maxSalary {
		return "Nominal bawaan tidak valid"
	}
	if creating {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if !componentCode.MatchString(in.Code) {
			return "Kode komponen harus huruf besar, angka, atau garis bawah (2-30 karakter)"
		}
		if !allowanceTypes[in.Type] {
			return "Jenis komponen harus tunjangan tetap atau tunjangan variabel"
		}
	}
	return ""
}

func (s *Server) HandleCreateComponent(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in componentInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if msg := in.validate(true); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	var id string
	err := s.DB.QueryRow(`INSERT INTO pay_components (id, company_id, code, name, type, is_taxable, is_bpjs_base, is_fixed, default_amount, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
		claims.CompanyID, in.Code, in.Name, in.Type, in.IsTaxable, in.IsBPJSBase, in.Type == "fixed_allowance", in.DefaultAmount, claims.UserID).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Kode komponen sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan komponen")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_PAY_COMPONENT", "PayComponent", id, map[string]interface{}{"code": in.Code}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Komponen ditambahkan", "id": id})
}

// HandleUpdateComponent changes name and flags only. Code and type stay fixed because history refers to them.
func (s *Server) HandleUpdateComponent(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in componentInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if msg := in.validate(false); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	id := chi.URLParam(r, "id")
	res, err := s.DB.Exec(`UPDATE pay_components SET name = $1, is_taxable = $2, is_bpjs_base = $3, default_amount = $4, is_active = COALESCE($7, is_active), updated_at = CURRENT_TIMESTAMP
		WHERE id = $5::uuid AND company_id = $6 AND type IN ('fixed_allowance', 'variable_allowance')`,
		in.Name, in.IsTaxable, in.IsBPJSBase, in.DefaultAmount, id, claims.CompanyID, in.Active)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Komponen tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Komponen tidak ditemukan atau tidak dapat diubah")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_PAY_COMPONENT", "PayComponent", id, map[string]interface{}{"name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Komponen diperbarui. Perhitungan berikutnya memakai pengaturan baru."})
}

type compensationRow struct {
	ID             string `json:"id"`
	ComponentID    string `json:"component_id"`
	ComponentCode  string `json:"component_code"`
	ComponentName  string `json:"component_name"`
	Amount         int64  `json:"amount"`
	EffectiveStart string `json:"effective_start"`
	EffectiveEnd   string `json:"effective_end"`
	Notes          string `json:"notes"`
}

func (s *Server) HandleListCompensation(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT ec.id::text, pc.id::text, pc.code, pc.name, ec.amount, ec.effective_start::text,
		       COALESCE(ec.effective_end::text, ''), COALESCE(ec.notes, '')
		FROM employee_compensations ec JOIN pay_components pc ON pc.id = ec.pay_component_id
		WHERE ec.company_id = $1 AND ec.employee_external_id = $2
		ORDER BY (ec.effective_end IS NULL) DESC, ec.effective_start DESC`, claims.CompanyID, chi.URLParam(r, "ext"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kompensasi")
		return
	}
	defer rows.Close()
	list := []compensationRow{}
	for rows.Next() {
		var c compensationRow
		if err := rows.Scan(&c.ID, &c.ComponentID, &c.ComponentCode, &c.ComponentName, &c.Amount, &c.EffectiveStart, &c.EffectiveEnd, &c.Notes); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat kompensasi")
			return
		}
		list = append(list, c)
	}
	writeJSON(w, http.StatusOK, list)
}

// HandleAssignCompensation sets a component amount from a date, closing any open assignment the day before.
func (s *Server) HandleAssignCompensation(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	ext := chi.URLParam(r, "ext")
	var in struct {
		ComponentID    string `json:"component_id"`
		Amount         int64  `json:"amount"`
		EffectiveStart string `json:"effective_start"`
		Notes          string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	start, err := time.Parse("2006-01-02", in.EffectiveStart)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal berlaku tidak valid")
		return
	}
	if in.Amount < 1 || in.Amount > maxSalary {
		writeError(w, http.StatusBadRequest, "Nominal harus bilangan bulat rupiah yang valid")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var rowID string
	if err := tx.QueryRow(`SELECT id::text FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2
		AND period_id IS NULL AND is_active FOR UPDATE`, claims.CompanyID, ext).Scan(&rowID); err != nil {
		writeError(w, http.StatusNotFound, "Karyawan aktif tidak ditemukan")
		return
	}
	var ok bool
	if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM pay_components WHERE id = $1::uuid AND company_id = $2
		AND is_active AND type IN ('fixed_allowance', 'variable_allowance'))`, in.ComponentID, claims.CompanyID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Komponen tunjangan tidak ditemukan")
		return
	}

	var openID string
	var openStart time.Time
	err = tx.QueryRow(`SELECT id::text, effective_start FROM employee_compensations
		WHERE company_id = $1 AND employee_external_id = $2 AND pay_component_id = $3::uuid AND effective_end IS NULL FOR UPDATE`,
		claims.CompanyID, ext, in.ComponentID).Scan(&openID, &openStart)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "Gagal membaca kompensasi")
		return
	}
	if err == nil {
		if !start.After(openStart) {
			writeError(w, http.StatusConflict, "Tanggal berlaku harus setelah "+openStart.Format("2006-01-02")+" (perubahan terakhir komponen ini)")
			return
		}
		if _, err := tx.Exec(`UPDATE employee_compensations SET effective_end = $1::date - 1 WHERE id = $2::uuid`, in.EffectiveStart, openID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menutup kompensasi sebelumnya")
			return
		}
	}
	if _, err := tx.Exec(`INSERT INTO employee_compensations (id, company_id, employee_external_id, pay_component_id, amount, effective_start, notes, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3::uuid, $4, $5, NULLIF($6, ''), $7)`,
		claims.CompanyID, ext, in.ComponentID, in.Amount, in.EffectiveStart, strings.TrimSpace(in.Notes), claims.UserID); err != nil {
		writeError(w, http.StatusConflict, "Kompensasi gagal disimpan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kompensasi")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "ASSIGN_COMPENSATION", "Employee", ext,
		map[string]interface{}{"component": in.ComponentID, "amount": in.Amount, "from": in.EffectiveStart}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Kompensasi disimpan"})
}

func (s *Server) HandleEndCompensation(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EffectiveEnd string `json:"effective_end"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if _, err := time.Parse("2006-01-02", in.EffectiveEnd); err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal berakhir tidak valid")
		return
	}
	res, err := s.DB.Exec(`UPDATE employee_compensations SET effective_end = $1 WHERE id = $2::uuid AND company_id = $3
		AND employee_external_id = $4 AND effective_end IS NULL AND effective_start <= $1`,
		in.EffectiveEnd, chi.URLParam(r, "id"), claims.CompanyID, chi.URLParam(r, "ext"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Kompensasi tidak ditemukan, sudah berakhir, atau tanggal sebelum tanggal mulai")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "END_COMPENSATION", "Employee", chi.URLParam(r, "ext"),
		map[string]interface{}{"id": chi.URLParam(r, "id"), "end": in.EffectiveEnd}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kompensasi diakhiri"})
}

// loadAllowances returns the assignments in force on asOf, keyed by employee, with their tax and BPJS flags.
func (s *Server) loadAllowances(companyID string, asOf time.Time) map[string][]payroll.Allowance {
	out, _ := loadAllowancesOn(s.DB, companyID, asOf)
	return out
}

func loadAllowancesOn(q execer, companyID string, asOf time.Time) (map[string][]payroll.Allowance, error) {
	out := map[string][]payroll.Allowance{}
	rows, err := q.Query(`
		SELECT ec.employee_external_id, pc.code, ec.amount, COALESCE(pc.is_taxable, TRUE), COALESCE(pc.is_bpjs_base, FALSE), pc.type = 'variable_allowance'
		FROM employee_compensations ec JOIN pay_components pc ON pc.id = ec.pay_component_id
		WHERE ec.company_id = $1 AND ec.effective_start <= $2 AND (ec.effective_end IS NULL OR ec.effective_end >= $2)`, companyID, asOf)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var ext string
		var a payroll.Allowance
		if err := rows.Scan(&ext, &a.Code, &a.Amount, &a.Taxable, &a.BPJSBase, &a.Variable); err != nil {
			return out, err
		}
		out[ext] = append(out[ext], a)
	}
	return out, rows.Err()
}
