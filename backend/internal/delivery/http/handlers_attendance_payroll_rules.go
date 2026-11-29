package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const (
	maxDeductionRules = 2
	maxAllowanceRules = 10
	previewRowLimit   = 20
)

type ruleVersionView struct {
	Version    string                     `json:"version"`
	CreatedAt  string                     `json:"created_at"`
	CreatedBy  string                     `json:"created_by"`
	Deductions []attendance.DeductionRule `json:"deductions"`
	Allowances []attendance.AllowanceRule `json:"allowances"`
}

// loadRuleVersions lists every version of the company, newest first, with its rules, in three reads.
func loadRuleVersions(q execer, companyID string) ([]ruleVersionView, error) {
	rows, err := q.Query(`SELECT v.effective_start::text, v.created_at::text, COALESCE(u.name, '')
		FROM attendance_rule_versions v LEFT JOIN users u ON u.id = v.created_by
		WHERE v.company_id = $1 ORDER BY v.effective_start DESC`, companyID)
	if err != nil {
		return nil, err
	}
	versions := []ruleVersionView{}
	index := map[string]int{}
	for rows.Next() {
		var v ruleVersionView
		if err := rows.Scan(&v.Version, &v.CreatedAt, &v.CreatedBy); err != nil {
			rows.Close()
			return nil, err
		}
		v.Deductions, v.Allowances = []attendance.DeductionRule{}, []attendance.AllowanceRule{}
		index[v.Version] = len(versions)
		versions = append(versions, v)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	drows, err := q.Query(`SELECT effective_start::text, kind, method, value, grace_minutes, monthly_cap FROM attendance_deduction_rules
		WHERE company_id = $1 ORDER BY effective_start DESC, kind`, companyID)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var ver string
		var r attendance.DeductionRule
		var cap *int64
		if err := drows.Scan(&ver, &r.Kind, &r.Method, &r.Value, &r.GraceMinutes, &cap); err != nil {
			drows.Close()
			return nil, err
		}
		r.MonthlyCap = cap
		i := index[ver]
		versions[i].Deductions = append(versions[i].Deductions, r)
	}
	if err := closeRows(drows); err != nil {
		return nil, err
	}
	arows, err := q.Query(`SELECT effective_start::text, name, amount, applies_to FROM attendance_allowance_rules
		WHERE company_id = $1 ORDER BY effective_start DESC, name`, companyID)
	if err != nil {
		return nil, err
	}
	for arows.Next() {
		var ver string
		var r attendance.AllowanceRule
		if err := arows.Scan(&ver, &r.Name, &r.Amount, &r.AppliesTo); err != nil {
			arows.Close()
			return nil, err
		}
		i := index[ver]
		versions[i].Allowances = append(versions[i].Allowances, r)
	}
	return versions, closeRows(arows)
}

// ruleBounds is the earliest effective date a new version may take: after the newest version and after the last
// locked or paid period, whose payslips must never see different rules.
func ruleBounds(q execer, companyID string) (latest, lockedEnd string, err error) {
	var l, e *string
	if err = scanOptional(q.QueryRow(`SELECT max(effective_start)::text FROM attendance_rule_versions WHERE company_id = $1`, companyID), &l); err != nil {
		return
	}
	if err = scanOptional(q.QueryRow(`SELECT max(end_date)::text FROM payroll_periods WHERE company_id = $1 AND status IN ('locked', 'paid')`, companyID), &e); err != nil {
		return
	}
	if l != nil {
		latest = *l
	}
	if e != nil {
		lockedEnd = *e
	}
	return
}

func nextDay(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, 1).Format(dateLayout)
}

