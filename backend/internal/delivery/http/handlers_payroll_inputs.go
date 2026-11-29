package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

// Only components the payroll engine maps explicitly; any other code would be treated as a deduction.
var inputComponents = []struct{ Code, Name string }{
	{"OVERTIME", "Uang lembur"},
	{"BONUS_KPI", "Bonus kinerja (KPI)"},
	{"THR", "Tunjangan hari raya (THR)"},
	{"BONUS", "Bonus"},
	{"REIMBURSEMENT", "Reimbursement"},
	{"DED_LOAN", "Cicilan pinjaman"},
	{"DED_UNPAID_LEAVE", "Potongan cuti tidak berbayar"},
}

func isInputComponent(code string) bool {
	for _, c := range inputComponents {
		if c.Code == code {
			return true
		}
	}
	return false
}

type periodInfo struct {
	status string
	start  time.Time
	end    time.Time
}

// lockEditablePeriod loads the period under a row lock and requires that inputs can still change.
func lockEditablePeriod(tx *sql.Tx, periodID, companyID string) (periodInfo, int, string) {
	var p periodInfo
	err := tx.QueryRow(`SELECT status, start_date, end_date FROM payroll_periods
		WHERE id = $1 AND company_id = $2 FOR UPDATE`, periodID, companyID).Scan(&p.status, &p.start, &p.end)
	if err == sql.ErrNoRows {
		return p, http.StatusNotFound, "Periode payroll tidak ditemukan"
	}
	if err != nil {
		return p, http.StatusBadRequest, "Periode tidak valid"
	}
	if s := payroll.PeriodStatus(p.status); s != payroll.StatusDraft && s != payroll.StatusCalculated {
		return p, http.StatusConflict, "Input hanya dapat diubah sebelum review. Kembalikan periode ke tahap dihitung terlebih dahulu."
	}
	return p, 0, ""
}

func (s *Server) HandleListPeriodInputs(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if _, _, _, ok := s.periodGuard(w, r); !ok {
		return
	}
	rows, err := s.DB.Query(`
		SELECT vi.id::text, vi.employee_external_id,
		       COALESCE((SELECT es.name FROM employee_snapshots es WHERE es.company_id = pp.company_id
		                 AND es.employee_external_id = vi.employee_external_id AND es.period_id IS NULL), vi.employee_external_id),
		       pc.code, pc.name, vi.amount, vi.source, COALESCE(vi.notes, '')
		FROM variable_inputs vi
		JOIN payroll_periods pp ON pp.id = vi.period_id
		JOIN pay_components pc ON pc.id = vi.pay_component_id
		WHERE vi.period_id = $1 AND pp.company_id = $2
		ORDER BY vi.created_at DESC`, chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Periode tidak valid")
		return
	}
	defer rows.Close()

	type row struct {
		ID, EmployeeID, EmployeeName, Code, Component, Source, Notes string
		Amount                                                       int64
	}
	list := []map[string]any{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.ID, &x.EmployeeID, &x.EmployeeName, &x.Code, &x.Component, &x.Amount, &x.Source, &x.Notes); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat input")
			return
		}
		list = append(list, map[string]any{
			"id": x.ID, "employee_id": x.EmployeeID, "employee_name": x.EmployeeName, "component_code": x.Code,
			"component": x.Component, "amount": x.Amount, "source": x.Source, "notes": x.Notes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "components": inputComponents})
}

