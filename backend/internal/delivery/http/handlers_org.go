package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/org"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

const latestSalary = `COALESCE((SELECT s.base_salary FROM salary_structures s
	WHERE s.company_id = e.company_id AND s.employee_external_id = e.employee_external_id
	ORDER BY s.effective_start_date DESC LIMIT 1), 0)`

type departmentView struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	ParentID   string `json:"parent_id"`
	ParentName string `json:"parent_name"`
	HeadID     string `json:"head_external_id"`
	HeadName   string `json:"head_name"`
	IsActive   bool   `json:"is_active"`
	Headcount  int    `json:"headcount"`
	BaseSalary *int64 `json:"base_salary_total"`
}

func (s *Server) HandleListDepartments(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	showCost := principalFrom(r.Context()).Has(rbac.PayrollView)

	rows, err := s.DB.Query(`
		SELECT d.id::text, COALESCE(d.code, ''), d.name, COALESCE(d.parent_id::text, ''), COALESCE(p.name, ''),
		       COALESCE(d.head_external_id, ''),
		       COALESCE((SELECT h.name FROM employee_snapshots h WHERE h.company_id = d.company_id
		                 AND h.employee_external_id = d.head_external_id AND h.period_id IS NULL), ''),
		       d.is_active,
		       (SELECT COUNT(*) FROM employee_snapshots e WHERE e.department_id = d.id AND e.period_id IS NULL AND e.is_active),
		       (SELECT COALESCE(SUM(`+latestSalary+`), 0) FROM employee_snapshots e
		        WHERE e.department_id = d.id AND e.period_id IS NULL AND e.is_active)
		FROM departments d LEFT JOIN departments p ON p.id = d.parent_id
		WHERE d.company_id = $1 ORDER BY d.is_active DESC, d.name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat departemen")
		return
	}
	defer rows.Close()
	list := []departmentView{}
	for rows.Next() {
		var d departmentView
		var cost int64
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.ParentID, &d.ParentName, &d.HeadID, &d.HeadName, &d.IsActive, &d.Headcount, &cost); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat departemen")
			return
		}
		if showCost {
			d.BaseSalary = &cost
		}
		list = append(list, d)
	}
	writeJSON(w, http.StatusOK, list)
}

type departmentInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
	HeadID   string `json:"head_external_id"`
	IsActive *bool  `json:"is_active"`
}

func nullable(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.TrimSpace(s)
}

func (s *Server) validateDepartment(tx *sql.Tx, companyID, selfID string, in *departmentInput) (int, string) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 {
		return http.StatusBadRequest, "Nama departemen wajib diisi (maksimal 150 karakter)"
	}
	in.Code = org.NormalizeCode(in.Code)
	if len(in.Code) > 30 {
		return http.StatusBadRequest, "Kode departemen maksimal 30 karakter"
	}
	if in.ParentID != "" {
		parents := map[string]string{}
		rows, err := tx.Query(`SELECT id::text, COALESCE(parent_id::text, '') FROM departments WHERE company_id = $1`, companyID)
		if err != nil {
			return http.StatusInternalServerError, "Gagal memeriksa induk departemen"
		}
		for rows.Next() {
			var id, parent string
			if err := rows.Scan(&id, &parent); err != nil {
				rows.Close()
				return http.StatusInternalServerError, "Gagal memeriksa induk departemen"
			}
			parents[id] = parent
		}
		rows.Close()
		if rows.Err() != nil {
			return http.StatusInternalServerError, "Gagal memeriksa induk departemen"
		}
		if _, ok := parents[in.ParentID]; !ok {
			return http.StatusBadRequest, "Departemen induk tidak ditemukan"
		}
		if selfID != "" && org.WouldCreateCycle(parents, selfID, in.ParentID) {
			return http.StatusBadRequest, "Departemen induk tidak boleh membentuk siklus"
		}
	}
	if in.HeadID != "" {
		var ok bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1
			AND employee_external_id = $2 AND period_id IS NULL AND is_active)`, companyID, in.HeadID), &ok); err != nil {
			return http.StatusInternalServerError, "Gagal memeriksa kepala departemen"
		}
		if !ok {
			return http.StatusBadRequest, "Kepala departemen harus karyawan aktif"
		}
	}
	return 0, ""
}

