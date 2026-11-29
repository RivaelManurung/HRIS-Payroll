package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/contract"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const dateLayout = "2006-01-02"

func today() time.Time {
	return localDate(time.Now())
}

func parseOptionalDate(s string) (*time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

type contractView struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Type         string `json:"contract_type"`
	Number       string `json:"contract_number"`
	StartDate    string `json:"start_date"`
	EndDate      string `json:"end_date"`
	EndReason    string `json:"end_reason"`
	Notes        string `json:"notes"`
	State        string `json:"state"`
	DaysLeft     *int   `json:"days_left"`
}

const contractSelect = `
	SELECT c.id::text, c.employee_external_id,
	       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = c.company_id
	                 AND es.employee_external_id = c.employee_external_id AND es.period_id IS NULL), c.employee_external_id),
	       c.contract_type, COALESCE(c.contract_number, ''), c.start_date, c.end_date,
	       COALESCE(c.end_reason, ''), COALESCE(c.notes, '')
	FROM employment_contracts c`

func scanContract(row interface{ Scan(...interface{}) error }, now time.Time) (contractView, error) {
	var v contractView
	var start time.Time
	var end sql.NullTime
	if err := row.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.Type, &v.Number, &start, &end, &v.EndReason, &v.Notes); err != nil {
		return v, err
	}
	v.StartDate = start.Format(dateLayout)
	var endPtr *time.Time
	if end.Valid {
		e := end.Time
		endPtr = &e
		v.EndDate = e.Format(dateLayout)
	}
	switch {
	case start.After(now):
		v.State = "upcoming"
	case endPtr != nil && endPtr.Before(now):
		v.State = "ended"
	default:
		v.State = "active"
	}
	if days, ok := contract.DaysLeft(endPtr, now); ok && v.State != "ended" {
		v.DaysLeft = &days
	}
	return v, nil
}

func (s *Server) contractLimits(companyID string) (contract.Limits, int) {
	cfg := s.loadSettings(companyID)
	return contract.Limits{PKWTMaxMonths: int(num(cfg, "contract.pkwt_max_months")), ProbationMaxMonths: int(num(cfg, "contract.probation_max_months"))},
		int(num(cfg, "contract.expiry_warning_days"))
}

func (s *Server) HandleListContracts(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	_, warn := s.contractLimits(claims.CompanyID)
	query := contractSelect + ` WHERE c.company_id = $1`
	args := []interface{}{claims.CompanyID}
	if ext := r.URL.Query().Get("employee"); ext != "" {
		query += ` AND c.employee_external_id = $2`
		args = append(args, ext)
	}
	page := pageOf(r, 500)
	if !s.setTotal(w, r, page, query, args) {
		return
	}
	paged, pagedArgs := page.withPage(query, `c.start_date DESC`, args)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kontrak")
		return
	}
	defer rows.Close()

	now := today()
	filter := r.URL.Query().Get("state")
	items := []contractView{}
	expiring := 0
	for rows.Next() {
		v, err := scanContract(rows, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat kontrak")
			return
		}
		isExpiring := v.State == "active" && v.DaysLeft != nil && *v.DaysLeft <= warn
		if isExpiring {
			expiring++
		}
		switch filter {
		case "", "all":
		case "expiring":
			if !isExpiring {
				continue
			}
		default:
			if v.State != filter {
				continue
			}
		}
		items = append(items, v)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "expiring_count": expiring, "warning_days": warn})
}