func (s *Server) HandleAddPeriodInput(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := chi.URLParam(r, "id")

	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Code       string `json:"component_code"`
		Amount     int64  `json:"amount"`
		Notes      string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if in.Code == "DED_LOAN" {
		writeError(w, http.StatusBadRequest, "Potongan pinjaman tidak dapat diinput manual. Catat lewat modul Pinjaman lalu tarik cicilan dengan tombol sinkronisasi.")
		return
	}
	if !isInputComponent(in.Code) {
		writeError(w, http.StatusBadRequest, "Komponen tidak didukung")
		return
	}
	if in.Amount < 1 || in.Amount > maxSalary {
		writeError(w, http.StatusBadRequest, "Nominal harus bilangan bulat rupiah yang valid")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, code, msg := lockEditablePeriod(tx, periodID, claims.CompanyID); code != 0 {
		writeError(w, code, msg)
		return
	}
	var exists bool
	if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1
		AND employee_external_id = $2 AND period_id IS NULL AND is_active)`, claims.CompanyID, in.EmployeeID), &exists); err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}
	var id string
	err = tx.QueryRow(`
		INSERT INTO variable_inputs (id, period_id, employee_external_id, pay_component_id, amount, source, notes)
		SELECT uuid_generate_v4(), $1, $2, pc.id, $3, 'manual', NULLIF($4, '')
		FROM pay_components pc WHERE pc.company_id = $5 AND pc.code = $6 RETURNING id::text`,
		periodID, in.EmployeeID, in.Amount, strings.TrimSpace(in.Notes), claims.CompanyID, in.Code).Scan(&id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Komponen payroll belum disiapkan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan input")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "ADD_PAYROLL_INPUT", "PayrollPeriod", periodID,
		map[string]any{"employee": in.EmployeeID, "component": in.Code, "amount": in.Amount}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Input ditambahkan", "id": id})
}

func (s *Server) HandleDeletePeriodInput(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := chi.URLParam(r, "id")

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, code, msg := lockEditablePeriod(tx, periodID, claims.CompanyID); code != 0 {
		writeError(w, code, msg)
		return
	}
	res, err := tx.Exec(`DELETE FROM variable_inputs WHERE id = $1::uuid AND period_id = $2`, chi.URLParam(r, "inputId"), periodID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Input tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Input tidak ditemukan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghapus input")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "DELETE_PAYROLL_INPUT", "PayrollPeriod", periodID,
		map[string]any{"input": chi.URLParam(r, "inputId")}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Input dihapus"})
}

// HandleSyncPeriodInputs pulls approved overtime and reimbursement dated inside the period.
// A request is consumed once (unique source/ref), so running it again adds nothing.
func (s *Server) HandleSyncPeriodInputs(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := chi.URLParam(r, "id")

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	period, code, msg := lockEditablePeriod(tx, periodID, claims.CompanyID)
	if code != 0 {
		writeError(w, code, msg)
		return
	}

	type request struct {
		id, ext, kind string
		amount        int64
		hours         float64
		date          time.Time
	}
	rows, err := tx.Query(`
		SELECT r.id::text, r.employee_external_id, r.type, COALESCE(r.amount, 0), COALESCE(r.hours, 0)::float8, r.request_date
		FROM employee_requests r
		WHERE r.company_id = $1 AND r.status = 'approved' AND r.type IN ('overtime', 'reimbursement')
		  AND r.request_date BETWEEN $2 AND $3
		  AND NOT EXISTS (SELECT 1 FROM variable_inputs vi WHERE vi.source = 'request' AND vi.source_ref_id = r.id::text)
		ORDER BY r.request_date`, claims.CompanyID, period.start, period.end)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca pengajuan")
		return
	}
	var pending []request
	for rows.Next() {
		var q request
		if err := rows.Scan(&q.id, &q.ext, &q.kind, &q.amount, &q.hours, &q.date); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "Gagal membaca pengajuan")
			return
		}
		pending = append(pending, q)
	}
	rows.Close()

	cfgValues := s.loadSettings(claims.CompanyID)
	cfg := overtimeConfigFrom(cfgValues)
	saturdayRest, _ := cfgValues["overtime.saturday_is_rest_day"].(bool)

	var verifier *overtimeVerifier
	if v, _ := cfgValues[settingOvertimeVerify].(string); v == overtimeCapToAttendance {
		if verifier, err = newOvertimeVerifier(tx, claims.CompanyID, cfgValues, period.start, period.end); err != nil {
			internalError(w, r, err)
			return
		}
	}
	var capped []map[string]any
	unpaid := 0

	synced := 0
	for _, q := range pending {
		code, amount, note := "REIMBURSEMENT", q.amount, "Reimbursement disetujui"
		if q.kind == "overtime" {
			capNote := ""
			if verifier != nil {
				v := verifier.verify(q.ext, q.date, q.hours)
				if v.paidMinutes < v.approvedMinutes {
					capped = append(capped, map[string]any{"request_id": q.id, "employee": q.ext, "date": q.date.Format(dateLayout),
						"approved_minutes": v.approvedMinutes, "paid_minutes": v.paidMinutes, "reason": v.reason})
					if v.paidMinutes == 0 {
						unpaid++
					}
				}
				q.hours = float64(v.paidMinutes) / 60
				if v.paidMinutes < v.approvedMinutes {
					capNote = " (dibatasi absensi: disetujui " + hoursText(v.approvedMinutes) + ", dibayar " + hoursText(v.paidMinutes) + "; " + v.reason + ")"
				}
			}
			var base int64
			if err := scanOptional(tx.QueryRow(`SELECT base_salary FROM salary_structures WHERE company_id = $1 AND employee_external_id = $2
				AND effective_start_date <= $3 ORDER BY effective_start_date DESC LIMIT 1`, claims.CompanyID, q.ext, q.date), &base); err != nil {
				internalError(w, r, err)
				return
			}
			res := overtime.Calculate(base, []overtime.OvertimeEntry{{DayType: overtime.DayTypeFor(q.date, saturdayRest), Hours: q.hours}}, cfg)
			code, amount, note = "OVERTIME", res.TotalAmount, "Lembur disetujui"+capNote
		}
		if amount <= 0 {
			continue
		}
		res, err := tx.Exec(`
			INSERT INTO variable_inputs (id, period_id, employee_external_id, pay_component_id, amount, source, source_ref_id, notes)
			SELECT uuid_generate_v4(), $1, $2, pc.id, $3, 'request', $4, $5
			FROM pay_components pc WHERE pc.company_id = $6 AND pc.code = $7
			ON CONFLICT DO NOTHING`, periodID, q.ext, amount, q.id, note, claims.CompanyID, code)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan input")
			return
		}
		if n, _ := res.RowsAffected(); n > 0 {
			synced++
		}
	}
	loans, err := pullLoanInstallments(tx, periodID, claims.CompanyID, period.end)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menarik cicilan pinjaman")
		return
	}
	synced += loans
	if err := RecordAuditLogTx(tx, claims.UserID, "SYNC_PAYROLL_INPUTS", "PayrollPeriod", periodID,
		map[string]any{"synced": synced, "overtime_capped": capped}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan input")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":         "Pengajuan yang disetujui dan cicilan pinjaman berhasil ditarik ke periode",
		"synced_count":    synced,
		"overtime_capped": len(capped),
		"overtime_unpaid": unpaid,
	})
}

func (s *Server) HandleMarkPaid(w http.ResponseWriter, r *http.Request) {
	s.runPeriodTransition(w, r, periodTransition{
		to:      payroll.StatusPaid,
		action:  "MARK_PAYROLL_PAID",
		message: "Periode payroll ditandai sudah dibayar",
		apply: func(tx *sql.Tx, periodID string, c *auth.Claims) error {
			if err := requireDifferentActor(tx, periodID, c, "approved_by", "menyetujui", "menandai dibayar"); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE payroll_periods SET status = 'paid', updated_at = CURRENT_TIMESTAMP WHERE id = $1`, periodID)
			return err
		},
	})
}
