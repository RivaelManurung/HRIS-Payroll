package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/loan"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/domain/recruitment"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const maxKeyLen = 100

// beginLoanAction opens a transaction holding the loan row, or answers the error itself.
func (s *Server) beginLoanAction(w http.ResponseWriter, r *http.Request, wantStatus string) (*sql.Tx, *auth.Claims, string, loanBook, bool) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return nil, nil, "", loanBook{}, false
	}
	var status, borrower string
	err = tx.QueryRow(`SELECT status, employee_external_id FROM loans WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, claims.CompanyID).Scan(&status, &borrower)
	if err != nil {
		tx.Rollback()
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return nil, nil, "", loanBook{}, false
	}
	if isLoanBorrower(claims, borrower) {
		tx.Rollback()
		writeError(w, http.StatusForbidden, "Anda tidak boleh memproses pinjaman atas nama Anda sendiri")
		return nil, nil, "", loanBook{}, false
	}
	if status != wantStatus {
		tx.Rollback()
		writeError(w, http.StatusConflict, "Status pinjaman tidak mengizinkan tindakan ini")
		return nil, nil, "", loanBook{}, false
	}
	if wantStatus == "active" && loanHeldByReviewedPeriod(tx, id) {
		tx.Rollback()
		writeError(w, http.StatusConflict, "Cicilan pinjaman ini sudah ditarik ke periode payroll yang sedang ditinjau. Selesaikan periode tersebut atau kembalikan ke tahap dihitung.")
		return nil, nil, "", loanBook{}, false
	}
	b, err := loadLoanBook(tx, id)
	if err != nil {
		tx.Rollback()
		internalError(w, r, err)
		return nil, nil, "", loanBook{}, false
	}
	return tx, claims, id, b, true
}

// isLoanBorrower is true when the acting user is the employee the loan belongs to.
func isLoanBorrower(claims *auth.Claims, borrower string) bool {
	return claims.EmployeeExternalID != "" && claims.EmployeeExternalID == borrower
}

// loanActionError maps a ledger write failure to the response the caller should see.
func loanActionError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errLedgerReplayMismatch) {
		writeError(w, http.StatusConflict, "Kunci idempotensi sudah dipakai untuk pembayaran lain. Gunakan kunci baru.")
		return
	}
	internalError(w, r, err)
}

// backdatedIntoLockedPeriod reports whether a past payment date falls inside a payroll period that is already locked.
func backdatedIntoLockedPeriod(q rowQuerier, companyID string, date time.Time) bool {
	var n int
	if err := q.QueryRow(`SELECT COUNT(*) FROM payroll_periods WHERE company_id = $1 AND locked_at IS NOT NULL AND $2::date BETWEEN start_date AND end_date`, companyID, date).Scan(&n); err != nil {
		return true // fail closed: an unreadable lock state must refuse the backdated write
	}
	return n > 0
}

func commitLoanAction(w http.ResponseWriter, r *http.Request, tx *sql.Tx, claims *auth.Claims, action, id string, detail map[string]interface{}, s *Server, message string) {
	if err := syncLoanInputs(tx, id); err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, action, "Loan", id, detail, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": message})
}

func parseDate(raw string, fallback time.Time) (time.Time, bool) {
	if raw == "" {
		return fallback, true
	}
	d, err := time.Parse("2006-01-02", raw)
	return d, err == nil
}

// --- requests (portal and admin) ---

func (s *Server) createLoanRequest(w http.ResponseWriter, r *http.Request, in loanRequest) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	plan, status, msg := planLoan(s.DB, claims.CompanyID, in)
	if status != 0 {
		writeError(w, status, msg)
		return
	}
	var open int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM loans WHERE company_id = $1 AND employee_external_id = $2 AND status = 'requested'`, claims.CompanyID, in.EmployeeID), &open); err != nil {
		internalError(w, r, err)
		return
	}
	if open > 0 {
		writeError(w, http.StatusConflict, "Masih ada pengajuan pinjaman yang menunggu keputusan")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRow(`INSERT INTO loans (id, company_id, employee_external_id, principal, tenor_months, start_month, notes, created_by, product_id, status)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8::uuid, 'requested') RETURNING id::text`,
		claims.CompanyID, in.EmployeeID, in.Principal, in.Tenor, plan.Start, strings.TrimSpace(in.Notes), claims.UserID, in.ProductID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengajuan")
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "REQUEST_LOAN", "Loan", id, map[string]interface{}{"employee": in.EmployeeID, "principal": in.Principal, "tenor": in.Tenor}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengajuan")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Pengajuan dikirim", "id": id})
}

