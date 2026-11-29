package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sistem-payroll/backend/internal/domain/rbac"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/leave"
	"sistem-payroll/backend/internal/domain/loan"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/recruitment"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/exporter"
	"sistem-payroll/backend/internal/infrastructure/pdf"
	"sistem-payroll/backend/internal/infrastructure/security"
	"sistem-payroll/backend/internal/infrastructure/syncadapter"
)

type Server struct {
	DB *sql.DB
	// DemoPasswordLogin accepts the shared demo password for any account. It exists for local demos only and is off unless DEMO_PASSWORD_LOGIN=true.
	DemoPasswordLogin bool
	// TrustedProxies lists the peers whose X-Forwarded-For is believed (TRUSTED_PROXIES); empty means never.
	TrustedProxies []*net.IPNet
	// CORSOrigins is the browser origin allowlist (CORS_ALLOWED_ORIGINS).
	CORSOrigins  []string
	loginLimiter *attemptLimiter
	// Clock overrides the current time for attendance guards; nil means time.Now. Only tests set it.
	Clock func() time.Time
	// StorageDir is the private folder for attendance selfies (ATTENDANCE_STORAGE_DIR); it must never be served statically.
	StorageDir string
	// ClockAttemptsPerMinute caps clock attempts per employee; zero means the default of 10.
	ClockAttemptsPerMinute int
	clockLimiter           *attemptLimiter
}

func NewServer(db *sql.DB) *Server {
	return &Server{
		DB:             db,
		TrustedProxies: parseProxyList(os.Getenv("TRUSTED_PROXIES")),
		CORSOrigins:    corsOriginsFromEnv(),
		loginLimiter:   newAttemptLimiter(),
		StorageDir:     envOr("ATTENDANCE_STORAGE_DIR", "storage/attendance"),
		clockLimiter:   newWindowLimiter(time.Minute),
	}
}

// JSON Helper
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// --- AUTH HANDLERS ---

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	// Token is returned only to clients that ask for it (X-Client: api); browsers rely on the httpOnly cookie.
	Token              string      `json:"token,omitempty"`
	User               auth.Claims `json:"user"`
	Permissions        []string    `json:"permissions"`
	MustChangePassword bool        `json:"must_change_password"`
}

func (s *Server) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !decodeBody(w, r, &req) {
		return
	}
	identity := strings.ToLower(strings.TrimSpace(req.Email))
	ip := r.RemoteAddr
	pairKey, ipKey := "login:"+identity+"|"+ip, "login-ip:"+ip
	now := time.Now()
	wait := s.loginLimiter.retryAfter(pairKey, loginMaxFailures, now)
	if ipWait := s.loginLimiter.retryAfter(ipKey, loginIPMaxFailures, now); ipWait > wait {
		wait = ipWait
	}
	if wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "Terlalu banyak percobaan masuk. Coba lagi beberapa menit lagi.")
		return
	}
	failLogin := func() {
		s.loginLimiter.fail(pairKey, time.Now())
		s.loginLimiter.fail(ipKey, time.Now())
		writeError(w, http.StatusUnauthorized, "Email atau kata sandi tidak valid")
	}

	var user struct {
		ID                 string
		CompanyID          string
		EmployeeExternalID sql.NullString
		Email              string
		PasswordHash       string
		RoleName           string
		Name               string
		IsActive           bool
	}

	err := s.DB.QueryRow(`
		SELECT u.id, u.company_id, u.employee_external_id, u.email, u.password_hash, r.name, u.name, u.is_active
		FROM users u
		JOIN roles r ON u.role_id = r.id
		WHERE LOWER(u.email) = LOWER($1)
	`, req.Email).Scan(
		&user.ID, &user.CompanyID, &user.EmployeeExternalID, &user.Email,
		&user.PasswordHash, &user.RoleName, &user.Name, &user.IsActive,
	)

	if err != nil || !user.IsActive {
		// Equalise timing so response time does not reveal which emails exist.
		auth.CheckPasswordHash(req.Password, auth.DummyHash())
		failLogin()
		return
	}

	isValidPassword := auth.CheckPasswordHash(req.Password, user.PasswordHash) || (s.DemoPasswordLogin && req.Password == "password123")
	if !isValidPassword {
		RecordAuditLog(s.DB, user.ID, "LOGIN_FAILED", "User", user.ID, nil, ip)
		failLogin()
		return
	}
	s.loginLimiter.reset(pairKey)
	RecordAuditLog(s.DB, user.ID, "LOGIN_OK", "User", user.ID, nil, ip)

	empExt := ""
	if user.EmployeeExternalID.Valid {
		empExt = user.EmployeeExternalID.String
	}

	token, err := auth.GenerateToken(user.ID, user.CompanyID, empExt, user.Email, user.RoleName, user.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat token autentikasi")
		return
	}

	principal, err := s.loadPrincipal(user.ID, user.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat hak akses")
		return
	}

	setSessionCookie(w, token)
	resp := LoginResponse{
		MustChangePassword: principal.MustChangePassword,
		Permissions:        principal.List(),
		User: auth.Claims{
			UserID:             user.ID,
			CompanyID:          user.CompanyID,
			EmployeeExternalID: empExt,
			Email:              user.Email,
			Role:               user.RoleName,
			Name:               user.Name,
		},
	}
	if wantsTokenInBody(r) {
		resp.Token = token
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) HandleGetMe(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":              claims.UserID,
		"company_id":           claims.CompanyID,
		"employee_external_id": claims.EmployeeExternalID,
		"email":                claims.Email,
		"name":                 claims.Name,
		"role":                 claims.Role,
		"permissions":          principalFrom(r.Context()).List(),
		"must_change_password": principalFrom(r.Context()).MustChangePassword,
	})
}

// --- EMPLOYEE SYNC HANDLERS ---