func (s *Server) HandleGetContract(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	v, err := scanContract(s.DB.QueryRow(contractSelect+` WHERE c.id = $1::uuid AND c.company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID), today())
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Kontrak tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Kontrak tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) HandleCreateContract(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Type       string `json:"contract_type"`
		Number     string `json:"contract_number"`
		Start      string `json:"start_date"`
		End        string `json:"end_date"`
		Notes      string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	start, err := time.Parse(dateLayout, in.Start)
	end, endErr := parseOptionalDate(in.End)
	if err != nil || endErr != nil {
		writeError(w, http.StatusBadRequest, "Tanggal tidak valid")
		return
	}
	limits, _ := s.contractLimits(claims.CompanyID)
	if err := contract.Validate(contract.Type(in.Type), start, end, limits); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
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
		AND period_id IS NULL AND is_active FOR UPDATE`, claims.CompanyID, in.EmployeeID).Scan(&rowID); err != nil {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}

	rows, err := tx.Query(`SELECT start_date, end_date FROM employment_contracts WHERE company_id = $1 AND employee_external_id = $2`, claims.CompanyID, in.EmployeeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memeriksa kontrak")
		return
	}
	for rows.Next() {
		var s2 time.Time
		var e2 sql.NullTime
		if rows.Scan(&s2, &e2) != nil {
			continue
		}
		var existingEnd *time.Time
		if e2.Valid {
			t := e2.Time
			existingEnd = &t
		}
		if contract.Overlaps(start, end, s2, existingEnd) {
			rows.Close()
			writeError(w, http.StatusConflict, "Tanggal kontrak tumpang tindih dengan kontrak lain karyawan ini")
			return
		}
	}
	rows.Close()

	var id string
	if err := tx.QueryRow(`INSERT INTO employment_contracts (id, company_id, employee_external_id, contract_type, contract_number, start_date, end_date, notes, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, NULLIF($4, ''), $5, $6, NULLIF($7, ''), $8) RETURNING id::text`,
		claims.CompanyID, in.EmployeeID, in.Type, strings.TrimSpace(in.Number), start, end, strings.TrimSpace(in.Notes), claims.UserID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kontrak")
		return
	}
	// A contract in force today sets the employee's employment status.
	now := today()
	if !start.After(now) && (end == nil || !end.Before(now)) {
		if _, err := tx.Exec(`UPDATE employee_snapshots SET employment_status = $1 WHERE id = $2::uuid`, contract.EmploymentStatus(contract.Type(in.Type)), rowID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memperbarui status kerja")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kontrak")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_CONTRACT", "Contract", id, map[string]interface{}{"employee": in.EmployeeID, "type": in.Type}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Kontrak disimpan", "id": id})
}