func (s *Server) HandlePortalRequestLoan(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in loanRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.EmployeeID = claims.EmployeeExternalID
	s.createLoanRequest(w, r, in)
}

func (s *Server) HandlePortalPreviewLoan(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in loanRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.EmployeeID = claims.EmployeeExternalID
	s.previewLoan(w, claims.CompanyID, in)
}

func (s *Server) HandlePortalListLoans(w http.ResponseWriter, r *http.Request) {
	r.URL.RawQuery = "employee=" + r.Context().Value(UserContextKey).(*auth.Claims).EmployeeExternalID
	s.HandleListLoans(w, r)
}

func (s *Server) HandlePortalGetLoan(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var owner string
	err := s.DB.QueryRow(`SELECT employee_external_id FROM loans WHERE id = $1::uuid AND company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID).Scan(&owner)
	if err != nil || owner != claims.EmployeeExternalID {
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return
	}
	s.HandleGetLoan(w, r)
}

func (s *Server) HandlePortalListLoanProducts(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`SELECT id::text, name, method, rate_bps, max_tenor_months, max_salary_multiple::float8, max_amount FROM loan_products
		WHERE company_id = $1 AND is_active ORDER BY name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat jenis pinjaman")
		return
	}
	defer rows.Close()
	out := []map[string]interface{}{}
	for rows.Next() {
		var id, name, method string
		var bps, tenor int
		var multiple float64
		var maxAmount int64
		if rows.Scan(&id, &name, &method, &bps, &tenor, &multiple, &maxAmount) == nil {
			out = append(out, map[string]interface{}{"id": id, "name": name, "method": method, "rate_bps": bps, "max_tenor_months": tenor,
				"max_salary_multiple": multiple, "max_amount": maxAmount})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandlePortalCancelLoan(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	res, err := s.DB.Exec(`UPDATE loans SET status = 'cancelled' WHERE id = $1::uuid AND company_id = $2 AND employee_external_id = $3 AND status = 'requested'`,
		chi.URLParam(r, "id"), claims.CompanyID, claims.EmployeeExternalID)
	if n, _ := res.RowsAffected(); err != nil || n == 0 {
		writeError(w, http.StatusConflict, "Pengajuan tidak bisa dibatalkan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CANCEL_LOAN_REQUEST", "Loan", chi.URLParam(r, "id"), map[string]interface{}{}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengajuan dibatalkan"})
}

func (s *Server) HandleApproveLoan(w http.ResponseWriter, r *http.Request) {
	tx, claims, id, _, ok := s.beginLoanAction(w, r, "requested")
	if !ok {
		return
	}
	defer tx.Rollback()
	var requester sql.NullString
	var in loanRequest
	var start time.Time
	if err := tx.QueryRow(`SELECT created_by::text, employee_external_id, product_id::text, principal, tenor_months, start_month FROM loans WHERE id = $1::uuid`, id).
		Scan(&requester, &in.EmployeeID, &in.ProductID, &in.Principal, &in.Tenor, &start); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca pengajuan")
		return
	}
	if requester.String == claims.UserID {
		writeError(w, http.StatusForbidden, "Pengaju tidak boleh menyetujui pengajuannya sendiri")
		return
	}
	if first := time.Date(today().Year(), today().Month(), 1, 0, 0, 0, 0, time.UTC); start.Before(first) {
		start = first // the month it was asked for has passed
	}
	in.StartMonth = start.Format("2006-01-02")
	plan, status, msg := planLoan(tx, claims.CompanyID, in)
	if status != 0 {
		writeError(w, status, msg)
		return
	}
	snapshot, _ := json.Marshal(plan.Product)
	if _, err := tx.Exec(`UPDATE loans SET status = 'active', method = $2, rate_bps = $3, rules_snapshot = $4, start_month = $5, decided_by = $6::uuid WHERE id = $1::uuid`,
		id, plan.Product.Method, plan.Product.RateBps, snapshot, plan.Rows[0].Due, claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyetujui pinjaman")
		return
	}
	for _, row := range plan.Rows {
		if _, err := tx.Exec(`INSERT INTO loan_installments (id, loan_id, seq, due_month, amount, principal_amount, interest_amount)
			VALUES (uuid_generate_v4(), $1::uuid, $2, $3, $4, $5, $6)`, id, row.Seq, row.Due, row.Total(), row.Principal, row.Interest); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan jadwal cicilan")
			return
		}
	}
	if err := writeLedger(tx, id, ledgerEntry{Kind: "disbursement", Component: "principal", Amount: in.Principal, Date: plan.Rows[0].Due, UserID: claims.UserID}); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat pencairan")
		return
	}
	commitLoanAction(w, r, tx, claims, "APPROVE_LOAN", id, map[string]interface{}{"principal": in.Principal}, s, "Pengajuan disetujui")
}

func (s *Server) HandleRejectLoan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	if err := recruitment.ValidReason(body.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, claims, id, _, ok := s.beginLoanAction(w, r, "requested")
	if !ok {
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE loans SET status = 'rejected', decided_by = $2::uuid, decision_note = $3 WHERE id = $1::uuid`, id, claims.UserID, strings.TrimSpace(body.Reason)); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menolak pengajuan")
		return
	}
	commitLoanAction(w, r, tx, claims, "REJECT_LOAN", id, map[string]interface{}{"reason": body.Reason}, s, "Pengajuan ditolak")
}

// --- payments, payoff, postponement, waiver, write-off ---

type paymentSplit struct {
	Interest, Principal, Penalty, Ahead, Excess int64
	Recalc                                      bool
}

// allocatePayment settles what is due first (interest, principal, penalty). Money beyond that pays
// later installments as scheduled, or, when the loan's policy is to recalculate, reduces principal.
func allocatePayment(b loanBook, date time.Time, amount int64) paymentSplit {
	owedI, owedP := b.Owed(date)
	i, p, pen, rest := loan.AllocateAll(owedI, owedP, b.Penalty(date), amount)
	if b.EarlyPolicy == loan.EarlyRecalculate {
		prepay := min(rest, max(0, b.OutstandingPrincipal()-p))
		return paymentSplit{Interest: i, Principal: p + prepay, Penalty: pen, Ahead: prepay, Excess: rest - prepay, Recalc: true}
	}
	aheadI, aheadP, excess := loan.AllocateAhead(b.Rows, b.PaidInterest+i, b.PaidPrincipal+p, date, rest)
	return paymentSplit{Interest: i + aheadI, Principal: p + aheadP, Penalty: pen, Ahead: aheadI + aheadP, Excess: excess}
}

type recalcPlan struct {
	Replaced []loan.Row
	New      []loan.Row
}

// planRecalc shows what the rest of the schedule becomes once split.Ahead has gone to principal.
func planRecalc(b loanBook, date time.Time, split paymentSplit, mode string) recalcPlan {
	var plan recalcPlan
	for _, r := range b.Scheduled {
		if r.Due.After(date) {
			plan.Replaced = append(plan.Replaced, r)
		}
	}
	remaining := b.OutstandingPrincipal() - split.Principal
	plan.New = loan.Recalc(plan.Replaced, remaining, mode, loan.Method(b.Method), b.RateBps)
	return plan
}

// applyRecalc replaces the unsettled future installments with the recalculated ones; the old rows stay as cancelled history.
func applyRecalc(tx *sql.Tx, loanID string, plan recalcPlan) error {
	if len(plan.Replaced) == 0 {
		return nil
	}
	if _, err := tx.Exec(`UPDATE loan_installments SET status = 'cancelled' WHERE loan_id = $1::uuid AND seq = ANY($2)`, loanID, pqIntArray(plan.Replaced)); err != nil {
		return err
	}
	var maxSeq int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM loan_installments WHERE loan_id = $1::uuid`, loanID).Scan(&maxSeq); err != nil {
		return err
	}
	for i, row := range plan.New {
		if _, err := tx.Exec(`INSERT INTO loan_installments (id, loan_id, seq, due_month, amount, principal_amount, interest_amount)
			VALUES (uuid_generate_v4(), $1::uuid, $2, $3, $4, $5, $6)`, loanID, maxSeq+1+i, row.Due, row.Total(), row.Principal, row.Interest); err != nil {
			return err
		}
	}
	return nil
}

func pqIntArray(rows []loan.Row) string {
	parts := make([]string, len(rows))
	for i, r := range rows {
		parts[i] = fmt.Sprint(r.Seq)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func (s *Server) HandleRecordLoanPayment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Amount  int64  `json:"amount"`
		Date    string `json:"date"`
		Channel string `json:"channel"`
		Key     string `json:"idempotency_key"`
		Note    string `json:"note"`
		Mode    string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Amount < 1 || in.Amount > maxSalary || in.Key == "" || len(in.Key) > maxKeyLen {
		writeError(w, http.StatusBadRequest, "Nominal dan kunci pembayaran wajib diisi dengan benar")
		return
	}
	date, ok := parseDate(in.Date, today())
	if !ok || date.After(today()) {
		writeError(w, http.StatusBadRequest, "Tanggal pembayaran tidak valid")
		return
	}
	if in.Channel == "" {
		in.Channel = "transfer"
	}
	if in.Mode == "" {
		in.Mode = loan.ModeShortenTenor
	}
	if !loan.ValidMode(in.Mode) {
		writeError(w, http.StatusBadRequest, "Pilihan hitung ulang tidak valid")
		return
	}
	tx, claims, id, b, ok := s.beginLoanAction(w, r, "active")
	if !ok {
		return
	}
	defer tx.Rollback()
	var seen, seenTotal int64
	var seenDate sql.NullString
	if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount), 0), MIN(value_date)::text FROM loan_ledger
		WHERE loan_id = $1::uuid AND idempotency_key = $2 AND kind IN ('payment', 'prepayment')`, id, in.Key).Scan(&seen, &seenTotal, &seenDate); err != nil {
		internalError(w, r, err)
		return
	}
	if seen > 0 {
		if seenTotal != in.Amount || seenDate.String != date.Format("2006-01-02") {
			writeError(w, http.StatusConflict, "Kunci idempotensi sudah dipakai untuk pembayaran lain. Gunakan kunci baru.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "Pembayaran sudah tercatat"})
		return
	}
	if date.Before(today()) && backdatedIntoLockedPeriod(tx, claims.CompanyID, date) {
		writeError(w, http.StatusBadRequest, "Tanggal pembayaran jatuh pada periode payroll yang sudah dikunci")
		return
	}
	split := allocatePayment(b, date, in.Amount)
	if split.Interest+split.Principal+split.Penalty == 0 {
		writeError(w, http.StatusBadRequest, "Tidak ada sisa pinjaman yang bisa dibayar")
		return
	}
	if split.Excess > 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Nominal melebihi sisa pinjaman (kelebihan Rp %d). Gunakan pelunasan untuk melunasi seluruhnya.", split.Excess))
		return
	}
	prepaid := int64(0)
	if split.Recalc {
		prepaid = split.Ahead
	}
	for _, e := range []ledgerEntry{{Component: "principal", Amount: split.Principal - prepaid}, {Component: "interest", Amount: split.Interest}, {Component: "penalty", Amount: split.Penalty}, {Kind: "prepayment", Component: "principal", Amount: prepaid}} {
		if e.Kind == "" {
			e.Kind = "payment"
		}
		e.Date, e.Key, e.Channel, e.Note, e.UserID = date, in.Key, in.Channel, in.Note, claims.UserID
		if err := writeLedger(tx, id, e); err != nil {
			loanActionError(w, r, err)
			return
		}
	}
	if split.Recalc && split.Ahead > 0 {
		if err := applyRecalc(tx, id, planRecalc(b, date, split, in.Mode)); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menghitung ulang jadwal")
			return
		}
	}
	if err := refreshInstallments(tx, id, ""); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui cicilan")
		return
	}
	commitLoanAction(w, r, tx, claims, "LOAN_PAYMENT", id, map[string]interface{}{"amount": in.Amount, "channel": in.Channel}, s, "Pembayaran dicatat")
}

type payoffQuote struct {
	Date        string `json:"date"`
	Principal   int64  `json:"principal"`
	Interest    int64  `json:"interest"`
	Penalty     int64  `json:"penalty"`
	DiscountMax int64  `json:"discount_max"`
	Total       int64  `json:"total"`
}

// Interest of installments not yet billed is not charged on a payoff.
func quotePayoff(b loanBook, date time.Time) payoffQuote {
	owedI, _ := b.Owed(date)
	q := payoffQuote{Date: date.Format("2006-01-02"), Principal: b.OutstandingPrincipal(), Interest: owedI, Penalty: b.Penalty(date)}
	q.DiscountMax = (q.Interest + q.Penalty) * int64(b.DiscountMaxPct) / 100
	q.Total = q.Principal + q.Interest + q.Penalty
	return q
}

func (s *Server) HandleLoanPayoffQuote(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	date, ok := parseDate(r.URL.Query().Get("date"), today())
	if !ok {
		writeError(w, http.StatusBadRequest, "Tanggal tidak valid")
		return
	}
	var status string
	if err := s.DB.QueryRow(`SELECT status FROM loans WHERE id = $1::uuid AND company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID).Scan(&status); err != nil {
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return
	}
	b, err := loadLoanBook(s.DB, chi.URLParam(r, "id"))
	if err != nil || status != "active" {
		writeError(w, http.StatusConflict, "Pinjaman tidak aktif")
		return
	}
	writeJSON(w, http.StatusOK, quotePayoff(b, date))
}