func (s *Server) saveDepartment(w http.ResponseWriter, r *http.Request, id string) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in departmentInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	if id != "" {
		var exists bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM departments WHERE id = $1 AND company_id = $2)`, id, claims.CompanyID), &exists); err != nil {
			internalError(w, r, err)
			return
		}
		if !exists {
			writeError(w, http.StatusNotFound, "Departemen tidak ditemukan")
			return
		}
	}
	if code, msg := s.validateDepartment(tx, claims.CompanyID, id, &in); code != 0 {
		writeError(w, code, msg)
		return
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}

	action := "CREATE_DEPARTMENT"
	if id == "" {
		err = tx.QueryRow(`INSERT INTO departments (id, company_id, code, name, parent_id, head_external_id, is_active)
			VALUES (uuid_generate_v4(), $1, $2, $3, $4::uuid, $5, $6) RETURNING id::text`,
			claims.CompanyID, nullable(in.Code), in.Name, nullable(in.ParentID), nullable(in.HeadID), active).Scan(&id)
	} else {
		action = "UPDATE_DEPARTMENT"
		_, err = tx.Exec(`UPDATE departments SET code = $1, name = $2, parent_id = $3::uuid, head_external_id = $4,
			is_active = $5, updated_at = CURRENT_TIMESTAMP WHERE id = $6`,
			nullable(in.Code), in.Name, nullable(in.ParentID), nullable(in.HeadID), active, id)
		if err == nil {
			_, err = tx.Exec(`UPDATE employee_snapshots SET department = $1 WHERE department_id = $2 AND period_id IS NULL`, in.Name, id)
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama atau kode departemen sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan departemen")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan departemen")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, action, "Department", id, map[string]interface{}{"name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Departemen disimpan", "id": id})
}

func (s *Server) HandleCreateDepartment(w http.ResponseWriter, r *http.Request) {
	s.saveDepartment(w, r, "")
}
func (s *Server) HandleUpdateDepartment(w http.ResponseWriter, r *http.Request) {
	s.saveDepartment(w, r, chi.URLParam(r, "id"))
}

type officeView struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	City      string `json:"city"`
	Address   string `json:"address"`
	IsActive  bool   `json:"is_active"`
	Headcount int    `json:"headcount"`
}

func (s *Server) HandleListOffices(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT o.id::text, COALESCE(o.code, ''), o.name, COALESCE(o.city, ''), COALESCE(o.address, ''), o.is_active,
		       (SELECT COUNT(*) FROM employee_snapshots e WHERE e.office_id = o.id AND e.period_id IS NULL AND e.is_active)
		FROM offices o WHERE o.company_id = $1 ORDER BY o.is_active DESC, o.name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kantor")
		return
	}
	defer rows.Close()
	list := []officeView{}
	for rows.Next() {
		var o officeView
		if err := rows.Scan(&o.ID, &o.Code, &o.Name, &o.City, &o.Address, &o.IsActive, &o.Headcount); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat kantor")
			return
		}
		list = append(list, o)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) saveOffice(w http.ResponseWriter, r *http.Request, id string) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Code, Name, City, Address string
		IsActive                  *bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Code = org.NormalizeCode(in.Code)
	if in.Name == "" || len(in.Name) > 150 || len(in.Code) > 30 {
		writeError(w, http.StatusBadRequest, "Nama kantor wajib diisi dan kode maksimal 30 karakter")
		return
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}

	var err error
	action := "CREATE_OFFICE"
	if id == "" {
		err = s.DB.QueryRow(`INSERT INTO offices (id, company_id, code, name, city, address, is_active)
			VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6) RETURNING id::text`,
			claims.CompanyID, nullable(in.Code), in.Name, nullable(in.City), nullable(in.Address), active).Scan(&id)
	} else {
		action = "UPDATE_OFFICE"
		var res sql.Result
		res, err = s.DB.Exec(`UPDATE offices SET code = $1, name = $2, city = $3, address = $4, is_active = $5,
			updated_at = CURRENT_TIMESTAMP WHERE id = $6 AND company_id = $7`,
			nullable(in.Code), in.Name, nullable(in.City), nullable(in.Address), active, id, claims.CompanyID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Kantor tidak ditemukan")
				return
			}
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama atau kode kantor sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kantor")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, action, "Office", id, map[string]interface{}{"name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kantor disimpan", "id": id})
}

func (s *Server) HandleCreateOffice(w http.ResponseWriter, r *http.Request) { s.saveOffice(w, r, "") }
func (s *Server) HandleUpdateOffice(w http.ResponseWriter, r *http.Request) {
	s.saveOffice(w, r, chi.URLParam(r, "id"))
}