func (s *Server) HandleSyncUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil && isBodyTooLarge(err) {
		writeError(w, http.StatusRequestEntityTooLarge, "Ukuran berkas melebihi batas")
		return
	}
	file, handler, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "File CSV/Excel wajib diunggah")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca isi file")
		return
	}

	ext := strings.ToLower(filepath.Ext(handler.Filename))
	adapter := syncadapter.CsvEmployeeSource{Data: data, Ext: ext}

	records, validationErrors, err := adapter.FetchEmployees()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Load existing employees for diff
	existingRows, err := s.DB.Query(`
		SELECT employee_external_id, name, COALESCE(job_title, ''), COALESCE(department, ''), manager_external_id, join_date, employment_status, COALESCE(work_email, ''), ptkp_status
		FROM employee_snapshots
		WHERE period_id IS NULL
	`)
	var existingList []syncadapter.EmployeeRecord
	if err == nil {
		defer existingRows.Close()
		for existingRows.Next() {
			var rec syncadapter.EmployeeRecord
			var joinDate time.Time
			var mgr sql.NullString
			if err := existingRows.Scan(&rec.EmployeeExternalID, &rec.Name, &rec.JobTitle, &rec.Department, &mgr, &joinDate, &rec.EmploymentStatus, &rec.WorkEmail, &rec.PTKPStatus); err != nil {
				internalError(w, r, err)
				return
			}
			rec.JoinDate = joinDate.Format("2006-01-02")
			if mgr.Valid {
				rec.ManagerExternalID = mgr.String
			}
			existingList = append(existingList, rec)
		}
	}

	diff := syncadapter.GenerateDiff(existingList, records)
	diff.ValidationErrors = validationErrors

	writeJSON(w, http.StatusOK, map[string]any{
		"diff":    diff,
		"records": records,
	})
}

func (s *Server) HandleSyncConfirm(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	var payload struct {
		Records []syncadapter.EmployeeRecord `json:"records"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid records payload")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi database")
		return
	}
	defer tx.Rollback()

	companyID := claims.CompanyID

	for _, rec := range payload.Records {
		encBank, _ := security.Encrypt(rec.BankAccountNo)
		encNPWP, _ := security.Encrypt(rec.NPWP)

		// Insert or update employee snapshot pool
		_, err = tx.Exec(`
			INSERT INTO employee_snapshots (
				id, company_id, period_id, employee_external_id, name, job_title, department,
				manager_external_id, join_date, employment_status, work_email, npwp, ptkp_status,
				bpjs_ketenagakerjaan_no, bpjs_kesehatan_no, bank_name, bank_account_no, bank_account_holder, is_active
			) VALUES (
				uuid_generate_v4(), $1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, TRUE
			)
			ON CONFLICT DO NOTHING
		`, companyID, rec.EmployeeExternalID, rec.Name, rec.JobTitle, rec.Department,
			rec.ManagerExternalID, rec.JoinDate, rec.EmploymentStatus, rec.WorkEmail,
			encNPWP, rec.PTKPStatus, rec.BPJSKetenagakerjaanNo, rec.BPJSKesehatanNo,
			rec.BankName, encBank, rec.BankAccountHolder)

		if err != nil {
			internalError(w, r, err)
			return
		}

		// Update base salary structure if provided
		if rec.BaseSalary > 0 {
			if _, err := tx.Exec(`
				INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
				VALUES (uuid_generate_v4(), $1, $2, $3, CURRENT_DATE)
			`, companyID, rec.EmployeeExternalID, rec.BaseSalary); err != nil {
				internalError(w, r, err)
				return
			}
		}
	}

	// Departments named in the file become real departments and employees are linked to them.
	if _, err := tx.Exec(`INSERT INTO departments (company_id, name)
		SELECT DISTINCT company_id, department FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL AND department IS NOT NULL AND department <> ''
		ON CONFLICT (company_id, name) DO NOTHING`, companyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menautkan departemen")
		return
	}
	if _, err := tx.Exec(`UPDATE employee_snapshots e SET department_id = d.id FROM departments d
		WHERE d.company_id = e.company_id AND d.name = e.department AND e.company_id = $1
		AND e.period_id IS NULL AND e.department_id IS NULL`, companyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menautkan departemen")
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyelesaikan commit sinkronisasi")
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "SYNC_EMPLOYEES_CONFIRMED", "EmployeeSnapshot", "ALL", map[string]int{"synced_count": len(payload.Records)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Sinkronisasi data karyawan berhasil disimpan"})
}

func (s *Server) HandleListEmployees(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	listQuery := `
		SELECT id, employee_external_id, name, COALESCE(job_title, ''), COALESCE(department, ''), manager_external_id, join_date, employment_status, COALESCE(work_email, ''), ptkp_status, COALESCE(is_active, TRUE)
		FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL`
	listArgs := []interface{}{claims.CompanyID}
	page := pageOf(r, maxPageLimit)
	if !s.setTotal(w, r, page, listQuery, listArgs) {
		return
	}
	paged, pagedArgs := page.withPage(listQuery, `name ASC, id`, listArgs)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id, extID, name, title, dept, empStatus, email, ptkp string
		var mgr sql.NullString
		var joinDate time.Time
		var isActive bool

		if err := rows.Scan(&id, &extID, &name, &title, &dept, &mgr, &joinDate, &empStatus, &email, &ptkp, &isActive); err != nil {
			internalError(w, r, err)
			return
		}
		list = append(list, map[string]any{
			"id":                   id,
			"employee_external_id": extID,
			"name":                 name,
			"job_title":            title,
			"department":           dept,
			"manager_external_id":  mgr.String,
			"join_date":            joinDate.Format("2006-01-02"),
			"employment_status":    empStatus,
			"work_email":           email,
			"ptkp_status":          ptkp,
			"is_active":            isActive,
		})
	}

	writeJSON(w, http.StatusOK, list)
}

// --- PAYROLL PROCESSING HANDLERS ---

func (s *Server) HandleListPeriods(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	rows, err := s.DB.Query(`
		SELECT payroll_periods.id, name, year, month, start_date, end_date, status, locked_at, created_at, COALESCE(return_note, ''),
		       t.gross, t.net
		FROM payroll_periods
		LEFT JOIN LATERAL (
		    SELECT COALESCE(SUM(pi.gross_income), 0)::bigint AS gross, COALESCE(SUM(pi.net_income), 0)::bigint AS net
		    FROM payroll_items pi
		    WHERE pi.run_id = (SELECT pr.id FROM payroll_runs pr WHERE pr.period_id = payroll_periods.id ORDER BY pr.run_at DESC LIMIT 1)
		) t ON TRUE
		WHERE company_id = $1
		ORDER BY year DESC, month DESC
	`, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id, name, status, returnNote string
		var year, month int
		var totalGross, totalNet int64
		var start, end, created time.Time
		var lockedAt sql.NullTime

		if err := rows.Scan(&id, &name, &year, &month, &start, &end, &status, &lockedAt, &created, &returnNote, &totalGross, &totalNet); err != nil {
			internalError(w, r, err)
			return
		}
		list = append(list, map[string]any{
			"id":          id,
			"name":        name,
			"year":        year,
			"month":       month,
			"start_date":  start.Format("2006-01-02"),
			"end_date":    end.Format("2006-01-02"),
			"status":      status,
			"return_note": returnNote,
			"total_gross": totalGross,
			"total_net":   totalNet,
			"locked_at":   lockedAt.Time,
			"created_at":  created,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandleCreatePeriod(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	var req struct {
		Name      string `json:"name"`
		Year      int    `json:"year"`
		Month     int    `json:"month"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	name, start, end, msg := validatePeriodRequest(req.Name, req.Year, req.Month, req.StartDate, req.EndDate)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	var periodID string
	err := s.DB.QueryRow(`
		INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, 'draft')
		RETURNING id
	`, claims.CompanyID, name, req.Year, req.Month, start, end).Scan(&periodID)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			writeError(w, http.StatusConflict, "Periode untuk bulan dan tahun tersebut sudah ada")
			return
		}
		internalError(w, r, err)
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "CREATE_PAYROLL_PERIOD", "PayrollPeriod", periodID, req, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"id": periodID, "message": "Periode payroll baru berhasil dibuka"})
}