func (s *Server) HandleLoanPayoff(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Date     string `json:"date"`
		Discount int64  `json:"discount"`
		Key      string `json:"idempotency_key"`
		Channel  string `json:"channel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Key == "" || len(in.Key) > maxKeyLen || in.Discount < 0 {
		writeError(w, http.StatusBadRequest, "Data pelunasan tidak valid")
		return
	}
	date, ok := parseDate(in.Date, today())
	if !ok || date.After(today()) {
		writeError(w, http.StatusBadRequest, "Tanggal pelunasan tidak valid")
		return
	}
	if in.Discount > 0 && !principalFrom(r.Context()).Has(rbac.LoansWaive) {
		writeError(w, http.StatusForbidden, "Diskon pelunasan memerlukan izin khusus")
		return
	}
	if s.payoffAlreadyRecorded(r, in.Key, date) {
		writeJSON(w, http.StatusOK, map[string]string{"message": "Pelunasan sudah tercatat"})
		return
	}
	tx, claims, id, b, ok := s.beginLoanAction(w, r, "active")
	if !ok {
		return
	}
	defer tx.Rollback()
	if date.Before(today()) && backdatedIntoLockedPeriod(tx, claims.CompanyID, date) {
		writeError(w, http.StatusBadRequest, "Tanggal pelunasan jatuh pada periode payroll yang sudah dikunci")
		return
	}
	q := quotePayoff(b, date)
	if in.Discount > q.DiscountMax {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Diskon melebihi batas Rp %d untuk jenis pinjaman ini", q.DiscountMax))
		return
	}
	penOff := min(in.Discount, q.Penalty)
	intOff := in.Discount - penOff
	channel := in.Channel
	if channel == "" {
		channel = "transfer"
	}
	entries := []ledgerEntry{
		{Kind: "waiver", Component: "penalty", Amount: penOff, Note: "Diskon pelunasan"},
		{Kind: "waiver", Component: "interest", Amount: intOff, Note: "Diskon pelunasan"},
		{Kind: "payment", Component: "principal", Amount: q.Principal},
		{Kind: "payment", Component: "interest", Amount: q.Interest - intOff},
		{Kind: "payment", Component: "penalty", Amount: q.Penalty - penOff},
	}
	for _, e := range entries {
		e.Date, e.Key, e.UserID = date, in.Key, claims.UserID
		if e.Kind == "payment" {
			e.Channel = channel
		}
		if err := writeLedger(tx, id, e); err != nil {
			loanActionError(w, r, err)
			return
		}
	}
	if err := refreshInstallments(tx, id, ""); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui cicilan")
		return
	}
	if _, err := tx.Exec(`UPDATE loan_installments SET status = 'cancelled' WHERE loan_id = $1::uuid AND status = 'scheduled'`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membatalkan cicilan berikutnya")
		return
	}
	if _, err := tx.Exec(`UPDATE loans SET status = 'paid_off', closed_at = COALESCE(closed_at, CURRENT_TIMESTAMP) WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menutup pinjaman")
		return
	}
	commitLoanAction(w, r, tx, claims, "LOAN_PAYOFF", id, map[string]interface{}{"total": q.Total - in.Discount, "discount": in.Discount}, s, "Pinjaman dilunasi")
}

