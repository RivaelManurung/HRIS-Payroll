package http

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

type CalendarEvent struct {
	ID                 string  `json:"id"`
	EmployeeExternalID string  `json:"employee_external_id"`
	EmployeeName       string  `json:"employee_name"`
	Department         string  `json:"department"`
	LeaveTypeName      string  `json:"leave_type_name"`
	StartDate          string  `json:"start_date"`
	EndDate            string  `json:"end_date"`
	TotalDays          float64 `json:"total_days"`
	Status             string  `json:"status"`
	Reason             string  `json:"reason"`
}

// HandleLeaveCalendar returns leave requests within a date range for the team calendar
func (s *Server) HandleLeaveCalendar(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	startStr := r.URL.Query().Get("start_date")
	endStr := r.URL.Query().Get("end_date")
	dept := r.URL.Query().Get("department")

	if startStr == "" {
		startStr = time.Now().AddDate(0, -1, 0).Format("2006-01-02")
	}
	if endStr == "" {
		endStr = time.Now().AddDate(0, 2, 0).Format("2006-01-02")
	}

	query := `
		SELECT lr.id::text, lr.employee_external_id,
		       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = lr.company_id AND es.employee_external_id = lr.employee_external_id AND es.period_id IS NULL LIMIT 1), lr.employee_external_id),
		       COALESCE((SELECT es.department FROM employee_snapshots es WHERE es.company_id = lr.company_id AND es.employee_external_id = lr.employee_external_id AND es.period_id IS NULL LIMIT 1), '-'),
		       lt.name, to_char(lr.start_date, 'YYYY-MM-DD'), to_char(lr.end_date, 'YYYY-MM-DD'),
		       lr.total_days, lr.status, lr.reason
		FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.company_id = $1 AND lr.status IN ('approved', 'pending')
		  AND lr.end_date >= $2::date AND lr.start_date <= $3::date`

	args := []interface{}{claims.CompanyID, startStr, endStr}
	if dept != "" && dept != "all" {
		query += ` AND lr.employee_external_id IN (SELECT es.employee_external_id FROM employee_snapshots es WHERE es.company_id = lr.company_id AND es.department = $4 AND es.period_id IS NULL)`
		args = append(args, dept)
	}
	query += ` ORDER BY lr.start_date ASC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	events := []CalendarEvent{}
	for rows.Next() {
		var ev CalendarEvent
		if err := rows.Scan(&ev.ID, &ev.EmployeeExternalID, &ev.EmployeeName, &ev.Department, &ev.LeaveTypeName, &ev.StartDate, &ev.EndDate, &ev.TotalDays, &ev.Status, &ev.Reason); err == nil {
			events = append(events, ev)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"events": events})
}

// HandleLeaveAccrue generates periodic leave accrual entries for eligible employees
func (s *Server) HandleLeaveAccrue(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		LeaveTypeID string  `json:"leave_type_id"`
		Amount      float64 `json:"amount"` // e.g. 1.0 day monthly or 12.0 days annual
		Notes       string  `json:"notes"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Amount <= 0 {
		in.Amount = 1.0 // Default 1 day/month
	}
	if in.Notes == "" {
		in.Notes = fmt.Sprintf("Akrual cuti berkala - %s", time.Now().Format("Januari 2006"))
	}

	// If no leave type specified, pick the default Annual Leave (Cuti Tahunan)
	if in.LeaveTypeID == "" {
		_ = s.DB.QueryRow(`SELECT id::text FROM leave_types WHERE company_id = $1 AND is_paid = true ORDER BY created_at ASC LIMIT 1`, claims.CompanyID).Scan(&in.LeaveTypeID)
	}

	if in.LeaveTypeID == "" {
		writeError(w, http.StatusBadRequest, "Jenis cuti tidak ditemukan")
		return
	}

	// Fetch active employees
	rows, err := s.DB.Query(`
		SELECT DISTINCT employee_external_id
		FROM employee_snapshots
		WHERE company_id = $1 AND is_active = true AND period_id IS NULL`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat data karyawan")
		return
	}
	defer rows.Close()

	var empIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			empIDs = append(empIDs, id)
		}
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	inserted := 0
	for _, empID := range empIDs {
		_, err := tx.Exec(`
			INSERT INTO leave_balance_ledgers (
				company_id, employee_external_id, leave_type_id, transaction_type, amount, notes
			) VALUES ($1, $2, $3::uuid, 'accrual', $4, $5)`,
			claims.CompanyID, empID, in.LeaveTypeID, in.Amount, in.Notes)
		if err == nil {
			inserted++
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat akrual cuti")
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "ACCRUE_LEAVE_BALANCE", "LeaveBalanceLedger", in.LeaveTypeID, map[string]interface{}{"count": inserted, "amount": in.Amount}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("Berhasil melakukan akrual cuti untuk %d karyawan", inserted),
		"count":   inserted,
	})
}