func (s *Server) HandleEndContract(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		End    string `json:"end_date"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Reason) == "" {
		writeError(w, http.StatusBadRequest, "Tanggal berakhir dan alasan wajib diisi")
		return
	}
	end, err := time.Parse(dateLayout, in.End)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal berakhir tidak valid")
		return
	}
	res, err := s.DB.Exec(`UPDATE employment_contracts SET end_date = $1, end_reason = $2
		WHERE id = $3::uuid AND company_id = $4 AND start_date <= $1 AND (end_date IS NULL OR end_date > $1)`,
		end, strings.TrimSpace(in.Reason), chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Kontrak tidak ditemukan, atau tanggal berakhir tidak lebih awal dari tanggal berakhir saat ini")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "END_CONTRACT", "Contract", chi.URLParam(r, "id"), map[string]interface{}{"end": in.End}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kontrak diakhiri"})
}

type movementView struct {
	ID            string                 `json:"id"`
	EmployeeID    string                 `json:"employee_id"`
	EmployeeName  string                 `json:"employee_name"`
	Kind          string                 `json:"kind"`
	EffectiveDate string                 `json:"effective_date"`
	Changes       map[string]interface{} `json:"changes"`
	Notes         string                 `json:"notes"`
}

func (s *Server) HandleListMovements(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	query := `SELECT m.id::text, m.employee_external_id,
		COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = m.company_id
		          AND es.employee_external_id = m.employee_external_id AND es.period_id IS NULL), m.employee_external_id),
		m.kind, m.effective_date::text, m.changes, COALESCE(m.notes, '')
		FROM employee_movements m WHERE m.company_id = $1`
	args := []interface{}{claims.CompanyID}
	if ext := r.URL.Query().Get("employee"); ext != "" {
		query += ` AND m.employee_external_id = $2`
		args = append(args, ext)
	}
	page := pageOf(r, 300)
	if !s.setTotal(w, r, page, query, args) {
		return
	}
	paged, pagedArgs := page.withPage(query, `m.effective_date DESC, m.created_at DESC`, args)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat mutasi")
		return
	}
	defer rows.Close()
	items := []movementView{}
	for rows.Next() {
		var v movementView
		var raw []byte
		if rows.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.Kind, &v.EffectiveDate, &raw, &v.Notes) == nil {
			_ = json.Unmarshal(raw, &v.Changes)
			items = append(items, v)
		}
	}
	writeJSON(w, http.StatusOK, items)
}

// HandleCreateMovement records a job, department, office or manager change and applies it to the employee.
func (s *Server) HandleCreateMovement(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID   string  `json:"employee_external_id"`
		Kind         string  `json:"kind"`
		Effective    string  `json:"effective_date"`
		JobTitle     *string `json:"job_title"`
		DepartmentID *string `json:"department_id"`
		OfficeID     *string `json:"office_id"`
		ManagerID    *string `json:"manager_external_id"`
		Notes        string  `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	effective, err := time.Parse(dateLayout, in.Effective)
	if err != nil || effective.After(today()) {
		writeError(w, http.StatusBadRequest, "Tanggal efektif harus hari ini atau sebelumnya. Mutasi bertanggal mendatang belum didukung.")
		return
	}
	if in.Kind != "promotion" && in.Kind != "transfer" && in.Kind != "demotion" && in.Kind != "change" {
		writeError(w, http.StatusBadRequest, "Jenis mutasi tidak dikenal")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var rowID, title, dept, deptID, officeID, officeName, manager string
	err = tx.QueryRow(`SELECT e.id::text, COALESCE(e.job_title, ''), COALESCE(e.department, ''), COALESCE(e.department_id::text, ''),
		COALESCE(e.office_id::text, ''), COALESCE((SELECT o.name FROM offices o WHERE o.id = e.office_id), ''), COALESCE(e.manager_external_id, '')
		FROM employee_snapshots e WHERE e.company_id = $1 AND e.employee_external_id = $2 AND e.period_id IS NULL AND e.is_active FOR UPDATE OF e`,
		claims.CompanyID, in.EmployeeID).Scan(&rowID, &title, &dept, &deptID, &officeID, &officeName, &manager)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}

	changes := map[string]interface{}{}
	if in.JobTitle != nil && strings.TrimSpace(*in.JobTitle) != title {
		changes["job_title"] = map[string]string{"from": title, "to": strings.TrimSpace(*in.JobTitle)}
		if _, err := tx.Exec(`UPDATE employee_snapshots SET job_title = $1 WHERE id = $2::uuid`, strings.TrimSpace(*in.JobTitle), rowID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menerapkan mutasi")
			return
		}
	}
	if in.DepartmentID != nil && *in.DepartmentID != deptID {
		var name string
		if *in.DepartmentID != "" {
			if err := tx.QueryRow(`SELECT name FROM departments WHERE id = $1::uuid AND company_id = $2 AND is_active`, *in.DepartmentID, claims.CompanyID).Scan(&name); err != nil {
				writeError(w, http.StatusBadRequest, "Departemen tidak ditemukan atau nonaktif")
				return
			}
		}
		changes["department"] = map[string]string{"from": dept, "to": name}
		if _, err := tx.Exec(`UPDATE employee_snapshots SET department_id = $1::uuid, department = NULLIF($2, '') WHERE id = $3::uuid`, uuidOrNil(in.DepartmentID), name, rowID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menerapkan mutasi")
			return
		}
	}
	if in.OfficeID != nil && *in.OfficeID != officeID {
		var name string
		if *in.OfficeID != "" {
			if err := tx.QueryRow(`SELECT name FROM offices WHERE id = $1::uuid AND company_id = $2 AND is_active`, *in.OfficeID, claims.CompanyID).Scan(&name); err != nil {
				writeError(w, http.StatusBadRequest, "Kantor tidak ditemukan atau nonaktif")
				return
			}
		}
		changes["office"] = map[string]string{"from": officeName, "to": name}
		if _, err := tx.Exec(`UPDATE employee_snapshots SET office_id = $1::uuid WHERE id = $2::uuid`, uuidOrNil(in.OfficeID), rowID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menerapkan mutasi")
			return
		}
	}
	if in.ManagerID != nil && *in.ManagerID != manager {
		if *in.ManagerID == in.EmployeeID {
			writeError(w, http.StatusBadRequest, "Atasan tidak boleh diri sendiri")
			return
		}
		if *in.ManagerID != "" {
			var ok bool
			if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active)`,
				claims.CompanyID, *in.ManagerID), &ok); err != nil {
				internalError(w, r, err)
				return
			}
			if !ok {
				writeError(w, http.StatusBadRequest, "Atasan tidak ditemukan")
				return
			}
		}
		changes["manager"] = map[string]string{"from": manager, "to": *in.ManagerID}
		if _, err := tx.Exec(`UPDATE employee_snapshots SET manager_external_id = NULLIF($1, '') WHERE id = $2::uuid`, *in.ManagerID, rowID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menerapkan mutasi")
			return
		}
		if err := setSupervisor(tx, claims.CompanyID, in.EmployeeID, in.ManagerID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan atasan")
			return
		}
	}
	if len(changes) == 0 {
		writeError(w, http.StatusBadRequest, "Tidak ada perubahan dibandingkan data karyawan saat ini")
		return
	}

	encoded, _ := json.Marshal(changes)
	var id string
	if err := tx.QueryRow(`INSERT INTO employee_movements (id, company_id, employee_external_id, kind, effective_date, changes, notes, created_by)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5::jsonb, NULLIF($6, ''), $7) RETURNING id::text`,
		claims.CompanyID, in.EmployeeID, in.Kind, effective, string(encoded), strings.TrimSpace(in.Notes), claims.UserID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan mutasi")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan mutasi")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_MOVEMENT", "Employee", in.EmployeeID, map[string]interface{}{"kind": in.Kind, "fields": len(changes)}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Mutasi diterapkan", "id": id})
}