// payoffAlreadyRecorded recognises a replay of a payoff whose loan is already paid off under the same key and date.
func (s *Server) payoffAlreadyRecorded(r *http.Request, key string, date time.Time) bool {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM loan_ledger g JOIN loans l ON l.id = g.loan_id
		WHERE l.id = $1::uuid AND l.company_id = $2 AND l.status = 'paid_off' AND g.idempotency_key = $3 AND g.kind = 'payment' AND g.value_date = $4::date`,
		chi.URLParam(r, "id"), claims.CompanyID, key, date).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

func (s *Server) HandlePostponeLoan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Months int `json:"months"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Months < 1 {
		writeError(w, http.StatusBadRequest, "Jumlah bulan tunda tidak valid")
		return
	}
	tx, claims, id, b, ok := s.beginLoanAction(w, r, "active")
	if !ok {
		return
	}
	defer tx.Rollback()
	if b.PostponedMonths+in.Months > b.MaxPostpone {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Tunda maksimal %d bulan per pinjaman (sudah %d bulan)", b.MaxPostpone, b.PostponedMonths))
		return
	}
	if _, err := tx.Exec(`UPDATE loan_installments SET due_month = (due_month + make_interval(months => $2))::date
		WHERE loan_id = $1::uuid AND status = 'scheduled' AND due_month > $3`, id, in.Months, today()); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menggeser jadwal")
		return
	}
	if _, err := tx.Exec(`UPDATE loans SET postponed_months = postponed_months + $2 WHERE id = $1::uuid`, id, in.Months); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan tunda")
		return
	}
	commitLoanAction(w, r, tx, claims, "POSTPONE_LOAN", id, map[string]interface{}{"months": in.Months}, s, "Jadwal cicilan digeser")
}

