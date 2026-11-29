package http

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/loan"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type loanView struct {
	ID                   string `json:"id"`
	EmployeeID           string `json:"employee_id"`
	EmployeeName         string `json:"employee_name"`
	ProductName          string `json:"product_name"`
	Principal            int64  `json:"principal"`
	Tenor                int    `json:"tenor_months"`
	StartMonth           string `json:"start_month"`
	Status               string `json:"status"`
	Notes                string `json:"notes"`
	Deducted             int    `json:"deducted_count"`
	Remaining            int64  `json:"remaining_amount"`
	OutstandingPrincipal int64  `json:"outstanding_principal"`
	Arrears              int64  `json:"arrears"`
	NextDue              string `json:"next_due"`
}

// $1 is today (app timezone); callers filter from $2. Balances come from the ledger, never from a stored column.
const loanSelect = `
	SELECT l.id::text, l.employee_external_id,
	       COALESCE((SELECT u.name FROM users u WHERE u.employee_external_id = l.employee_external_id LIMIT 1),
	                (SELECT es.name FROM employee_snapshots es WHERE es.company_id = l.company_id
	                 AND es.employee_external_id = l.employee_external_id AND es.period_id IS NULL), l.employee_external_id),
	       COALESCE((SELECT p.name FROM loan_products p WHERE p.id = l.product_id), ''),
	       l.principal, l.tenor_months, l.start_month::text, l.status, COALESCE(l.notes, ''),
	       (SELECT COUNT(*) FROM loan_installments i WHERE i.loan_id = l.id AND i.status = 'deducted'),
	       COALESCE((SELECT SUM(i.amount) FROM loan_installments i WHERE i.loan_id = l.id AND i.status = 'scheduled'), 0),
	       CASE WHEN l.status = 'active' THEN GREATEST(0, l.principal - COALESCE((SELECT SUM(g.amount) FROM loan_ledger g
	            WHERE g.loan_id = l.id AND g.kind IN ('payment', 'prepayment') AND g.component = 'principal'), 0)) ELSE 0 END,
	       CASE WHEN l.status = 'active' THEN GREATEST(0,
	            COALESCE((SELECT SUM(i.amount) FROM loan_installments i WHERE i.loan_id = l.id AND i.status <> 'cancelled' AND i.due_month <= $1::date), 0)
	            - COALESCE((SELECT SUM(g.amount) FROM loan_ledger g WHERE g.loan_id = l.id
	            AND ((g.kind = 'payment' AND g.component IN ('principal', 'interest')) OR (g.kind = 'waiver' AND g.component = 'interest'))), 0)) ELSE 0 END,
	       COALESCE((SELECT MIN(i.due_month)::text FROM loan_installments i WHERE i.loan_id = l.id AND i.status = 'scheduled' AND l.status = 'active'), '')
	FROM loans l`

func scanLoan(row interface{ Scan(...interface{}) error }) (loanView, error) {
	var v loanView
	err := row.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.ProductName, &v.Principal, &v.Tenor, &v.StartMonth, &v.Status, &v.Notes,
		&v.Deducted, &v.Remaining, &v.OutstandingPrincipal, &v.Arrears, &v.NextDue)
	return v, err
}

