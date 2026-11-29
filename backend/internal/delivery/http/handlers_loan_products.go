package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/loan"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type loanProductInput struct {
	Name              string  `json:"name"`
	MaxSalaryMultiple float64 `json:"max_salary_multiple"`
	MaxAmount         int64   `json:"max_amount"`
	MaxTenorMonths    int     `json:"max_tenor_months"`
	MinServiceMonths  int     `json:"min_service_months"`
	Method            string  `json:"method"`
	RateBps           int     `json:"rate_bps"`

	PenaltyEnabled       bool   `json:"penalty_enabled"`
	PenaltyKind          string `json:"penalty_kind"`
	PenaltyValue         int64  `json:"penalty_value"`
	PenaltyGraceDays     int    `json:"penalty_grace_days"`
	PenaltyCapPct        int    `json:"penalty_cap_pct"`
	MaxPostponeMonths    int    `json:"max_postpone_months"`
	PayoffDiscountMaxPct int    `json:"payoff_discount_max_pct"`
	EarlyRepayment       string `json:"early_repayment"`
}

type loanProductView struct {
	ID string `json:"id"`
	loanProductInput
	IsActive bool `json:"is_active"`
	InUse    int  `json:"loans_count"`
}

func validateLoanProduct(in *loanProductInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.EarlyRepayment == "" {
		in.EarlyRepayment = loan.EarlyKeepInterest
	}
	if in.PenaltyKind == "" {
		in.PenaltyKind = loan.PenaltyRatePerDay
	}
	switch {
	case in.Name == "":
		return errors.New("Nama jenis pinjaman wajib diisi")
	case len(in.Name) > 120:
		return errors.New("Nama jenis pinjaman terlalu panjang")
	case !loan.Method(in.Method).Valid():
		return errors.New("Metode bunga tidak valid")
	case in.RateBps < 0 || in.RateBps > 10000:
		return errors.New("Bunga harus antara 0 dan 100 persen per tahun")
	case in.Method == string(loan.MethodNone) && in.RateBps != 0:
		return errors.New("Pinjaman tanpa bunga tidak boleh memiliki suku bunga")
	case in.MaxTenorMonths < 1 || in.MaxTenorMonths > 120:
		return errors.New("Tenor maksimal harus antara 1 dan 120 bulan")
	case in.MinServiceMonths < 0:
		return errors.New("Masa kerja minimal tidak boleh negatif")
	case in.MaxSalaryMultiple < 0 || in.MaxSalaryMultiple > 100:
		return errors.New("Batas kelipatan gaji harus antara 0 dan 100")
	case in.MaxAmount < 0 || in.MaxAmount > maxSalary:
		return errors.New("Batas nominal tidak valid")
	case in.PenaltyKind != loan.PenaltyRatePerDay && in.PenaltyKind != loan.PenaltyFlatPerMonth:
		return errors.New("Jenis denda tidak valid")
	case in.PenaltyValue < 0 || (in.PenaltyKind == loan.PenaltyRatePerDay && in.PenaltyValue > 1000) || in.PenaltyValue > maxSalary:
		return errors.New("Nilai denda tidak valid")
	case in.PenaltyEnabled && in.PenaltyValue == 0:
		return errors.New("Isi nilai denda lebih dari 0, atau matikan denda")
	case in.PenaltyGraceDays < 0 || in.PenaltyGraceDays > 365:
		return errors.New("Masa tenggang harus antara 0 dan 365 hari")
	case in.PenaltyCapPct < 0 || in.PenaltyCapPct > 100:
		return errors.New("Batas total denda harus antara 0 dan 100 persen")
	case in.MaxPostponeMonths < 0 || in.MaxPostponeMonths > 24:
		return errors.New("Tunda maksimal harus antara 0 dan 24 bulan")
	case in.EarlyRepayment != loan.EarlyKeepInterest && in.EarlyRepayment != loan.EarlyRecalculate:
		return errors.New("Kebijakan bayar lebih awal tidak valid")
	case in.PayoffDiscountMaxPct < 0 || in.PayoffDiscountMaxPct > 100:
		return errors.New("Diskon pelunasan harus antara 0 dan 100 persen")
	}
	return nil
}

const loanProductSelect = `
	SELECT p.id::text, p.name, p.max_salary_multiple::float8, p.max_amount, p.max_tenor_months, p.min_service_months,
	       p.method, p.rate_bps, p.penalty_enabled, p.penalty_kind, p.penalty_value, p.penalty_grace_days, p.penalty_cap_pct,
	       p.max_postpone_months, p.payoff_discount_max_pct, p.early_repayment, p.is_active, (SELECT COUNT(*) FROM loans l WHERE l.product_id = p.id)
	FROM loan_products p`