func (s *Server) HandleWaiveLoanPenalty(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Amount < 1 {
		writeError(w, http.StatusBadRequest, "Nominal tidak valid")
		return
	}
	if err := recruitment.ValidReason(in.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, claims, id, b, ok := s.beginLoanAction(w, r, "active")
	if !ok {
		return
	}
	defer tx.Rollback()
	if owed := b.Penalty(today()); in.Amount > owed {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Denda terutang hanya Rp %d", owed))
		return
	}
	if err := writeLedger(tx, id, ledgerEntry{Kind: "waiver", Component: "penalty", Amount: in.Amount, Date: today(), Note: strings.TrimSpace(in.Reason), UserID: claims.UserID}); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat penghapusan denda")
		return
	}
	commitLoanAction(w, r, tx, claims, "WAIVE_LOAN_PENALTY", id, map[string]interface{}{"amount": in.Amount, "reason": in.Reason}, s, "Denda dihapus")
}

func (s *Server) HandleWriteOffLoan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	if err := recruitment.ValidReason(body.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, claims, id, b, ok := s.beginLoanAction(w, r, "active")
	if !ok {
		return
	}
	defer tx.Rollback()
	outstanding := b.OutstandingPrincipal()
	if err := writeLedger(tx, id, ledgerEntry{Kind: "writeoff", Component: "principal", Amount: outstanding, Date: today(), Note: strings.TrimSpace(body.Reason), UserID: claims.UserID}); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat hapus buku")
		return
	}
	for _, q := range []string{
		`UPDATE loan_installments SET status = 'cancelled' WHERE loan_id = $1::uuid AND status = 'scheduled'`,
		`UPDATE loans SET status = 'closed', closed_at = CURRENT_TIMESTAMP, decision_note = $2 WHERE id = $1::uuid`,
	} {
		args := []interface{}{id}
		if strings.Contains(q, "$2") {
			args = append(args, strings.TrimSpace(body.Reason))
		}
		if _, err := tx.Exec(q, args...); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menutup pinjaman")
			return
		}
	}
	commitLoanAction(w, r, tx, claims, "WRITE_OFF_LOAN", id, map[string]interface{}{"principal": outstanding, "reason": body.Reason}, s, "Pinjaman dihapus buku")
}