// HandleGetAttendancePayrollRules shows the rules in force today and the whole version history.
func (s *Server) HandleGetAttendancePayrollRules(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	today := businessDate(s.now(), s.companyZone(claims.CompanyID))
	current, err := loadAttendanceRuleSetOn(s.DB, claims.CompanyID, today)
	if err != nil {
		internalError(w, r, err)
		return
	}
	versions, err := loadRuleVersions(s.DB, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	latest, lockedEnd, err := ruleBounds(s.DB, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	earliest := ""
	for _, d := range []string{latest, lockedEnd} {
		if n := nextDay(d); n > earliest {
			earliest = n
		}
	}
	cfg := s.loadSettings(claims.CompanyID)
	integration, _ := cfg[settingPayrollIntegration].(string)
	writeJSON(w, http.StatusOK, map[string]any{
		"integration": integration, "current": current, "versions": versions, "earliest_effective": earliest,
	})
}

type ruleVersionInput struct {
	EffectiveStart string                     `json:"effective_start"`
	Month          string                     `json:"month"`
	Deductions     []attendance.DeductionRule `json:"deductions"`
	Allowances     []attendance.AllowanceRule `json:"allowances"`
}

// validate checks the rules themselves and returns the first problem in Indonesian.
func (in ruleVersionInput) validate() string {
	if len(in.Deductions) > maxDeductionRules || len(in.Allowances) > maxAllowanceRules {
		return "Terlalu banyak aturan dalam satu versi"
	}
	seenKind := map[string]bool{}
	for _, d := range in.Deductions {
		if err := d.Validate(); err != nil {
			return err.Error()
		}
		if seenKind[d.Kind] {
			return "Setiap jenis potongan hanya boleh satu kali dalam satu versi"
		}
		seenKind[d.Kind] = true
	}
	seenName := map[string]bool{}
	for _, a := range in.Allowances {
		if err := a.Validate(); err != nil {
			return err.Error()
		}
		if seenName[a.Name] {
			return "Nama tunjangan tidak boleh kembar dalam satu versi"
		}
		seenName[a.Name] = true
	}
	return ""
}

// HandleCreateAttendancePayrollRules appends a version. Versions are never edited: a correction is a later version.
func (s *Server) HandleCreateAttendancePayrollRules(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in ruleVersionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	start, err := time.Parse(dateLayout, in.EffectiveStart)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal efektif tidak valid (gunakan YYYY-MM-DD)")
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	// Two administrators adding a version at once would each pass the date check; the lock makes the second see the first.
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('attendance_rules:' || $1))`, claims.CompanyID); err != nil {
		internalError(w, r, err)
		return
	}
	latest, lockedEnd, err := ruleBounds(tx, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if latest != "" && in.EffectiveStart <= latest {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Tanggal efektif harus setelah versi terakhir (%s). Aturan lama tidak diubah; versi baru menggantikannya mulai tanggal efektif.", latest))
		return
	}
	if lockedEnd != "" && in.EffectiveStart <= lockedEnd {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Tanggal efektif harus setelah periode payroll terkunci terakhir (berakhir %s), agar slip yang sudah final tidak berubah.", lockedEnd))
		return
	}
	if _, err := tx.Exec(`INSERT INTO attendance_rule_versions (company_id, effective_start, created_by) VALUES ($1, $2, $3)`, claims.CompanyID, start, claims.UserID); err != nil {
		internalError(w, r, err)
		return
	}
	for _, d := range in.Deductions {
		if _, err := tx.Exec(`INSERT INTO attendance_deduction_rules (company_id, effective_start, kind, method, value, grace_minutes, monthly_cap, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, claims.CompanyID, start, d.Kind, d.Method, d.Value, d.GraceMinutes, d.MonthlyCap, claims.UserID); err != nil {
			internalError(w, r, err)
			return
		}
	}
	for _, a := range in.Allowances {
		if _, err := tx.Exec(`INSERT INTO attendance_allowance_rules (company_id, effective_start, name, amount, applies_to, created_by)
			VALUES ($1, $2, $3, $4, $5, $6)`, claims.CompanyID, start, a.Name, a.Amount, a.AppliesTo, claims.UserID); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CREATE_ATTENDANCE_PAYROLL_RULES", "Company", claims.CompanyID, map[string]any{
		"effective_start": in.EffectiveStart, "deductions": in.Deductions, "allowances": in.Allowances,
	}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Versi aturan payroll absensi ditambahkan", "version": in.EffectiveStart})
}

type previewRow struct {
	EmployeeID string             `json:"employee_id"`
	Name       string             `json:"name"`
	Department string             `json:"department"`
	Summary    attendance.Summary `json:"summary"`
	Deduction  int64              `json:"deduction"`
	Allowance  int64              `json:"allowance"`
}

// HandlePreviewAttendancePayrollRules prices a proposed version against one month of real attendance. It reads only.
func (s *Server) HandlePreviewAttendancePayrollRules(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in ruleVersionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	month := in.Month
	if month == "" {
		month = businessDate(s.now(), s.companyZone(claims.CompanyID)).AddDate(0, -1, 0).Format("2006-01")
	}
	from, to, ok := monthRange(month)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bulan tidak valid")
		return
	}
	proposed := attendance.RuleSet{Deductions: in.Deductions, Allowances: in.Allowances}
	m, err := s.loadMonthAttendance(claims.CompanyID, "", from, to, &proposed)
	if err != nil {
		internalError(w, r, err)
		return
	}
	people, names, err := s.listActiveEmployees(claims.CompanyID, to)
	if err != nil {
		internalError(w, r, err)
		return
	}
	salaries, _, err := salariesAt(s.DB, claims.CompanyID, to, names)
	if err != nil {
		internalError(w, r, err)
		return
	}
	rows := make([]previewRow, 0, len(people))
	var totalDed, totalAllow int64
	affected := 0
	for _, p := range people {
		snap := m.estimate(p.ID, salaries[p.ID])
		totalDed += snap.DeductionTotal
		totalAllow += snap.AllowanceTotal
		if snap.DeductionTotal > 0 || snap.AllowanceTotal > 0 {
			affected++
		}
		rows = append(rows, previewRow{p.ID, p.Name, p.Department, snap.Summary, snap.DeductionTotal, snap.AllowanceTotal})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Deduction != rows[j].Deduction {
			return rows[i].Deduction > rows[j].Deduction
		}
		return rows[i].Name < rows[j].Name
	})
	if len(rows) > previewRowLimit {
		rows = rows[:previewRowLimit]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"month": month, "employees": len(people), "affected": affected,
		"total_deduction": totalDed, "total_allowance": totalAllow, "rows": rows,
	})
}