func (s *Server) HandleListLoanProducts(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(loanProductSelect+` WHERE p.company_id = $1 ORDER BY p.is_active DESC, p.name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat jenis pinjaman")
		return
	}
	defer rows.Close()
	out := []loanProductView{}
	for rows.Next() {
		var v loanProductView
		if err := rows.Scan(&v.ID, &v.Name, &v.MaxSalaryMultiple, &v.MaxAmount, &v.MaxTenorMonths, &v.MinServiceMonths,
			&v.Method, &v.RateBps, &v.PenaltyEnabled, &v.PenaltyKind, &v.PenaltyValue, &v.PenaltyGraceDays, &v.PenaltyCapPct,
			&v.MaxPostponeMonths, &v.PayoffDiscountMaxPct, &v.EarlyRepayment, &v.IsActive, &v.InUse); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal membaca jenis pinjaman")
			return
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeLoanProduct(w http.ResponseWriter, r *http.Request) (loanProductInput, bool) {
	var in loanProductInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return in, false
	}
	if err := validateLoanProduct(&in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return in, false
	}
	return in, true
}

func (s *Server) HandleCreateLoanProduct(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	in, ok := decodeLoanProduct(w, r)
	if !ok {
		return
	}
	var id string
	err := s.DB.QueryRow(`INSERT INTO loan_products (company_id, name, max_salary_multiple, max_amount, max_tenor_months, min_service_months, method, rate_bps,
		penalty_enabled, penalty_kind, penalty_value, penalty_grace_days, penalty_cap_pct, max_postpone_months, payoff_discount_max_pct, early_repayment)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id::text`,
		claims.CompanyID, in.Name, in.MaxSalaryMultiple, in.MaxAmount, in.MaxTenorMonths, in.MinServiceMonths, in.Method, in.RateBps,
		in.PenaltyEnabled, in.PenaltyKind, in.PenaltyValue, in.PenaltyGraceDays, in.PenaltyCapPct, in.MaxPostponeMonths, in.PayoffDiscountMaxPct, in.EarlyRepayment).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama jenis pinjaman sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan jenis pinjaman")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CREATE_LOAN_PRODUCT", "LoanProduct", id, map[string]interface{}{"name": in.Name, "method": in.Method, "rate_bps": in.RateBps}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Jenis pinjaman dibuat", "id": id})
}

func (s *Server) HandleUpdateLoanProduct(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	in, ok := decodeLoanProduct(w, r)
	if !ok {
		return
	}
	res, err := s.DB.Exec(`UPDATE loan_products SET name = $3, max_salary_multiple = $4, max_amount = $5, max_tenor_months = $6,
		min_service_months = $7, method = $8, rate_bps = $9, penalty_enabled = $10, penalty_kind = $11, penalty_value = $12,
		penalty_grace_days = $13, penalty_cap_pct = $14, max_postpone_months = $15, payoff_discount_max_pct = $16, early_repayment = $17
		WHERE id = $1::uuid AND company_id = $2`,
		id, claims.CompanyID, in.Name, in.MaxSalaryMultiple, in.MaxAmount, in.MaxTenorMonths, in.MinServiceMonths, in.Method, in.RateBps,
		in.PenaltyEnabled, in.PenaltyKind, in.PenaltyValue, in.PenaltyGraceDays, in.PenaltyCapPct, in.MaxPostponeMonths, in.PayoffDiscountMaxPct, in.EarlyRepayment)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama jenis pinjaman sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan jenis pinjaman")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Jenis pinjaman tidak ditemukan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_LOAN_PRODUCT", "LoanProduct", id, map[string]interface{}{"name": in.Name, "method": in.Method, "rate_bps": in.RateBps}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Jenis pinjaman diperbarui"})
}

func (s *Server) HandleDeactivateLoanProduct(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	id := chi.URLParam(r, "id")
	var active bool
	err := s.DB.QueryRow(`UPDATE loan_products SET is_active = FALSE WHERE id = $1::uuid AND company_id = $2 RETURNING is_active`, id, claims.CompanyID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Jenis pinjaman tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menonaktifkan jenis pinjaman")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "DEACTIVATE_LOAN_PRODUCT", "LoanProduct", id, map[string]interface{}{}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Jenis pinjaman dinonaktifkan"})
}