type calcEmployee struct {
	id       string
	extID    string
	name     string
	ptkp     string
	npwp     sql.NullString
	joinDate time.Time
}

// loadPeriodEmployees returns one snapshot per employee even for a period corrupted by the old duplicate-snapshot bug.
func loadPeriodEmployees(tx *sql.Tx, periodID string) ([]calcEmployee, error) {
	rows, err := tx.Query(`
		SELECT DISTINCT ON (employee_external_id) id, employee_external_id, name, ptkp_status, npwp, join_date
		FROM employee_snapshots
		WHERE period_id = $1
		ORDER BY employee_external_id, created_at
	`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var employees []calcEmployee
	for rows.Next() {
		var e calcEmployee
		if err := rows.Scan(&e.id, &e.extID, &e.name, &e.ptkp, &e.npwp, &e.joinDate); err != nil {
			return nil, err
		}
		employees = append(employees, e)
	}
	return employees, rows.Err()
}

// splitVariableInputs folds an employee's period inputs into the buckets the engine takes.
func splitVariableInputs(list []variableInput) (overtime, bonus, kpiBonus, loanDed, unpaid, otherDed, reimb int64) {
	for _, in := range list {
		switch in.Code {
		case "OVERTIME":
			overtime += in.Amount
		case "THR", "BONUS":
			bonus += in.Amount
		case "BONUS_KPI":
			kpiBonus += in.Amount
		case "DED_LOAN":
			loanDed += in.Amount
		case "DED_UNPAID_LEAVE":
			unpaid += in.Amount
		case "REIMBURSEMENT":
			reimb += in.Amount
		default:
			otherDed += in.Amount
		}
	}
	return
}

// Hard ceilings on list endpoints that return a bare array; exports are deliberately not capped because a truncated
// bank or tax file would be silently wrong.
const (
	maxPortalPayslips  = 240
	maxPeriodItems     = 5000
	payrollItemColumns = 18
)

// insertPayrollItems writes every item in multi-row statements and then one payslip per item in a single statement.
func insertPayrollItems(tx *sql.Tx, runID string, items [][]any) error {
	const chunk = 200
	for start := 0; start < len(items); start += chunk {
		end := start + chunk
		if end > len(items) {
			end = len(items)
		}
		var sb strings.Builder
		sb.WriteString(`INSERT INTO payroll_items (
			id, run_id, employee_snapshot_id, base_salary, fixed_allowances, variable_allowances,
			overtime_amount, bonus_amount, kpi_bonus_amount, gross_income, bpjs_employee,
			bpjs_employer, pph21_amount, loan_deduction, unpaid_leave_deduction, other_deductions,
			non_taxable_reimbursement, net_income, result_snapshot) VALUES `)
		args := make([]any, 0, (end-start)*payrollItemColumns)
		for i, row := range items[start:end] {
			if i > 0 {
				sb.WriteString(", ")
			}
			base := i * payrollItemColumns
			sb.WriteString("(uuid_generate_v4(), $" + strconv.Itoa(base+1))
			for c := 2; c <= payrollItemColumns; c++ {
				sb.WriteString(", $" + strconv.Itoa(base+c))
			}
			sb.WriteString(")")
			args = append(args, row...)
		}
		if _, err := tx.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`
		INSERT INTO payslips (id, payroll_item_id, file_path, published_at, view_status)
		SELECT uuid_generate_v4(), pi.id, '/storage/payslips/' || pi.id || '.pdf', NULL, 'unseen'
		FROM payroll_items pi WHERE pi.run_id = $1`, runID)
	return err
}

// HandleCalculatePayroll runs inside one transaction from the first read to the audit row: every input is read once
// per period on that transaction, so a concurrent change cannot split a run and a failed read never becomes a zero.
func (s *Server) HandleCalculatePayroll(w http.ResponseWriter, r *http.Request) {
	periodID := chi.URLParam(r, "id")
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var periodName, periodStatus string
	var periodYear, periodMonth int
	var apStart, apEnd time.Time
	err = tx.QueryRow(`
		SELECT name, status, year, month, start_date, end_date FROM payroll_periods WHERE id = $1 AND company_id = $2 FOR UPDATE
	`, periodID, claims.CompanyID).Scan(&periodName, &periodStatus, &periodYear, &periodMonth, &apStart, &apEnd)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !payroll.CanTransition(payroll.PeriodStatus(periodStatus), payroll.StatusCalculated) {
		writeError(w, http.StatusConflict, "Periode sudah dikunci dan tidak dapat dihitung ulang")
		return
	}

	var recalc struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&recalc)
	if payroll.RecalculationNeedsReason(payroll.PeriodStatus(periodStatus)) {
		if err := recruitment.ValidReason(recalc.Reason); err != nil {
			writeError(w, http.StatusBadRequest, "Menghitung ulang periode yang sudah direview atau disetujui membatalkan persetujuan. "+err.Error())
			return
		}
	}

	rules, err := loadRulesBundleOn(tx, claims.CompanyID, apEnd)
	if err != nil {
		rulesError(w, r, err)
		return
	}
	allowances, err := loadAllowancesOn(tx, claims.CompanyID, apEnd)
	if err != nil {
		internalError(w, r, err)
		return
	}
	settingsCfg := rules.Settings
	absenceEnabled, _ := settingsCfg["attendance.absence_deduction_enabled"].(bool)
	loanCapPercent := num(settingsCfg, "loan.max_deduction_percent")
	loanCredits, err := loadOpenLoanCredits(tx, claims.CompanyID, apStart)
	if err != nil {
		internalError(w, r, err)
		return
	}
	integration := attendanceIntegrationOn(settingsCfg)
	if absenceEnabled || integration {
		for year := apStart.Year(); year <= apEnd.Year(); year++ {
			n, err := holidayCountForYear(tx, claims.CompanyID, year)
			if err != nil {
				internalError(w, r, err)
				return
			}
			if n == 0 && !absenceEnabled {
				writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Kalender libur tahun %d belum diisi. Aturan payroll absensi akan menghitung hari libur sebagai hari kerja. Isi kalender di menu Kehadiran > Kalender libur, atau matikan pengaturan Absensi memengaruhi payroll.", year))
				return
			}
			if n == 0 {
				writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Kalender libur tahun %d belum diisi. Potongan tidak hadir akan menganggap semua hari libur sebagai alpa. Isi kalender di menu Kehadiran > Kalender libur, atau matikan potongan tidak hadir.", year))
				return
			}
		}
	}

	// Snapshot every active employee into this period once. Recalculating must reuse the snapshot, never add another copy:
	// a second copy would make the employee appear twice in the run and double their pay.
	if _, err := tx.Exec(`
		INSERT INTO employee_snapshots (
			id, company_id, period_id, employee_external_id, name, job_title, department,
			manager_external_id, join_date, employment_status, work_email, npwp, ptkp_status,
			bpjs_ketenagakerjaan_no, bpjs_kesehatan_no, bank_name, bank_account_no, bank_account_holder, is_active
		)
		SELECT
			uuid_generate_v4(), src.company_id, $1, src.employee_external_id, src.name, src.job_title, src.department,
			src.manager_external_id, src.join_date, src.employment_status, src.work_email, src.npwp, src.ptkp_status,
			src.bpjs_ketenagakerjaan_no, src.bpjs_kesehatan_no, src.bank_name, src.bank_account_no, src.bank_account_holder, src.is_active
		FROM employee_snapshots src
		WHERE src.company_id = $2 AND src.period_id IS NULL AND src.is_active = TRUE
		ON CONFLICT DO NOTHING
	`, periodID, claims.CompanyID); err != nil {
		internalError(w, r, err)
		return
	}

	employees, err := loadPeriodEmployees(tx, periodID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	names := make(map[string]string, len(employees))
	for _, e := range employees {
		names[e.extID] = e.name
	}
	salaries, missing, err := salariesAt(tx, claims.CompanyID, apEnd, names)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(missing) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "Perhitungan dibatalkan: karyawan aktif berikut belum memiliki struktur gaji yang berlaku pada akhir periode: "+strings.Join(missing, ", ")+". Lengkapi gaji pokok lalu hitung ulang.")
		return
	}
	if periodMonth == 12 {
		if open, err := unfinishedEarlierPeriods(tx, claims.CompanyID, periodYear); err != nil {
			internalError(w, r, err)
			return
		} else if len(open) > 0 {
			writeError(w, http.StatusConflict, "Rekonsiliasi PPh 21 Desember membutuhkan semua periode sebelumnya terkunci atau dibayar. Belum final: "+strings.Join(open, ", "))
			return
		}
	}

	inputs, err := loadPeriodInputs(tx, periodWindow{CompanyID: claims.CompanyID, PeriodID: periodID, Start: apStart, End: apEnd, Year: periodYear, Month: periodMonth, Now: s.now()}, settingsCfg, absenceEnabled)
	if err != nil {
		internalError(w, r, err)
		return
	}

	// Recalculation replaces the previous run; payslips are unpublished until the period is locked.
	if _, err := tx.Exec(`DELETE FROM payroll_runs WHERE period_id = $1`, periodID); err != nil {
		internalError(w, r, err)
		return
	}
	var runID string
	if err := tx.QueryRow(`
		INSERT INTO payroll_runs (id, period_id, run_at)
		VALUES (uuid_generate_v4(), $1, clock_timestamp())
		RETURNING id
	`, periodID).Scan(&runID); err != nil {
		internalError(w, r, err)
		return
	}

	var totalGross, totalNet, totalTax, totalBpjsEmp, totalBpjsEmpr int64
	rows := make([][]any, 0, len(employees))
	isDec := periodMonth == 12

	for _, emp := range employees {
		overtimeAmt, bonusAmt, kpiBonusAmt, loanDed, unpaidAmt, otherDed, reimbAmt := splitVariableInputs(inputs.Variable[emp.extID])
		earn, deduct := payroll.SumAdjustments(inputs.Adjustments[emp.extID])
		bonusAmt += earn
		otherDed += deduct
		unpaidDays := inputs.UnpaidLeave[emp.extID] + inputs.Absent[emp.extID]
		var attSnap *attendance.PayrollSnapshot
		if inputs.AttendanceOn {
			snap := attendance.BuildPayroll(inputs.AttendanceRules, inputs.Attendance[emp.extID], salaries[emp.extID],
				divisorOrDefault(rules.UnpaidLeaveDivisor), absenceEnabled)
			attSnap = &snap
			otherDed += snap.DeductionTotal
		}

		input := payroll.EmployeeInput{
			EmployeeExternalID:      emp.extID,
			Name:                    emp.name,
			PTKPStatus:              emp.ptkp,
			HasNPWP:                 emp.npwp.Valid && emp.npwp.String != "",
			Month:                   periodMonth,
			IsDecemberOrLeaver:      isDec,
			BaseSalary:              salaries[emp.extID],
			Allowances:              withAttendanceAllowance(allowances[emp.extID], attSnap),
			OvertimeAmount:          overtimeAmt,
			BonusAmount:             bonusAmt,
			KpiBonusAmount:          kpiBonusAmt,
			LoanDeduction:           loanDed,
			UnpaidLeaveDays:         unpaidDays,
			UnpaidLeaveAmount:       unpaidAmt,
			OtherDeductions:         otherDed,
			NonTaxableReimbursement: reimbAmt,
		}
		prev := inputs.Previous[emp.extID]
		if isDec {
			input.PreviousMonthsGross, input.PreviousMonthsTaxWithheld, input.PreviousMonthsDeductiblePension = prev.Gross, prev.Tax, prev.Pension
		}

		res, err := payroll.Calculate(input, rules)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if loanDed > 0 {
			capped := loan.CapDeduction(loanDed, res.GrossIncome, res.OtherDeductions, res.NetIncome+res.LoanDeduction, loanCapPercent)
			if capped != loanDed {
				input.LoanDeduction = capped
				if res, err = payroll.Calculate(input, rules); err != nil {
					writeError(w, http.StatusUnprocessableEntity, err.Error())
					return
				}
			}
		}
		payroll.ApplyLoanCredit(&res, loanCredits[emp.extID])
		res.Attendance = attSnap
		if isDec && prev.Months < 11 {
			res.Anomalies = append(res.Anomalies, payroll.AnomalyFlag{
				Code:        "DECEMBER_PARTIAL_HISTORY",
				Severity:    "warning",
				Description: fmt.Sprintf("Rekonsiliasi Desember hanya memakai %d bulan sebelumnya (seharusnya 11). Periksa riwayat gaji dan pajak karyawan ini.", prev.Months),
			})
		}

		resBytes, err := json.Marshal(res)
		if err != nil {
			internalError(w, r, err)
			return
		}
		rows = append(rows, []any{
			runID, emp.id, res.BaseSalary, res.FixedAllowancesTotal, res.VariableAllowancesTotal,
			res.OvertimeAmount, res.BonusAmount, res.KpiBonusAmount, res.GrossIncome,
			res.BPJSResult.TotalEmployeeDeduction, res.BPJSResult.TotalEmployerContribution,
			res.TaxResult.TaxAmount, res.LoanDeduction, res.UnpaidLeaveDeduction,
			res.OtherDeductions, res.NonTaxableReimbursement, res.NetIncome, resBytes,
		})
		totalGross += res.GrossIncome
		totalNet += res.NetIncome
		totalTax += res.TaxResult.TaxAmount
		totalBpjsEmp += res.BPJSResult.TotalEmployeeDeduction
		totalBpjsEmpr += res.BPJSResult.TotalEmployerContribution
	}

	if err := insertPayrollItems(tx, runID, rows); err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := tx.Exec(`
		UPDATE payroll_runs
		SET total_gross = $1, total_net = $2, total_pph21 = $3, total_bpjs_employee = $4, total_bpjs_employer = $5
		WHERE id = $6
	`, totalGross, totalNet, totalTax, totalBpjsEmp, totalBpjsEmpr, runID); err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := tx.Exec(`UPDATE payroll_periods SET status = 'calculated', reviewed_at = NULL, reviewed_by = NULL, approved_at = NULL, approved_by = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = $1 AND status IN ('draft','calculated','reviewed','approved')`, periodID); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CALCULATE_PAYROLL", "PayrollPeriod", periodID, map[string]any{
		"previous_status": periodStatus,
		"reason":          strings.TrimSpace(recalc.Reason),
		"run_id":          runID,
		"total_gross":     totalGross,
		"total_net":       totalNet,
		"count":           len(employees),
	}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perhitungan payroll")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message":     "Perhitungan payroll selesai",
		"run_id":      runID,
		"total_gross": totalGross,
		"total_net":   totalNet,
		"total_tax":   totalTax,
		"count":       len(employees),
	})
}

