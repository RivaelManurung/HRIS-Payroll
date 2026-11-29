package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type periodTransition struct {
	to      payroll.PeriodStatus
	action  string
	message string
	apply   func(tx *sql.Tx, periodID string, claims *auth.Claims) error
}

// runPeriodTransition re-reads the status under a row lock so concurrent callers cannot both pass the check.
func (s *Server) runPeriodTransition(w http.ResponseWriter, r *http.Request, t periodTransition) {
	periodID := chi.URLParam(r, "id")
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var current string
	err = tx.QueryRow(
		`SELECT status FROM payroll_periods WHERE id = $1 AND company_id = $2 FOR UPDATE`,
		periodID, claims.CompanyID,
	).Scan(&current)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca periode")
		return
	}

	from := payroll.PeriodStatus(current)
	if !payroll.CanTransition(from, t.to) {
		writeError(w, http.StatusConflict, "Status periode saat ini ("+current+") tidak dapat diubah ke "+string(t.to))
		return
	}

	if err := t.apply(tx, periodID, claims); err != nil {
		var duty dutyError
		if errors.As(err, &duty) {
			tx.Rollback()
			RecordAuditLog(s.DB, claims.UserID, "SEGREGATION_OF_DUTIES_BLOCKED", "PayrollPeriod", periodID,
				map[string]any{"attempted": t.action, "reason": duty.Error()}, r.RemoteAddr)
			writeError(w, http.StatusForbidden, duty.Error())
			return
		}
		var unapplied unappliedLoanError
		if errors.As(err, &unapplied) {
			tx.Rollback()
			RecordAuditLog(s.DB, claims.UserID, "LOAN_DEDUCTION_UNAPPLIED_REJECTED", "PayrollPeriod", periodID,
				map[string]any{"attempted": t.action, "items": unappliedAudit(unapplied.Items)}, r.RemoteAddr)
		}
		var domainErr flowError
		if errors.As(err, &domainErr) {
			writeError(w, http.StatusConflict, domainErr.Error())
			return
		}
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, t.action, "PayrollPeriod", periodID,
		map[string]any{"from": current, "to": string(t.to)}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": t.message, "status": string(t.to)})
}

func requireItems(tx *sql.Tx, periodID string) error {
	var n int
	err := tx.QueryRow(`
		SELECT COUNT(*) FROM payroll_items pi
		JOIN payroll_runs pr ON pi.run_id = pr.id
		WHERE pr.period_id = $1`, periodID).Scan(&n)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNoCalculation
	}
	return nil
}

type flowError string

func (e flowError) Error() string { return string(e) }

// dutyError is a refused transition under payroll.segregation_of_duties; it maps to 403, not 409.
type dutyError string

func (e dutyError) Error() string { return string(e) }

// requireDifferentActor refuses the step when the actor already performed the earlier step recorded in column
// (a fixed identifier from the callers, never user input) and the company setting is on.
func requireDifferentActor(tx *sql.Tx, periodID string, c *auth.Claims, column, earlier, now string) error {
	cfg, err := loadSettingsOn(tx, c.CompanyID)
	if err != nil {
		return err
	}
	if on, _ := cfg["payroll.segregation_of_duties"].(bool); !on {
		return nil
	}
	var name string
	err = tx.QueryRow(`SELECT u.name FROM payroll_periods p JOIN users u ON u.id = p.`+column+`
		WHERE p.id = $1 AND p.`+column+` = $2`, periodID, c.UserID).Scan(&name)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return dutyError("Pemisahan tugas: " + name + " sudah " + earlier + " periode ini, sehingga tidak boleh " + now + " periode yang sama. Gunakan orang lain, atau nonaktifkan pengaturan pemisahan tugas payroll.")
}

const errNoCalculation = flowError("Belum ada hasil perhitungan untuk periode ini")