// HandleLoanPaymentQuote tells a payment form what is owed on a date and what the next installment is.
func (s *Server) HandleLoanPaymentQuote(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	date, ok := parseDate(r.URL.Query().Get("date"), today())
	if !ok {
		writeError(w, http.StatusBadRequest, "Tanggal tidak valid")
		return
	}
	var status string
	if err := s.DB.QueryRow(`SELECT status FROM loans WHERE id = $1::uuid AND company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID).Scan(&status); err != nil {
		writeError(w, http.StatusNotFound, "Pinjaman tidak ditemukan")
		return
	}
	b, err := loadLoanBook(s.DB, chi.URLParam(r, "id"))
	if err != nil || status != "active" {
		writeError(w, http.StatusConflict, "Pinjaman tidak aktif")
		return
	}
	owedI, owedP := b.Owed(date)
	penalty := b.Penalty(date)
	next := map[string]interface{}{"amount": 0, "due": ""}
	paid := b.PaidPrincipal + b.PaidInterest
	var cum int64
	for _, row := range b.Rows {
		cum += row.Total()
		if cum > paid && row.Due.After(date) {
			next = map[string]interface{}{"amount": min(row.Total(), cum-paid), "due": row.Due.Format("2006-01-02")}
			break
		}
	}
	var amount int64
	_, _ = fmt.Sscan(r.URL.Query().Get("amount"), &amount)
	var split interface{}
	if amount > 0 {
		sp := allocatePayment(b, date, amount)
		alloc := map[string]interface{}{"interest": sp.Interest, "principal": sp.Principal, "penalty": sp.Penalty, "ahead": sp.Ahead, "excess": sp.Excess}
		if sp.Recalc {
			mode := r.URL.Query().Get("mode")
			if !loan.ValidMode(mode) {
				mode = loan.ModeShortenTenor
			}
			plan := planRecalc(b, date, sp, mode)
			alloc["installments"] = []map[string]interface{}{}
			alloc["recalc"] = recalcSummary(plan)
		} else {
			alloc["installments"] = coveredInstallments(b, sp.Interest+sp.Principal)
		}
		split = alloc
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"policy": b.EarlyPolicy, "allocation": split, "date": date.Format("2006-01-02"), "owed_interest": owedI, "owed_principal": owedP, "owed_penalty": penalty,
		"owed_total": owedI + owedP + penalty, "next_installment": next,
		"outstanding_principal": b.OutstandingPrincipal(),
	})
}

// coveredInstallments lists the installments a payment of paidNow (principal plus interest) would
// settle, using the same cumulative rule that marks an installment as paid.
func coveredInstallments(b loanBook, paidNow int64) []map[string]interface{} {
	before := b.PaidPrincipal + b.PaidInterest
	after := before + paidNow
	out := []map[string]interface{}{}
	var prev int64
	for _, row := range b.Rows {
		total := row.Total()
		coveredBefore := min(max(before-prev, 0), total)
		coveredAfter := min(max(after-prev, 0), total)
		prev += total
		if coveredAfter <= coveredBefore {
			continue
		}
		out = append(out, map[string]interface{}{
			"seq": row.Seq, "due": row.Due.Format("2006-01-02"), "total": total,
			"paid_now": coveredAfter - coveredBefore, "paid_after": coveredAfter, "settled": coveredAfter == total,
		})
	}
	return out
}

func recalcSummary(plan recalcPlan) map[string]interface{} {
	sum := func(rows []loan.Row) (interest int64) {
		for _, r := range rows {
			interest += r.Interest
		}
		return
	}
	first := func(rows []loan.Row) int64 {
		if len(rows) == 0 {
			return 0
		}
		return rows[0].Total()
	}
	return map[string]interface{}{
		"old_count": len(plan.Replaced), "old_installment": first(plan.Replaced), "old_interest": sum(plan.Replaced),
		"new_count": len(plan.New), "new_installment": first(plan.New), "new_interest": sum(plan.New),
	}
}