func (s *Server) HandleListLoans(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	query := loanSelect + ` WHERE l.company_id = $2`
	args := []interface{}{today().Format("2006-01-02"), claims.CompanyID}
	for _, f := range []struct{ param, column string }{{"employee", "l.employee_external_id"}, {"status", "l.status"}, {"product_id", "l.product_id"}} {
		if v := r.URL.Query().Get(f.param); v != "" {
			if f.param == "product_id" && !isUUID(v) {
				writeError(w, http.StatusBadRequest, "Jenis pinjaman tidak valid")
				return
			}
			args = append(args, v)
			query += fmt.Sprintf(` AND %s = $%d`, f.column, len(args))
		}
	}
	page := pageOf(r, 200)
	if !s.setTotal(w, r, page, query, args) {
		return
	}
	paged, pagedArgs := page.withPage(query, `(l.status = 'active') DESC, l.created_at DESC`, args)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pinjaman")
		return
	}
	defer rows.Close()
	list := []loanView{}
	for rows.Next() {
		v, err := scanLoan(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat pinjaman")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandleGetLoan(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	now := today()
	v, err := scanLoan(s.DB.QueryRow(loanSelect+` WHERE l.id = $2::uuid AND l.company_id = $3`, now.Format("2006-01-02"), id, claims.CompanyID))
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pinjaman tidak valid")
		return
	}
	rows, err := s.DB.Query(`SELECT seq, due_month, amount, principal_amount, interest_amount, status,
		COALESCE((SELECT pp.name FROM payroll_periods pp WHERE pp.id = li.payroll_period_id), '')
		FROM loan_installments li WHERE loan_id = $1::uuid ORDER BY seq`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat jadwal cicilan")
		return
	}
	defer rows.Close()
	installments := []map[string]interface{}{}
	for rows.Next() {
		var seq int
		var due time.Time
		var status, period string
		var amount, principal, interest int64
		if err := rows.Scan(&seq, &due, &amount, &principal, &interest, &status, &period); err != nil {
			internalError(w, r, err)
			return
		}
		installments = append(installments, map[string]interface{}{"seq": seq, "due_month": due.Format("2006-01-02"), "amount": amount,
			"principal": principal, "interest": interest, "status": status, "period": period})
	}
	ledger, err := s.loanLedger(id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	book, err := loadLoanBook(s.DB, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	sum := book.Summary(now)
	summary := map[string]interface{}{
		"principal_total": sum.PrincipalTotal, "interest_total": sum.InterestTotal,
		"paid_principal": sum.PaidPrincipal, "paid_interest": sum.PaidInterest,
		"outstanding_principal": sum.OutstandingPrincipal, "outstanding_interest": sum.OutstandingInterest,
		"arrears": sum.Arrears, "next_due": "",
	}
	if sum.NextDue != nil && v.Status == "active" {
		summary["next_due"] = sum.NextDue.Format("2006-01-02")
	}
	penaltyOwed := int64(0)
	if v.Status == "active" {
		penaltyOwed = book.Penalty(now)
	}
	summary["penalty_owed"] = penaltyOwed
	var prepaid int64
	if err := scanOptional(s.DB.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM loan_ledger WHERE loan_id = $1::uuid AND kind = 'prepayment'`, id), &prepaid); err != nil {
		internalError(w, r, err)
		return
	}
	summary["prepaid_principal"] = prepaid
	if v.Status != "active" {
		summary["arrears"], summary["outstanding_principal"], summary["outstanding_interest"] = int64(0), int64(0), int64(0)
	}
	var rules json.RawMessage
	if err := scanOptional(s.DB.QueryRow(`SELECT rules_snapshot FROM loans WHERE id = $1::uuid`, id), &rules); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"loan": v, "installments": installments, "summary": summary, "ledger": ledger, "rules": rules})
}

func (s *Server) loanLedger(loanID string) ([]map[string]interface{}, error) {
	rows, err := s.DB.Query(`SELECT g.kind, g.component, g.amount, g.value_date::text,
		COALESCE((SELECT pp.name FROM payroll_periods pp WHERE pp.id = g.payroll_period_id), '')
		FROM loan_ledger g WHERE g.loan_id = $1::uuid ORDER BY g.value_date, g.created_at`, loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	for rows.Next() {
		var kind, component, date, period string
		var amount int64
		if err := rows.Scan(&kind, &component, &amount, &date, &period); err != nil {
			return nil, err
		}
		out = append(out, map[string]interface{}{"kind": kind, "component": component, "amount": amount, "value_date": date, "period": period})
	}
	return out, rows.Err()
}

type loanRequest struct {
	EmployeeID string `json:"employee_external_id"`
	ProductID  string `json:"product_id"`
	Principal  int64  `json:"principal"`
	Tenor      int    `json:"tenor_months"`
	StartMonth string `json:"start_month"`
	Notes      string `json:"notes"`
}

type rowQuerier interface {
	QueryRow(query string, args ...interface{}) *sql.Row
}

type loanPlan struct {
	Product loanProductInput
	Rows    []loan.Row
	Start   time.Time
}

// planLoan validates a request against its product and builds the schedule; it writes nothing.
func planLoan(q rowQuerier, companyID string, in loanRequest) (loanPlan, int, string) {
	var plan loanPlan
	start, err := time.Parse("2006-01-02", in.StartMonth)
	if err != nil {
		return plan, http.StatusBadRequest, "Bulan mulai potongan tidak valid"
	}
	if err := loan.ValidateStart(start, today()); err != nil {
		return plan, http.StatusBadRequest, err.Error()
	}
	if in.Principal > maxSalary {
		return plan, http.StatusBadRequest, "Nominal pinjaman terlalu besar"
	}
	var active bool
	p := &plan.Product
	if err := q.QueryRow(`SELECT name, max_salary_multiple::float8, max_amount, max_tenor_months, min_service_months, method, rate_bps, is_active,
		penalty_enabled, penalty_kind, penalty_value, penalty_grace_days, penalty_cap_pct, max_postpone_months, payoff_discount_max_pct, early_repayment
		FROM loan_products WHERE id::text = $1 AND company_id = $2`, in.ProductID, companyID).
		Scan(&p.Name, &p.MaxSalaryMultiple, &p.MaxAmount, &p.MaxTenorMonths, &p.MinServiceMonths, &p.Method, &p.RateBps, &active,
			&p.PenaltyEnabled, &p.PenaltyKind, &p.PenaltyValue, &p.PenaltyGraceDays, &p.PenaltyCapPct, &p.MaxPostponeMonths, &p.PayoffDiscountMaxPct, &p.EarlyRepayment); err != nil {
		return plan, http.StatusBadRequest, "Jenis pinjaman tidak ditemukan"
	}
	if !active {
		return plan, http.StatusBadRequest, "Jenis pinjaman tidak aktif"
	}
	var joined time.Time
	if err := q.QueryRow(`SELECT join_date FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2
		AND period_id IS NULL AND is_active`, companyID, in.EmployeeID).Scan(&joined); err != nil {
		return plan, http.StatusBadRequest, "Karyawan aktif tidak ditemukan"
	}
	if loan.ServiceMonths(joined, today()) < p.MinServiceMonths {
		return plan, http.StatusBadRequest, fmt.Sprintf("Masa kerja minimal %d bulan untuk jenis pinjaman ini", p.MinServiceMonths)
	}
	var base int64
	if err := q.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2
		ORDER BY effective_start_date DESC LIMIT 1`, companyID, in.EmployeeID).Scan(&base); err != nil && err != sql.ErrNoRows {
		return plan, http.StatusInternalServerError, internalErrorMessage
	}
	limits := loan.Limits{MaxTenorMonths: p.MaxTenorMonths, MaxSalaryMultiple: p.MaxSalaryMultiple, MaxAmount: p.MaxAmount}
	if err := loan.Validate(in.Principal, in.Tenor, base, limits); err != nil {
		return plan, http.StatusBadRequest, err.Error()
	}
	var lockedPeriods int
	if err := q.QueryRow(`SELECT COUNT(*) FROM payroll_periods WHERE company_id = $1 AND locked_at IS NOT NULL AND make_date(year, month, 1) >= date_trunc('month', $2::date)`, companyID, start).Scan(&lockedPeriods); err != nil {
		return plan, http.StatusInternalServerError, internalErrorMessage
	}
	if lockedPeriods > 0 {
		return plan, http.StatusConflict, "Bulan mulai potongan jatuh pada periode payroll yang sudah dikunci. Pilih bulan setelahnya."
	}
	plan.Rows = loan.BuildSchedule(in.Principal, in.Tenor, loan.Method(p.Method), p.RateBps, start)
	if plan.Rows == nil {
		return plan, http.StatusBadRequest, "Nominal pinjaman terlalu kecil untuk tenor tersebut"
	}
	plan.Start = start
	return plan, 0, ""
}

// HandleCreateLoan files a loan on an employee's behalf. It is created as a request and still needs
// approval by someone who is neither its creator nor its borrower (spec 10.6).
func (s *Server) HandleCreateLoan(w http.ResponseWriter, r *http.Request) {
	var in loanRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	s.createLoanRequest(w, r, in)
}

// HandleLoanPreview returns the schedule a request would produce, without saving anything.
func (s *Server) HandleLoanPreview(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in loanRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	s.previewLoan(w, claims.CompanyID, in)
}

func (s *Server) previewLoan(w http.ResponseWriter, companyID string, in loanRequest) {
	plan, status, msg := planLoan(s.DB, companyID, in)
	if status != 0 {
		writeError(w, status, msg)
		return
	}
	rows := make([]map[string]interface{}, 0, len(plan.Rows))
	var interestTotal int64
	for _, row := range plan.Rows {
		interestTotal += row.Interest
		rows = append(rows, map[string]interface{}{"seq": row.Seq, "due_month": row.Due.Format("2006-01-02"),
			"principal": row.Principal, "interest": row.Interest, "total": row.Total()})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"rows": rows, "interest_total": interestTotal, "total": in.Principal + interestTotal})
}

// HandleCloseLoan stops a loan early. Installments already pulled into a payroll period must be handled there first.
func (s *Server) HandleCloseLoan(w http.ResponseWriter, r *http.Request) {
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

	var status, borrower string
	err = tx.QueryRow(`SELECT status, employee_external_id FROM loans WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, claims.CompanyID).Scan(&status, &borrower)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pinjaman tidak valid")
		return
	}
	if isLoanBorrower(claims, borrower) {
		writeError(w, http.StatusForbidden, "Anda tidak boleh memproses pinjaman atas nama Anda sendiri")
		return
	}
	if status != "active" {
		writeError(w, http.StatusConflict, "Pinjaman sudah tidak aktif")
		return
	}
	book, err := loadLoanBook(tx, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if outstanding := book.OutstandingPrincipal(); outstanding > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("Pinjaman masih memiliki sisa pokok Rp %d. Tutup pinjaman hanya untuk pinjaman tanpa sisa pokok; gunakan \"Hapuskan sisa pinjaman\" (izin loans.waive) bila sisa tidak akan ditagih.", outstanding))
		return
	}
	var inFlight bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM variable_inputs vi JOIN payroll_periods pp ON pp.id = vi.period_id
		WHERE vi.source = 'loan' AND vi.source_ref_id LIKE $1 || ':%' AND pp.locked_at IS NULL)`, id).Scan(&inFlight); err != nil {
		internalError(w, r, err)
		return
	}
	if inFlight {
		writeError(w, http.StatusConflict, "Ada cicilan yang sudah ditarik ke periode payroll. Hapus input tersebut atau tunggu periode selesai.")
		return
	}
	if _, err := tx.Exec(`UPDATE loan_installments SET status = 'cancelled' WHERE loan_id = $1::uuid AND status = 'scheduled'`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membatalkan cicilan")
		return
	}
	if _, err := tx.Exec(`UPDATE loans SET status = 'closed', closed_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menutup pinjaman")
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CLOSE_LOAN", "Loan", id, map[string]interface{}{"reason": reason}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menutup pinjaman")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pinjaman ditutup, sisa cicilan dibatalkan"})
}