func (s *Server) HandleReviewPeriod(w http.ResponseWriter, r *http.Request) {
	s.runPeriodTransition(w, r, periodTransition{
		to:      payroll.StatusReviewed,
		action:  "REVIEW_PAYROLL_PERIOD",
		message: "Periode payroll ditandai selesai direview dan menunggu persetujuan Finance",
		apply: func(tx *sql.Tx, periodID string, c *auth.Claims) error {
			if err := requireItems(tx, periodID); err != nil {
				return err
			}
			if err := requireReadyToAdvance(tx, c.CompanyID, periodID); err != nil {
				return err
			}
			_, err := tx.Exec(`
				UPDATE payroll_periods
				SET status = 'reviewed', reviewed_at = CURRENT_TIMESTAMP, reviewed_by = $1,
				    approved_at = NULL, approved_by = NULL, return_note = NULL, updated_at = CURRENT_TIMESTAMP
				WHERE id = $2`, c.UserID, periodID)
			return err
		},
	})
}

func (s *Server) HandleApprovePeriod(w http.ResponseWriter, r *http.Request) {
	s.runPeriodTransition(w, r, periodTransition{
		to:      payroll.StatusApproved,
		action:  "APPROVE_PAYROLL_PERIOD",
		message: "Payroll disetujui Finance dan siap diterbitkan",
		apply: func(tx *sql.Tx, periodID string, c *auth.Claims) error {
			if err := requireDifferentActor(tx, periodID, c, "reviewed_by", "me-review", "menyetujui"); err != nil {
				return err
			}
			if err := requireReadyToAdvance(tx, c.CompanyID, periodID); err != nil {
				return err
			}
			_, err := tx.Exec(`
				UPDATE payroll_periods
				SET status = 'approved', approved_at = CURRENT_TIMESTAMP, approved_by = $1, updated_at = CURRENT_TIMESTAMP
				WHERE id = $2`, c.UserID, periodID)
			return err
		},
	})
}

func (s *Server) HandleReturnPeriod(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Note) == "" {
		writeError(w, http.StatusBadRequest, "Catatan pengembalian wajib diisi")
		return
	}
	s.runPeriodTransition(w, r, periodTransition{
		to:      payroll.StatusCalculated,
		action:  "RETURN_PAYROLL_PERIOD",
		message: "Periode payroll dikembalikan ke HR untuk diperbaiki",
		apply: func(tx *sql.Tx, periodID string, c *auth.Claims) error {
			_, err := tx.Exec(`
				UPDATE payroll_periods
				SET status = 'calculated', return_note = $1, reviewed_at = NULL, reviewed_by = NULL,
				    approved_at = NULL, approved_by = NULL, updated_at = CURRENT_TIMESTAMP
				WHERE id = $2`, strings.TrimSpace(req.Note), periodID)
			return err
		},
	})
}

// HandleLockPeriod publishes payslips in the same transaction as the status change.
func (s *Server) HandleLockPeriod(w http.ResponseWriter, r *http.Request) {
	s.runPeriodTransition(w, r, periodTransition{
		to:      payroll.StatusLocked,
		action:  "LOCK_PAYROLL_PERIOD",
		message: "Periode payroll dikunci dan slip gaji diterbitkan",
		apply: func(tx *sql.Tx, periodID string, c *auth.Claims) error {
			if err := requireReadyToAdvance(tx, c.CompanyID, periodID); err != nil {
				return err
			}
			if _, err := tx.Exec(`
				UPDATE payroll_periods
				SET status = 'locked', locked_at = CURRENT_TIMESTAMP, locked_by = $1, updated_at = CURRENT_TIMESTAMP
				WHERE id = $2`, c.UserID, periodID); err != nil {
				return err
			}
			_, err := tx.Exec(`
				UPDATE payslips SET published_at = CURRENT_TIMESTAMP
				WHERE payroll_item_id IN (
					SELECT pi.id FROM payroll_items pi
					JOIN payroll_runs pr ON pi.run_id = pr.id
					WHERE pr.period_id = $1)`, periodID)
			if err != nil {
				return err
			}
			return settleLoanInstallments(tx, periodID, c.UserID, r.RemoteAddr)
		},
	})
}