func (s *Server) HandleGetPeriodItems(w http.ResponseWriter, r *http.Request) {
	periodID, _, _, ok := s.periodGuard(w, r)
	if !ok {
		return
	}

	rows, err := s.DB.Query(`
		SELECT pi.id, es.employee_external_id, es.name, COALESCE(es.job_title, ''), COALESCE(es.department, ''),
		       pi.base_salary, pi.gross_income, pi.bpjs_employee, pi.pph21_amount,
		       pi.loan_deduction, pi.net_income, pi.result_snapshot
		FROM payroll_items pi
		JOIN employee_snapshots es ON pi.employee_snapshot_id = es.id
		JOIN payroll_runs pr ON pi.run_id = pr.id
		WHERE pr.id = (SELECT id FROM payroll_runs WHERE period_id = $1::uuid ORDER BY run_at DESC LIMIT 1)
		ORDER BY es.name ASC
		LIMIT $2
	`, periodID, maxPeriodItems)

	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var items []map[string]any
	for rows.Next() {
		var id, extID, name, title, dept string
		var base, gross, bpjsEmp, taxAmt, loanDed, net int64
		var snapBytes []byte

		if err := rows.Scan(&id, &extID, &name, &title, &dept, &base, &gross, &bpjsEmp, &taxAmt, &loanDed, &net, &snapBytes); err != nil {
			internalError(w, r, err)
			return
		}

		var calc payroll.CalculationResult
		_ = json.Unmarshal(snapBytes, &calc)

		items = append(items, map[string]any{
			"id":                   id,
			"employee_external_id": extID,
			"name":                 name,
			"job_title":            title,
			"department":           dept,
			"base_salary":          base,
			"gross_income":         gross,
			"bpjs_employee":        bpjsEmp,
			"pph21_amount":         taxAmt,
			"loan_deduction":       loanDed,
			"net_income":           net,
			"anomalies":            calc.Anomalies,
		})
	}

	writeJSON(w, http.StatusOK, items)
}

