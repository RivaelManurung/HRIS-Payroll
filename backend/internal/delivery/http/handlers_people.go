package http

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/people"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

const peoplePageSize = 25

type personRow struct {
	ExternalID string `json:"employee_external_id"`
	Name       string `json:"name"`
	JobTitle   string `json:"job_title"`
	Department string `json:"department"`
	Status     string `json:"employment_status"`
	JoinDate   string `json:"join_date"`
	Email      string `json:"work_email"`
	IsActive   bool   `json:"is_active"`
}

func (s *Server) HandleListPeople(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	q := r.URL.Query()

	where := []string{"company_id = $1", "period_id IS NULL"}
	args := []interface{}{claims.CompanyID}
	add := func(cond string, v interface{}) {
		args = append(args, v)
		where = append(where, strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), -1))
	}
	if term := strings.TrimSpace(q.Get("q")); term != "" {
		add(`(name ILIKE ? ESCAPE '\' OR employee_external_id ILIKE ? ESCAPE '\')`, "%"+people.EscapeLike(term)+"%")
	}
	if v := q.Get("department"); v != "" {
		add("department = ?", v)
	}
	if v := q.Get("status"); v != "" {
		add("employment_status = ?", v)
	}
	switch q.Get("active") {
	case "true":
		where = append(where, "is_active = TRUE")
	case "false":
		where = append(where, "is_active = FALSE")
	}
	cond := strings.Join(where, " AND ")

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}

	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM employee_snapshots WHERE `+cond, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
		return
	}

	pageArgs := append(append([]interface{}{}, args...), peoplePageSize, (page-1)*peoplePageSize)
	rows, err := s.DB.Query(`
		SELECT employee_external_id, name, COALESCE(job_title, ''), COALESCE(department, ''), employment_status,
		       join_date::text, COALESCE(work_email, ''), COALESCE(is_active, FALSE)
		FROM employee_snapshots WHERE `+cond+`
		ORDER BY name ASC LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), pageArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
		return
	}
	defer rows.Close()

	items := []personRow{}
	for rows.Next() {
		var p personRow
		if err := rows.Scan(&p.ExternalID, &p.Name, &p.JobTitle, &p.Department, &p.Status, &p.JoinDate, &p.Email, &p.IsActive); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
			return
		}
		items = append(items, p)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items":       items,
		"total":       total,
		"page":        page,
		"page_size":   peoplePageSize,
		"departments": s.distinctValues(claims.CompanyID, "department"),
		"statuses":    s.distinctValues(claims.CompanyID, "employment_status"),
	})
}

// column is a fixed identifier chosen by callers in this file, never user input.
func (s *Server) distinctValues(companyID, column string) []string {
	out := []string{}
	rows, err := s.DB.Query(`SELECT DISTINCT `+column+` FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL AND `+column+` IS NOT NULL AND `+column+` <> '' ORDER BY 1`, companyID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if rows.Scan(&v) == nil {
			out = append(out, v)
		}
	}
	return out
}

type payrollHistoryRow struct {
	PeriodID string `json:"period_id"`
	ItemID   string `json:"item_id"`
	Period   string `json:"period"`
	Status   string `json:"period_status"`
	Gross    int64  `json:"gross_income"`
	BPJS     int64  `json:"bpjs_employee"`
	PPh21    int64  `json:"pph21_amount"`
	Loan     int64  `json:"loan_deduction"`
	Net      int64  `json:"net_income"`
}

type leaveBalanceRow struct {
	Name    string  `json:"name"`
	Balance float64 `json:"balance"`
}

