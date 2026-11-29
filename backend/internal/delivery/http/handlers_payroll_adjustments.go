package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/payroll"
)

func (s *Server) periodStatus(companyID, periodID string) (string, bool) {
	var st string
	err := s.DB.QueryRow(`SELECT status FROM payroll_periods WHERE id = $1::uuid AND company_id = $2`, periodID, companyID).Scan(&st)
	return st, err == nil
}

func (s *Server) HandleListAdjustments(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	if _, _, _, ok := s.periodGuard(w, r); !ok {
		return
	}
	s.respondList(w, `
		SELECT a.id::text, a.employee_external_id, COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = a.company_id AND es.employee_external_id = a.employee_external_id AND es.period_id IS NULL), a.employee_external_id),
		       a.kind, a.label, a.amount::text, a.reason, COALESCE(u.name, '-'), to_char(a.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
		       (a.cancelled_at IS NOT NULL)::text, COALESCE(a.cancel_reason, ''), COALESCE(cu.name, '')
		FROM payroll_adjustments a LEFT JOIN users u ON u.id = a.created_by LEFT JOIN users cu ON cu.id = a.cancelled_by
		WHERE a.company_id = $1 AND a.period_id = $2::uuid AND ($3 = '' OR a.employee_external_id = $3) ORDER BY a.created_at DESC`,
		[]string{"id", "employee_id", "employee_name", "kind", "label", "amount", "reason", "created_by", "created_at", "cancelled", "cancel_reason", "cancelled_by"},
		c.CompanyID, chi.URLParam(r, "id"), r.URL.Query().Get("employee"))
}

func (s *Server) HandleCreateAdjustment(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	periodID := chi.URLParam(r, "id")
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Kind       string `json:"kind"`
		Label      string `json:"label"`
		Amount     int64  `json:"amount"`
		Reason     string `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	adj := payroll.Adjustment{Kind: in.Kind, Label: in.Label, Amount: in.Amount, Reason: in.Reason}
	if err := adj.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	status, ok := s.periodStatus(c.CompanyID, periodID)
	if !ok {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return
	}
	if status != string(payroll.StatusDraft) && status != string(payroll.StatusCalculated) {
		writeError(w, http.StatusConflict, "Penyesuaian hanya dapat ditambah saat periode berstatus draf atau dihitung. Kembalikan periode lebih dulu.")
		return
	}
	var active bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active)`, c.CompanyID, in.EmployeeID), &active); err != nil {
		internalError(w, r, err)
		return
	}
	if !active {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}
	var id string
	if err := s.DB.QueryRow(`INSERT INTO payroll_adjustments (company_id, period_id, employee_external_id, kind, label, amount, reason, created_by)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8) RETURNING id::text`, c.CompanyID, periodID, in.EmployeeID, adj.Kind, adj.Label, adj.Amount, adj.Reason, c.UserID).Scan(&id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan penyesuaian")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "ADD_PAYROLL_ADJUSTMENT", "PayrollPeriod", periodID, map[string]interface{}{"employee": in.EmployeeID, "kind": adj.Kind, "amount": adj.Amount, "reason": adj.Reason}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Penyesuaian dicatat. Hitung ulang periode agar masuk ke slip gaji.", "id": id})
}

func (s *Server) HandleCancelAdjustment(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	reason, ok := requireReason(w, r)
	if !ok {
		return
	}
	status, found := s.periodStatus(c.CompanyID, chi.URLParam(r, "id"))
	if !found {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return
	}
	if status != string(payroll.StatusDraft) && status != string(payroll.StatusCalculated) {
		writeError(w, http.StatusConflict, "Penyesuaian hanya dapat dibatalkan saat periode berstatus draf atau dihitung")
		return
	}
	res, err := s.DB.Exec(`UPDATE payroll_adjustments SET cancelled_at = CURRENT_TIMESTAMP, cancelled_by = $1, cancel_reason = $2
		WHERE id = $3::uuid AND period_id = $4::uuid AND company_id = $5 AND cancelled_at IS NULL`, c.UserID, reason, chi.URLParam(r, "adjId"), chi.URLParam(r, "id"), c.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Penyesuaian tidak ditemukan atau sudah dibatalkan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CANCEL_PAYROLL_ADJUSTMENT", "PayrollPeriod", chi.URLParam(r, "id"), map[string]interface{}{"adjustment": chi.URLParam(r, "adjId"), "reason": reason}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Penyesuaian dibatalkan. Hitung ulang periode agar slip gaji ikut berubah."})
}

// HandlePeriodChanges reports what changed since the last calculation, so a stale result is never mistaken for a current one.
func (s *Server) HandlePeriodChanges(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	periodID, _, _, ok := s.periodGuard(w, r)
	if !ok {
		return
	}
	runAt, found, err := periodChangesSince(s.DB, c.CompanyID, periodID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if runAt == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"calculated": false, "stale": false, "changes": []interface{}{}})
		return
	}
	changes := []map[string]interface{}{}
	for _, f := range found {
		changes = append(changes, map[string]interface{}{"label": f.Label, "count": f.Count})
	}
	total := len(found)
	writeJSON(w, http.StatusOK, map[string]interface{}{"calculated": true, "run_at": runAt.In(jakarta()).Format("2006-01-02 15:04"), "stale": total > 0, "changes": changes})
}