func (s *Server) HandleExportBankCSV(w http.ResponseWriter, r *http.Request) {
	periodID, _, status, ok := s.periodGuard(w, r)
	if !ok {
		return
	}
	if !moneyExportStatuses[status] {
		writeError(w, http.StatusConflict, "Berkas transfer bank hanya tersedia setelah payroll disetujui (status saat ini: "+status+")")
		return
	}
	claims := claimsOf(r)
	bankType := r.URL.Query().Get("bank") // BCA, MANDIRI, or GENERIC

	rows, err := s.DB.Query(`
		SELECT es.employee_external_id, es.name, COALESCE(es.bank_name, ''), es.bank_account_no, COALESCE(es.bank_account_holder, ''), pi.net_income
		FROM payroll_items pi
		JOIN employee_snapshots es ON pi.employee_snapshot_id = es.id
		JOIN payroll_runs pr ON pi.run_id = pr.id
		WHERE pr.period_id = $1::uuid
	`, periodID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var items []exporter.BankTransferItem
	for rows.Next() {
		var extID, name, bankName, holder string
		var encAccount sql.NullString
		var net int64
		if err := rows.Scan(&extID, &name, &bankName, &encAccount, &holder, &net); err != nil {
			internalError(w, r, err)
			return
		}

		accNo := ""
		if encAccount.Valid {
			accNo, _ = security.Decrypt(encAccount.String)
			if accNo == "" {
				accNo = encAccount.String
			}
		}

		items = append(items, exporter.BankTransferItem{
			EmployeeExternalID: extID,
			EmployeeName:       csvSafe(name),
			BankName:           csvSafe(bankName),
			AccountNumber:      accNo,
			AccountHolder:      csvSafe(holder),
			Amount:             net,
			Description:        "Gaji Payroll",
		})
	}

	var negative []string
	for _, it := range items {
		if it.Amount < 0 {
			negative = append(negative, it.EmployeeName+" ("+it.EmployeeExternalID+")")
		}
	}
	if len(negative) > 0 {
		writeError(w, http.StatusConflict, "Berkas transfer tidak dapat dibuat: gaji bersih negatif pada "+strings.Join(negative, ", "))
		return
	}

	debitAccount, _ := s.loadSettings(claims.CompanyID)["payroll.bank_debit_account"].(string)
	csvData, err := exporter.GenerateBankTransferCSV(bankType, debitAccount, items)
	if errors.Is(err, exporter.ErrDebitAccountMissing) {
		writeError(w, http.StatusConflict, "Berkas transfer Mandiri tidak dapat dibuat: rekening debit perusahaan belum diisi. Isi di Pengaturan, bagian Payroll, \"Rekening debit transfer gaji\".")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghasilkan file bank transfer")
		return
	}

	var total int64
	for _, it := range items {
		total += it.Amount
	}
	if err := RecordAuditLogTx(s.DB, claims.UserID, "EXPORT_BANK_CSV", "PayrollPeriod", periodID,
		map[string]any{"bank": bankType, "rows": len(items), "total_net": total}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=bank_transfer_%s_%s.csv", bankType, periodID))
	_, _ = w.Write(csvData)
}

func (s *Server) HandleExportJournalCSV(w http.ResponseWriter, r *http.Request) {
	periodID, _, status, ok := s.periodGuard(w, r)
	if !ok {
		return
	}
	if !moneyExportStatuses[status] {
		writeError(w, http.StatusConflict, "Jurnal akuntansi hanya tersedia setelah payroll disetujui (status saat ini: "+status+")")
		return
	}
	claims := claimsOf(r)

	// payroll_items is the source of truth; payroll_runs.total_* are only a cache of it.
	var summary exporter.JournalSummary
	var items int
	err := s.DB.QueryRow(`
		SELECT pp.name, COUNT(pi.id),
		       COALESCE(SUM(pi.base_salary), 0), COALESCE(SUM(pi.fixed_allowances), 0), COALESCE(SUM(pi.variable_allowances), 0),
		       COALESCE(SUM(pi.overtime_amount), 0), COALESCE(SUM(pi.bonus_amount + pi.kpi_bonus_amount), 0),
		       COALESCE(SUM(pi.bpjs_employer), 0), COALESCE(SUM(pi.pph21_amount), 0), COALESCE(SUM(pi.bpjs_employee), 0),
		       COALESCE(SUM(pi.loan_deduction), 0), COALESCE(SUM(pi.unpaid_leave_deduction), 0), COALESCE(SUM(pi.other_deductions), 0),
		       COALESCE(SUM(pi.non_taxable_reimbursement), 0), COALESCE(SUM(pi.net_income), 0),
		       COALESCE(SUM(COALESCE((pi.result_snapshot->>'non_taxable_allowances_total')::bigint, 0)), 0)
		FROM payroll_periods pp
		JOIN LATERAL (SELECT id FROM payroll_runs WHERE period_id = pp.id ORDER BY run_at DESC LIMIT 1) lr ON TRUE
		LEFT JOIN payroll_items pi ON pi.run_id = lr.id
		WHERE pp.id = $1::uuid AND pp.company_id = $2
		GROUP BY pp.name`, periodID, claims.CompanyID).Scan(
		&summary.PeriodName, &items,
		&summary.TotalBaseSalary, &summary.TotalFixedAllowances, &summary.TotalVariableAllowances,
		&summary.TotalOvertime, &summary.TotalBonusAndKPI,
		&summary.TotalEmployerBPJS, &summary.TotalPPh21, &summary.TotalEmployeeBPJS,
		&summary.TotalLoanDeductions, &summary.TotalUnpaidLeave, &summary.TotalOtherDeductions,
		&summary.TotalReimbursement, &summary.TotalNetPayable, &summary.TotalNonTaxableAllow)
	if err == sql.ErrNoRows || (err == nil && items == 0) {
		writeError(w, http.StatusNotFound, "Data payroll run tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}

	csvData, err := exporter.GenerateCondensedJournalCSV(summary)
	if errors.Is(err, exporter.ErrJournalUnbalanced) {
		writeError(w, http.StatusConflict, "Jurnal tidak dapat dibuat karena rincian gaji tidak sesuai dengan total transfer ("+err.Error()+"). Hitung ulang periode ini.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(s.DB, claims.UserID, "EXPORT_JOURNAL_CSV", "PayrollPeriod", periodID,
		map[string]any{"period": summary.PeriodName, "total_net": summary.TotalNetPayable, "employees": items}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=accounting_journal_"+periodID+".csv")
	_, _ = w.Write(csvData)
}

// --- PORTAL PAYSLIP HANDLERS ---

func (s *Server) HandlePortalMyPayslips(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	rows, err := s.DB.Query(`
		SELECT p.id, pp.name, pp.year, pp.month, pi.net_income, pi.gross_income, COALESCE(p.view_status, ''), p.published_at
		FROM payslips p
		JOIN payroll_items pi ON p.payroll_item_id = pi.id
		JOIN payroll_runs pr ON pi.run_id = pr.id
		JOIN payroll_periods pp ON pr.period_id = pp.id
		JOIN employee_snapshots es ON pi.employee_snapshot_id = es.id
		WHERE es.employee_external_id = $1 AND p.published_at IS NOT NULL
		ORDER BY pp.year DESC, pp.month DESC
		LIMIT $2
	`, claims.EmployeeExternalID, maxPortalPayslips)

	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id, name, status string
		var year, month int
		var net, gross int64
		var pubTime sql.NullTime

		if err := rows.Scan(&id, &name, &year, &month, &net, &gross, &status, &pubTime); err != nil {
			internalError(w, r, err)
			return
		}
		list = append(list, map[string]any{
			"id":           id,
			"period_name":  name,
			"year":         year,
			"month":        month,
			"net_income":   net,
			"gross_income": gross,
			"view_status":  status,
			"published_at": pubTime.Time,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandlePortalPayslipPDF(w http.ResponseWriter, r *http.Request) {
	payslipID := chi.URLParam(r, "id")
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	var (
		companyName string
		periodName  string
		empName     string
		empExtID    string
		jobTitle    string
		department  string
		ptkpStatus  string
		encNPWP     sql.NullString
		bankName    string
		encBankAcc  sql.NullString
		calcBytes   []byte
		publishedAt sql.NullTime
	)

	err := s.DB.QueryRow(`
		SELECT c.name, pp.name, es.name, es.employee_external_id, es.job_title, es.department,
		       es.ptkp_status, es.npwp, es.bank_name, es.bank_account_no, pi.result_snapshot, p.published_at
		FROM payslips p
		JOIN payroll_items pi ON p.payroll_item_id = pi.id
		JOIN payroll_runs pr ON pi.run_id = pr.id
		JOIN payroll_periods pp ON pr.period_id = pp.id
		JOIN employee_snapshots es ON pi.employee_snapshot_id = es.id
		JOIN companies c ON es.company_id = c.id
		WHERE p.id = $1::uuid AND pp.company_id = $2 AND es.company_id = $2
	`, payslipID, claims.CompanyID).Scan(
		&companyName, &periodName, &empName, &empExtID, &jobTitle, &department,
		&ptkpStatus, &encNPWP, &bankName, &encBankAcc, &calcBytes, &publishedAt,
	)

	if err != nil {
		writeError(w, http.StatusNotFound, "Slip gaji tidak ditemukan")
		return
	}

	// Security / Authorization Check:
	// Employee can ONLY view their own payslip
	isOwner := claims.EmployeeExternalID != "" && claims.EmployeeExternalID == empExtID
	isAdmin := principalFrom(r.Context()).Has(rbac.PayrollExport)

	if !isOwner && !isAdmin {
		writeError(w, http.StatusForbidden, "Akses ditolak: Anda tidak memiliki izin untuk melihat slip gaji karyawan lain")
		return
	}
	// Only payroll staff may preview a payslip HR has not published yet.
	if !isAdmin && !publishedAt.Valid {
		writeError(w, http.StatusNotFound, "Slip gaji tidak ditemukan")
		return
	}

	var calc payroll.CalculationResult
	_ = json.Unmarshal(calcBytes, &calc)

	npwp := "Belum Ada"
	if encNPWP.Valid {
		dec, _ := security.Decrypt(encNPWP.String)
		if dec != "" {
			npwp = dec
		} else {
			npwp = encNPWP.String
		}
	}

	bankAcc := ""
	if encBankAcc.Valid {
		dec, _ := security.Decrypt(encBankAcc.String)
		if dec != "" {
			bankAcc = dec
		} else {
			bankAcc = encBankAcc.String
		}
	}

	pdfData, err := pdf.GeneratePayslipPDF(pdf.PayslipData{
		CompanyName:   companyName,
		PeriodName:    periodName,
		PayDate:       time.Now().Format("02/01/2006"),
		EmployeeName:  empName,
		EmployeeID:    empExtID,
		JobTitle:      jobTitle,
		Department:    department,
		PTKPStatus:    ptkpStatus,
		NPWP:          npwp,
		BankName:      bankName,
		BankAccountNo: bankAcc,
		Calculation:   calc,
	})

	if err != nil {
		internalError(w, r, err)
		return
	}

	// Mark view status as viewed
	_, _ = s.DB.Exec(`UPDATE payslips SET view_status = 'viewed' WHERE id = $1`, payslipID)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=slip_gaji_%s_%s.pdf", empExtID, periodName))
	_, _ = w.Write(pdfData)
}

// --- LEAVE HANDLERS ---

func (s *Server) HandlePortalLeaveBalance(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	rows, err := s.DB.Query(`
		SELECT lt.id, lt.code, lt.name, COALESCE(SUM(lbl.amount), 0), COALESCE(lt.requires_attachment, FALSE), COALESCE(lt.half_day_allowed, FALSE),
		       lt.balance_mode, lt.allow_negative, lt.max_negative::float8
		FROM leave_types lt
		LEFT JOIN leave_balance_ledgers lbl ON lt.id = lbl.leave_type_id AND lbl.employee_external_id = $1
		WHERE lt.company_id = $2 AND lt.is_active
		GROUP BY lt.id, lt.code, lt.name, lt.requires_attachment, lt.half_day_allowed, lt.balance_mode, lt.allow_negative, lt.max_negative
	`, claims.EmployeeExternalID, claims.CompanyID)

	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var balances []map[string]any
	for rows.Next() {
		var typeID, code, name, mode string
		var balance, maxNeg float64
		var needsFile, halfDay, allowNeg bool
		if err := rows.Scan(&typeID, &code, &name, &balance, &needsFile, &halfDay, &mode, &allowNeg, &maxNeg); err != nil {
			internalError(w, r, err)
			return
		}
		balances = append(balances, map[string]any{
			"leave_type_id":       typeID,
			"code":                code,
			"name":                name,
			"balance":             balance,
			"requires_attachment": needsFile,
			"half_day_allowed":    halfDay,
			"balance_mode":        mode,
			"allow_negative":      allowNeg,
			"max_negative":        maxNeg,
		})
	}

	writeJSON(w, http.StatusOK, balances)
}

func (s *Server) HandlePortalSubmitLeave(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	var req struct {
		LeaveTypeID  string `json:"leave_type_id"`
		StartDate    string `json:"start_date"`
		EndDate      string `json:"end_date"`
		IsHalfDay    bool   `json:"is_half_day"`
		Reason       string `json:"reason"`
		AttachmentID string `json:"attachment_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request payload")
		return
	}

	start, err1 := time.Parse("2006-01-02", req.StartDate)
	end, err2 := time.Parse("2006-01-02", req.EndDate)
	if err1 != nil || err2 != nil || end.Before(start) {
		writeError(w, http.StatusBadRequest, "Format tanggal tidak valid")
		return
	}

	// Fetch holidays for working day counting
	holidayRows, err := s.DB.Query(`SELECT date FROM holidays WHERE is_active AND (company_id = $1 OR company_id IS NULL)`, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	holidays := make(map[string]bool)
	for holidayRows.Next() {
		var d time.Time
		if err := holidayRows.Scan(&d); err != nil {
			holidayRows.Close()
			internalError(w, r, err)
			return
		}
		holidays[d.Format("2006-01-02")] = true
	}
	holidayRows.Close()
	if err := holidayRows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	totalDays, err := leave.CountWorkingDays(start, end, req.IsHalfDay, holidays)
	if err != nil || totalDays <= 0 {
		writeError(w, http.StatusBadRequest, "Tanggal cuti tidak memiliki hari kerja aktif")
		return
	}

	// Check overlap
	existingRows, err := s.DB.Query(`
		SELECT id, start_date, end_date, status
		FROM leave_requests
		WHERE employee_external_id = $1 AND status IN ('pending', 'approved')
	`, claims.EmployeeExternalID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var existing []leave.Interval
	for existingRows.Next() {
		var item leave.Interval
		if err := existingRows.Scan(&item.ID, &item.StartDate, &item.EndDate, &item.Status); err != nil {
			existingRows.Close()
			internalError(w, r, err)
			return
		}
		existing = append(existing, item)
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	if hasOverlap, msg := leave.CheckOverlap(existing, start, end); hasOverlap {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	// Validate balance if paid leave
	var isPaid, typeActive, halfDayAllowed, needsAttachment, allowNegative bool
	var maxDays int
	var typeGender, balanceMode string
	var maxNegative float64
	if err := s.DB.QueryRow(`SELECT is_paid, is_active, COALESCE(max_consecutive_days, 365), half_day_allowed, COALESCE(gender_specific, 'all'), requires_attachment,
		allow_negative, max_negative::float8, balance_mode FROM leave_types WHERE id = $1 AND company_id = $2`,
		req.LeaveTypeID, claims.CompanyID).Scan(&isPaid, &typeActive, &maxDays, &halfDayAllowed, &typeGender, &needsAttachment, &allowNegative, &maxNegative, &balanceMode); err != nil || !typeActive {
		writeError(w, http.StatusBadRequest, "Jenis cuti tidak tersedia")
		return
	}
	if needsAttachment && req.AttachmentID == "" {
		writeError(w, http.StatusBadRequest, "Jenis cuti ini wajib disertai lampiran")
		return
	}
	if req.AttachmentID != "" {
		var mine bool
		if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM leave_attachments a WHERE a.id = $1::uuid AND a.company_id = $2 AND a.employee_external_id = $3
			AND NOT EXISTS (SELECT 1 FROM leave_requests lr WHERE lr.attachment_id = a.id))`, req.AttachmentID, claims.CompanyID, claims.EmployeeExternalID), &mine); err != nil {
			internalError(w, r, err)
			return
		}
		if !mine {
			writeError(w, http.StatusBadRequest, "Lampiran tidak ditemukan atau sudah dipakai pengajuan lain")
			return
		}
	}
	if req.IsHalfDay && !halfDayAllowed {
		writeError(w, http.StatusBadRequest, "Jenis cuti ini tidak dapat diambil setengah hari")
		return
	}
	if typeGender != "all" {
		var gender sql.NullString
		if err := scanOptional(s.DB.QueryRow(`SELECT gender FROM employee_profiles WHERE company_id = $1 AND employee_external_id = $2`, claims.CompanyID, claims.EmployeeExternalID), &gender); err != nil {
			internalError(w, r, err)
			return
		}
		if !gender.Valid {
			writeError(w, http.StatusBadRequest, "Jenis cuti ini bergantung pada jenis kelamin. Minta HR melengkapi profil Anda.")
			return
		}
		if gender.String != typeGender {
			writeError(w, http.StatusBadRequest, "Jenis cuti ini tidak berlaku untuk Anda")
			return
		}
	}
	if totalDays > float64(maxDays) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Jenis cuti ini maksimal %d hari berturut-turut", maxDays))
		return
	}

	policy := leave.BalancePolicy{IsPaid: isPaid, Mode: balanceMode, AllowNegative: allowNegative, MaxNegative: maxNegative}
	if policy.Tracks() {
		var currentBalance float64
		if err := scanOptional(s.DB.QueryRow(`
			SELECT COALESCE(SUM(amount), 0) FROM leave_balance_ledgers
			WHERE employee_external_id = $1 AND leave_type_id = $2
		`, claims.EmployeeExternalID, req.LeaveTypeID), &currentBalance); err != nil {
			internalError(w, r, err)
			return
		}

		if err := leave.CheckBalance(policy, currentBalance, totalDays); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	// Insert request
	var reqID string
	err = s.DB.QueryRow(`
		INSERT INTO leave_requests (
			id, company_id, employee_external_id, leave_type_id, start_date, end_date,
			is_half_day, total_days, reason, status, attachment_id
		) VALUES (
			uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7, $8, 'pending', NULLIF($9, '')::uuid
		) RETURNING id
	`, claims.CompanyID, claims.EmployeeExternalID, req.LeaveTypeID, req.StartDate, req.EndDate, req.IsHalfDay, totalDays, req.Reason, req.AttachmentID).Scan(&reqID)

	if err != nil {
		internalError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         reqID,
		"total_days": totalDays,
		"message":    "Pengajuan cuti berhasil dikirim untuk persetujuan",
	})
}

// --- KPI HANDLERS ---

func (s *Server) HandleListKpiCycles(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	listQuery := `
		SELECT id, name, period_type, year, status, created_at
		FROM kpi_cycles
		WHERE company_id = $1`
	listArgs := []interface{}{claims.CompanyID}
	page := pageOf(r, maxPageLimit)
	if !s.setTotal(w, r, page, listQuery, listArgs) {
		return
	}
	paged, pagedArgs := page.withPage(listQuery, `year DESC, created_at DESC, id`, listArgs)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id, name, pType, status string
		var year int
		var created time.Time
		if err := rows.Scan(&id, &name, &pType, &year, &status, &created); err != nil {
			internalError(w, r, err)
			return
		}
		list = append(list, map[string]any{
			"id":          id,
			"name":        name,
			"period_type": pType,
			"year":        year,
			"status":      status,
			"created_at":  created,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

// HandleGetPeriodItem returns the full calculation snapshot of one employee in a period.
func (s *Server) HandleGetPeriodItem(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var name, title, dept, ext, periodName, periodStatus string
	var snapshot []byte
	err := s.DB.QueryRow(`
		SELECT es.employee_external_id, es.name, COALESCE(es.job_title, ''), COALESCE(es.department, ''),
		       pp.name, pp.status, pi.result_snapshot
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pi.id = $1::uuid AND pp.id = $2::uuid AND pp.company_id = $3`,
		chi.URLParam(r, "itemId"), chi.URLParam(r, "id"), claims.CompanyID,
	).Scan(&ext, &name, &title, &dept, &periodName, &periodStatus, &snapshot)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Rincian gaji tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"employee_external_id": ext, "name": name, "job_title": title, "department": dept,
		"period": periodName, "period_status": periodStatus, "calculation": json.RawMessage(snapshot),
	})
}
