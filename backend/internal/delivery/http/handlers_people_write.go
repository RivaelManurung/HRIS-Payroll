package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

const maxSalary = 999_999_999_999

var (
	extIDPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,50}$`)
	ptkpPattern   = regexp.MustCompile(`^(TK|K)/[0-3]$`)
	ptkpKIPattern = regexp.MustCompile(`^K/I/[0-3]$`)
	emailPattern  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	statuses      = map[string]bool{"permanent": true, "contract": true, "probation": true, "intern": true, "daily": true}
)

type personInput struct {
	ExternalID      string  `json:"employee_external_id"`
	Name            *string `json:"name"`
	JobTitle        *string `json:"job_title"`
	DepartmentID    *string `json:"department_id"`
	OfficeID        *string `json:"office_id"`
	ManagerID       *string `json:"manager_external_id"`
	JoinDate        *string `json:"join_date"`
	Status          *string `json:"employment_status"`
	Email           *string `json:"work_email"`
	PTKP            *string `json:"ptkp_status"`
	IsActive        *bool   `json:"is_active"`
	NPWP            *string `json:"npwp"`
	BankName        *string `json:"bank_name"`
	BankAccountNo   *string `json:"bank_account_no"`
	BankHolder      *string `json:"bank_account_holder"`
	BPJSTK          *string `json:"bpjs_ketenagakerjaan_no"`
	BPJSKes         *string `json:"bpjs_kesehatan_no"`
	BaseSalary      *int64  `json:"base_salary"`
	SalaryEffective *string `json:"salary_effective_date"`
}

func (in *personInput) touchesSensitive() bool {
	return in.NPWP != nil || in.BankName != nil || in.BankAccountNo != nil || in.BankHolder != nil
}

// sealed encrypts a secret for storage; empty stays NULL.
func sealed(v string) interface{} {
	if v == "" {
		return nil
	}
	enc, err := security.Encrypt(v)
	if err != nil {
		return nil
	}
	return enc
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func (s *Server) validatePerson(tx *sql.Tx, companyID string, in *personInput, creating bool) (int, string) {
	if creating {
		if !extIDPattern.MatchString(in.ExternalID) {
			return http.StatusBadRequest, "ID karyawan wajib diisi (huruf, angka, titik, strip, maksimal 50)"
		}
		if str(in.Name) == "" || in.JoinDate == nil || in.Status == nil || in.PTKP == nil || in.BaseSalary == nil {
			return http.StatusBadRequest, "Nama, tanggal masuk, status kerja, status PTKP, dan gaji pokok wajib diisi"
		}
	}
	if in.Name != nil && (str(in.Name) == "" || len(str(in.Name)) > 255) {
		return http.StatusBadRequest, "Nama karyawan tidak valid"
	}
	if in.JoinDate != nil {
		if _, err := time.Parse("2006-01-02", *in.JoinDate); err != nil {
			return http.StatusBadRequest, "Tanggal masuk tidak valid"
		}
	}
	if in.Status != nil && !statuses[*in.Status] {
		return http.StatusBadRequest, "Status kerja tidak dikenal"
	}
	if in.PTKP != nil {
		if msg := ptkpInputError(*in.PTKP); msg != "" {
			return http.StatusBadRequest, msg
		}
	}
	if in.Email != nil && str(in.Email) != "" && !emailPattern.MatchString(str(in.Email)) {
		return http.StatusBadRequest, "Format email kerja tidak valid"
	}
	if in.BaseSalary != nil && (*in.BaseSalary < 1 || *in.BaseSalary > maxSalary) {
		return http.StatusBadRequest, "Gaji pokok harus bilangan bulat rupiah yang valid"
	}
	if in.SalaryEffective != nil {
		if _, err := time.Parse("2006-01-02", *in.SalaryEffective); err != nil {
			return http.StatusBadRequest, "Tanggal efektif gaji tidak valid"
		}
	}
	check := func(table string, id *string, label string) (int, string) {
		if id == nil || *id == "" {
			return 0, ""
		}
		var ok bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1::uuid AND company_id = $2 AND is_active)`, *id, companyID), &ok); err != nil {
			return http.StatusInternalServerError, "Gagal memeriksa " + label
		}
		if !ok {
			return http.StatusBadRequest, label + " tidak ditemukan atau nonaktif"
		}
		return 0, ""
	}
	if code, msg := check("departments", in.DepartmentID, "Departemen"); code != 0 {
		return code, msg
	}
	if code, msg := check("offices", in.OfficeID, "Kantor"); code != 0 {
		return code, msg
	}
	if in.ManagerID != nil && *in.ManagerID != "" {
		if *in.ManagerID == in.ExternalID {
			return http.StatusBadRequest, "Atasan tidak boleh diri sendiri"
		}
		var ok bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1
			AND employee_external_id = $2 AND period_id IS NULL)`, companyID, *in.ManagerID), &ok); err != nil {
			return http.StatusInternalServerError, "Gagal memeriksa atasan"
		}
		if !ok {
			return http.StatusBadRequest, "Atasan tidak ditemukan"
		}
	}
	return 0, ""
}

func (s *Server) departmentName(tx *sql.Tx, id *string) interface{} {
	if id == nil || *id == "" {
		return nil
	}
	var name string
	_ = tx.QueryRow(`SELECT name FROM departments WHERE id = $1::uuid`, *id).Scan(&name)
	return name
}

func uuidOrNil(p *string) interface{} {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}

func setSupervisor(tx *sql.Tx, companyID, ext string, manager *string) error {
	if manager == nil {
		return nil
	}
	if *manager == "" {
		_, err := tx.Exec(`DELETE FROM supervisor_mappings WHERE company_id = $1 AND employee_external_id = $2`, companyID, ext)
		return err
	}
	_, err := tx.Exec(`INSERT INTO supervisor_mappings (id, company_id, employee_external_id, supervisor_external_id)
		VALUES (uuid_generate_v4(), $1, $2, $3)
		ON CONFLICT (company_id, employee_external_id) DO UPDATE SET supervisor_external_id = EXCLUDED.supervisor_external_id, updated_at = CURRENT_TIMESTAMP`,
		companyID, ext, *manager)
	return err
}

func (s *Server) HandleCreatePerson(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in personInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if in.touchesSensitive() && !principalFrom(r.Context()).Has(rbac.EmployeesSensitive) {
		writeError(w, http.StatusForbidden, "Anda tidak berwenang mengisi NPWP atau rekening")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if code, msg := s.validatePerson(tx, claims.CompanyID, &in, true); code != 0 {
		writeError(w, code, msg)
		return
	}

	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	_, err = tx.Exec(`
		INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, job_title, department, department_id,
			office_id, manager_external_id, join_date, employment_status, work_email, npwp, ptkp_status, bank_name, bank_account_no,
			bank_account_holder, is_active, bpjs_ketenagakerjaan_no, bpjs_kesehatan_no)
		VALUES (uuid_generate_v4(), $1, NULL, $2, $3, $4, $5, $6::uuid, $7::uuid, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		claims.CompanyID, in.ExternalID, str(in.Name), nullable(str(in.JobTitle)), s.departmentName(tx, in.DepartmentID),
		uuidOrNil(in.DepartmentID), uuidOrNil(in.OfficeID), nullable(str(in.ManagerID)), *in.JoinDate, *in.Status,
		nullable(str(in.Email)), sealed(str(in.NPWP)), *in.PTKP, nullable(str(in.BankName)), sealed(str(in.BankAccountNo)),
		nullable(str(in.BankHolder)), active, nullable(str(in.BPJSTK)), nullable(str(in.BPJSKes)))
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "ID karyawan sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan karyawan")
		return
	}
	if _, err := tx.Exec(`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4)`, claims.CompanyID, in.ExternalID, *in.BaseSalary, *in.JoinDate); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan gaji pokok")
		return
	}
	if err := setSupervisor(tx, claims.CompanyID, in.ExternalID, in.ManagerID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan atasan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan karyawan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_EMPLOYEE", "Employee", in.ExternalID, map[string]interface{}{"name": str(in.Name)}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Karyawan ditambahkan", "id": in.ExternalID})
}