// HandleLeaveJointLeave deducts mandatory Cuti Bersama from annual leave balance of active employees
func (s *Server) HandleLeaveJointLeave(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		HolidayName string  `json:"holiday_name"`
		Date        string  `json:"date"`
		Days        float64 `json:"days"` // usually 1.0
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Days <= 0 {
		in.Days = 1.0
	}
	if strings.TrimSpace(in.HolidayName) == "" {
		in.HolidayName = "Cuti Bersama Nasional"
	}

	// Find annual leave type
	var annualLeaveTypeID string
	err := s.DB.QueryRow(`
		SELECT id::text FROM leave_types
		WHERE company_id = $1 AND is_paid = true
		ORDER BY created_at ASC LIMIT 1`, claims.CompanyID).Scan(&annualLeaveTypeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Jenis cuti tahunan tidak ditemukan")
		return
	}

	rows, err := s.DB.Query(`
		SELECT DISTINCT employee_external_id
		FROM employee_snapshots
		WHERE company_id = $1 AND is_active = true AND period_id IS NULL`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat karyawan")
		return
	}
	defer rows.Close()

	var empIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			empIDs = append(empIDs, id)
		}
	}

	note := fmt.Sprintf("Potongan Cuti Bersama: %s (%s)", in.HolidayName, in.Date)
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	deducted := 0
	for _, empID := range empIDs {
		_, err := tx.Exec(`
			INSERT INTO leave_balance_ledgers (
				company_id, employee_external_id, leave_type_id, transaction_type, amount, notes
			) VALUES ($1, $2, $3::uuid, 'usage', $4, $5)`,
			claims.CompanyID, empID, annualLeaveTypeID, -in.Days, note)
		if err == nil {
			deducted++
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memproses potongan cuti bersama")
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "DEDUCT_JOINT_LEAVE", "LeaveBalanceLedger", annualLeaveTypeID, map[string]interface{}{"count": deducted, "name": in.HolidayName}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("Potongan cuti bersama berhasil diterapkan ke %d karyawan", deducted),
		"count":   deducted,
	})
}

// HandleLeaveCarryOverExpiry handles annual carry-over limits and balance expiry
func (s *Server) HandleLeaveCarryOverExpiry(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		CarryOverLimit float64 `json:"carry_over_limit"` // e.g. max 6 days carried over
	}
	if !decodeBody(w, r, &in) {
		return
	}

	var annualLeaveTypeID string
	err := s.DB.QueryRow(`
		SELECT id::text FROM leave_types
		WHERE company_id = $1 AND is_paid = true
		ORDER BY created_at ASC LIMIT 1`, claims.CompanyID).Scan(&annualLeaveTypeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Jenis cuti tahunan tidak ditemukan")
		return
	}

	// Calculate sum of balance per employee
	rows, err := s.DB.Query(`
		SELECT employee_external_id, COALESCE(SUM(amount), 0)
		FROM leave_balance_ledgers
		WHERE company_id = $1 AND leave_type_id = $2::uuid
		GROUP BY employee_external_id
		HAVING SUM(amount) > $3`, claims.CompanyID, annualLeaveTypeID, in.CarryOverLimit)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()

	type empExpiry struct {
		ext     string
		balance float64
	}
	var toExpire []empExpiry
	for rows.Next() {
		var e empExpiry
		if err := rows.Scan(&e.ext, &e.balance); err == nil {
			toExpire = append(toExpire, e)
		}
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal transaksi")
		return
	}
	defer tx.Rollback()

	expiredCount := 0
	for _, e := range toExpire {
		excess := e.balance - in.CarryOverLimit
		if excess > 0 {
			_, err := tx.Exec(`
				INSERT INTO leave_balance_ledgers (
					company_id, employee_external_id, leave_type_id, transaction_type, amount, notes
				) VALUES ($1, $2, $3::uuid, 'expiry', $4, 'Penyesuaian batas carry-over / hangus akhir periode')`,
				claims.CompanyID, e.ext, annualLeaveTypeID, -excess)
			if err == nil {
				expiredCount++
			}
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat kadaluarsa saldo cuti")
		return
	}

	RecordAuditLog(s.DB, claims.UserID, "EXPIRE_LEAVE_CARRYOVER", "LeaveBalanceLedger", annualLeaveTypeID, map[string]interface{}{"count": expiredCount}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("Saldo lebih di atas batas carry-over (%.0f hari) berhasil dihanguskan untuk %d karyawan", in.CarryOverLimit, expiredCount),
		"count":   expiredCount,
	})
}