func (s *Server) HandleGetPerson(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	ext := chi.URLParam(r, "ext")

	var p struct {
		Name, Title, Dept, Status, Email, PTKP, Join, Manager, NPWP, Bank, Account, Holder, DeptID, OfficeID, OfficeName, BPJSTK, BPJSKes string
		Active                                                                                                                            bool
	}
	err := s.DB.QueryRow(`
		SELECT name, COALESCE(job_title,''), COALESCE(department,''), employment_status, COALESCE(work_email,''),
		       ptkp_status, join_date::text, COALESCE(manager_external_id,''), COALESCE(npwp,''),
		       COALESCE(bank_name,''), COALESCE(bank_account_no,''), COALESCE(bank_account_holder,''), COALESCE(is_active, FALSE),
		       COALESCE(department_id::text,''), COALESCE(office_id::text,''),
		       COALESCE((SELECT o.name FROM offices o WHERE o.id = employee_snapshots.office_id), ''),
		       COALESCE(bpjs_ketenagakerjaan_no, ''), COALESCE(bpjs_kesehatan_no, '')
		FROM employee_snapshots
		WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`, claims.CompanyID, ext,
	).Scan(&p.Name, &p.Title, &p.Dept, &p.Status, &p.Email, &p.PTKP, &p.Join, &p.Manager, &p.NPWP, &p.Bank, &p.Account, &p.Holder, &p.Active, &p.DeptID, &p.OfficeID, &p.OfficeName, &p.BPJSTK, &p.BPJSKes)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
		return
	}

	var baseSalary int64
	if err := scanOptional(s.DB.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2
		ORDER BY effective_start_date DESC LIMIT 1`, claims.CompanyID, ext), &baseSalary); err != nil {
		internalError(w, r, err)
		return
	}

	var supervisorExt, supervisorName string
	if err := scanOptional(s.DB.QueryRow(`SELECT m.supervisor_external_id,
		COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = m.company_id
		          AND es.employee_external_id = m.supervisor_external_id AND es.period_id IS NULL LIMIT 1), m.supervisor_external_id)
		FROM supervisor_mappings m WHERE m.company_id = $1 AND m.employee_external_id = $2`, claims.CompanyID, ext,
	), &supervisorExt, &supervisorName); err != nil {
		internalError(w, r, err)
		return
	}

	balances := []leaveBalanceRow{}
	if rows, err := s.DB.Query(`SELECT lt.name, COALESCE(SUM(l.amount), 0)::float8
		FROM leave_balance_ledgers l JOIN leave_types lt ON lt.id = l.leave_type_id
		WHERE l.company_id = $1 AND l.employee_external_id = $2 GROUP BY lt.name ORDER BY lt.name`, claims.CompanyID, ext); err == nil {
		defer rows.Close()
		for rows.Next() {
			var b leaveBalanceRow
			if rows.Scan(&b.Name, &b.Balance) == nil {
				balances = append(balances, b)
			}
		}
	}

	history := []payrollHistoryRow{}
	if rows, err := s.DB.Query(`
		SELECT pp.id::text, pi.id::text, pp.name, pp.status, pi.gross_income, pi.bpjs_employee, pi.pph21_amount, pi.loan_deduction, pi.net_income
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		WHERE pp.company_id = $1 AND es.employee_external_id = $2
		  AND pr.id = (SELECT r2.id FROM payroll_runs r2 WHERE r2.period_id = pp.id ORDER BY r2.run_at DESC LIMIT 1)
		ORDER BY pp.year DESC, pp.month DESC`, claims.CompanyID, ext); err == nil {
		defer rows.Close()
		for rows.Next() {
			var h payrollHistoryRow
			if rows.Scan(&h.PeriodID, &h.ItemID, &h.Period, &h.Status, &h.Gross, &h.BPJS, &h.PPh21, &h.Loan, &h.Net) == nil {
				history = append(history, h)
			}
		}
	}

	sensitive := principalFrom(r.Context()).Has(rbac.EmployeesSensitive)
	plainNPWP, plainAccount := security.Reveal(p.NPWP), security.Reveal(p.Account)
	npwp, account := people.MaskTail(plainNPWP, 3), people.MaskTail(plainAccount, 4)
	if sensitive {
		npwp, account = plainNPWP, plainAccount
		RecordAuditLog(s.DB, claims.UserID, "VIEW_EMPLOYEE_SENSITIVE", "Employee", ext, nil, r.RemoteAddr)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"employee_external_id":    ext,
		"name":                    p.Name,
		"job_title":               p.Title,
		"department":              p.Dept,
		"department_id":           p.DeptID,
		"office_id":               p.OfficeID,
		"office_name":             p.OfficeName,
		"bpjs_ketenagakerjaan_no": p.BPJSTK,
		"bpjs_kesehatan_no":       p.BPJSKes,
		"employment_status":       p.Status,
		"work_email":              p.Email,
		"ptkp_status":             p.PTKP,
		"join_date":               p.Join,
		"is_active":               p.Active,
		"base_salary":             baseSalary,
		"supervisor_id":           supervisorExt,
		"supervisor_name":         supervisorName,
		"npwp":                    npwp,
		"bank_name":               p.Bank,
		"bank_account_no":         account,
		"bank_account_holder":     p.Holder,
		"sensitive_visible":       sensitive,
		"leave_balances":          balances,
		"payroll_history":         history,
		"generated_at":            time.Now().Format(time.RFC3339),
	})
}