func (s *Server) HandleUpdatePerson(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	ext := chi.URLParam(r, "ext")
	var in personInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.ExternalID = ext
	if in.touchesSensitive() && !principalFrom(r.Context()).Has(rbac.EmployeesSensitive) {
		writeError(w, http.StatusForbidden, "Anda tidak berwenang mengubah NPWP atau rekening")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var rowID string
	err = tx.QueryRow(`SELECT id::text FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2
		AND period_id IS NULL FOR UPDATE`, claims.CompanyID, ext).Scan(&rowID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca karyawan")
		return
	}
	if code, msg := s.validatePerson(tx, claims.CompanyID, &in, false); code != 0 {
		writeError(w, code, msg)
		return
	}

	changed := []string{}
	set := func(field string, ok bool, query string, args ...interface{}) bool {
		if !ok {
			return true
		}
		if _, err := tx.Exec(query, append(args, rowID)...); err != nil {
			return false
		}
		changed = append(changed, field)
		return true
	}
	ok := set("name", in.Name != nil, `UPDATE employee_snapshots SET name = $1 WHERE id = $2`, str(in.Name)) &&
		set("job_title", in.JobTitle != nil, `UPDATE employee_snapshots SET job_title = $1 WHERE id = $2`, nullable(str(in.JobTitle))) &&
		set("department", in.DepartmentID != nil, `UPDATE employee_snapshots SET department_id = $1::uuid, department = $2 WHERE id = $3`,
			uuidOrNil(in.DepartmentID), s.departmentName(tx, in.DepartmentID)) &&
		set("office", in.OfficeID != nil, `UPDATE employee_snapshots SET office_id = $1::uuid WHERE id = $2`, uuidOrNil(in.OfficeID)) &&
		set("manager", in.ManagerID != nil, `UPDATE employee_snapshots SET manager_external_id = $1 WHERE id = $2`, nullable(str(in.ManagerID))) &&
		set("join_date", in.JoinDate != nil, `UPDATE employee_snapshots SET join_date = $1 WHERE id = $2`, str(in.JoinDate)) &&
		set("employment_status", in.Status != nil, `UPDATE employee_snapshots SET employment_status = $1 WHERE id = $2`, str(in.Status)) &&
		set("work_email", in.Email != nil, `UPDATE employee_snapshots SET work_email = $1 WHERE id = $2`, nullable(str(in.Email))) &&
		set("ptkp_status", in.PTKP != nil, `UPDATE employee_snapshots SET ptkp_status = $1 WHERE id = $2`, str(in.PTKP)) &&
		set("is_active", in.IsActive != nil, `UPDATE employee_snapshots SET is_active = $1 WHERE id = $2`, in.IsActive) &&
		set("bpjs_tk", in.BPJSTK != nil, `UPDATE employee_snapshots SET bpjs_ketenagakerjaan_no = $1 WHERE id = $2`, nullable(str(in.BPJSTK))) &&
		set("bpjs_kes", in.BPJSKes != nil, `UPDATE employee_snapshots SET bpjs_kesehatan_no = $1 WHERE id = $2`, nullable(str(in.BPJSKes))) &&
		set("npwp", in.NPWP != nil, `UPDATE employee_snapshots SET npwp = $1 WHERE id = $2`, sealed(str(in.NPWP))) &&
		set("bank", in.BankName != nil || in.BankAccountNo != nil || in.BankHolder != nil,
			`UPDATE employee_snapshots SET bank_name = COALESCE($1, bank_name), bank_account_no = COALESCE($2, bank_account_no),
			 bank_account_holder = COALESCE($3, bank_account_holder) WHERE id = $4`,
			nullable(str(in.BankName)), sealed(str(in.BankAccountNo)), nullable(str(in.BankHolder)))
	if !ok {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	if err := setSupervisor(tx, claims.CompanyID, ext, in.ManagerID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan atasan")
		return
	}

	if in.BaseSalary != nil {
		effective := time.Now().Format("2006-01-02")
		if in.SalaryEffective != nil {
			effective = *in.SalaryEffective
		}
		var curSalary int64
		var curStart time.Time
		err := tx.QueryRow(`SELECT base_salary, effective_start_date FROM salary_structures
			WHERE company_id = $1 AND employee_external_id = $2 ORDER BY effective_start_date DESC LIMIT 1 FOR UPDATE`,
			claims.CompanyID, ext).Scan(&curSalary, &curStart)
		if err != nil && err != sql.ErrNoRows {
			writeError(w, http.StatusInternalServerError, "Gagal membaca gaji")
			return
		}
		if err == nil && curSalary != *in.BaseSalary {
			eff, _ := time.Parse("2006-01-02", effective)
			if !eff.After(curStart) {
				writeError(w, http.StatusConflict, "Tanggal efektif harus setelah perubahan gaji terakhir ("+curStart.Format("2006-01-02")+")")
				return
			}
			if _, err := tx.Exec(`UPDATE salary_structures SET effective_end_date = $1::date - 1, updated_at = CURRENT_TIMESTAMP
				WHERE company_id = $2 AND employee_external_id = $3 AND effective_end_date IS NULL`, effective, claims.CompanyID, ext); err != nil {
				writeError(w, http.StatusInternalServerError, "Gagal menutup gaji sebelumnya")
				return
			}
		}
		if err == sql.ErrNoRows || curSalary != *in.BaseSalary {
			if _, err := tx.Exec(`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
				VALUES (uuid_generate_v4(), $1, $2, $3, $4)`, claims.CompanyID, ext, *in.BaseSalary, effective); err != nil {
				writeError(w, http.StatusInternalServerError, "Gagal menyimpan gaji baru")
				return
			}
			changed = append(changed, "base_salary")
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_EMPLOYEE", "Employee", ext, map[string]interface{}{"fields": changed}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Data karyawan diperbarui"})
}

// ptkpInputError returns the Indonesian rejection for a PTKP status the rule tables cannot price, or "" when it is supported.
func ptkpInputError(status string) string {
	switch {
	case ptkpPattern.MatchString(status):
		return ""
	case ptkpKIPattern.MatchString(status):
		return "Status PTKP K/I (istri digabung) belum didukung karena angka PTKP resminya belum tersedia di aturan. Gunakan TK/0-3 atau K/0-3."
	}
	return "Status PTKP tidak valid"
}
