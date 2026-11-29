package http

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type teamRow struct {
	EmployeeID  string `json:"employee_id"`
	Name        string `json:"name"`
	Department  string `json:"department"`
	Status      string `json:"status"`
	ClockIn     string `json:"clock_in"`
	ClockOut    string `json:"clock_out"`
	LateMinutes int    `json:"late_minutes"`
	Flagged     bool   `json:"flagged"`
}

type employeeRef struct{ ID, Name, Department string }

// listActiveEmployees returns the active pool joined on or before asOf, by name, with an id-to-name map for salary lookups.
func (s *Server) listActiveEmployees(companyID string, asOf time.Time) ([]employeeRef, map[string]string, error) {
	rows, err := s.DB.Query(`SELECT employee_external_id, name, COALESCE(department, '') FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL AND is_active AND join_date <= $2 ORDER BY name, employee_external_id`, companyID, asOf)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []employeeRef
	names := map[string]string{}
	for rows.Next() {
		var e employeeRef
		if err := rows.Scan(&e.ID, &e.Name, &e.Department); err != nil {
			return nil, nil, err
		}
		out = append(out, e)
		names[e.ID] = e.Name
	}
	return out, names, rows.Err()
}

// teamScope resolves who the caller may see: attendance.view holders see the whole company, a supervisor only the
// employees mapped to them. ok is false (and 403 written) for anyone else.
func (s *Server) teamScope(w http.ResponseWriter, r *http.Request, claims *auth.Claims) (supervisorExt string, all, ok bool) {
	if principalFrom(r.Context()).Has(rbac.AttendanceView) {
		return "", true, true
	}
	var n int
	if claims.EmployeeExternalID != "" {
		if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM supervisor_mappings WHERE company_id = $1 AND supervisor_external_id = $2`,
			claims.CompanyID, claims.EmployeeExternalID), &n); err != nil {
			internalError(w, r, err)
			return "", false, false
		}
	}
	if n == 0 {
		writeError(w, http.StatusForbidden, "Halaman ini untuk atasan yang memiliki anggota tim atau petugas kehadiran")
		return "", false, false
	}
	return claims.EmployeeExternalID, false, true
}

// HandleTeamToday shows each employee's attendance today. Counts cover the whole scope; the list honours the filters.
func (s *Server) HandleTeamToday(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	supervisorExt, all, ok := s.teamScope(w, r, claims)
	if !ok {
		return
	}
	loc := s.companyZone(claims.CompanyID)
	today := businessDate(s.now(), loc)
	workday, err := s.isWorkday(claims.CompanyID, today)
	if err != nil {
		internalError(w, r, err)
		return
	}
	leaves, err := loadApprovedLeaves(s.DB, claims.CompanyID, today, today)
	if err != nil {
		internalError(w, r, err)
		return
	}
	rows, err := s.DB.Query(`
		SELECT e.employee_external_id, e.name, COALESCE(e.department, ''), a.clock_in, a.clock_out, COALESCE(a.late_minutes, 0), COALESCE(a.review_status = 'needs_review', FALSE)
		FROM employee_snapshots e
		LEFT JOIN attendance_records a ON a.company_id = e.company_id AND a.employee_external_id = e.employee_external_id AND a.work_date = $2
		WHERE e.company_id = $1 AND e.period_id IS NULL AND e.is_active AND e.join_date <= $2
		  AND ($3 OR e.employee_external_id IN (SELECT employee_external_id FROM supervisor_mappings WHERE company_id = $1 AND supervisor_external_id = $4))
		ORDER BY e.name, e.employee_external_id`, claims.CompanyID, today, all, supervisorExt)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	var items []teamRow
	counts := map[string]int{"total": 0, "late": 0, "flagged": 0}
	departments := map[string]bool{}
	for rows.Next() {
		var t teamRow
		var in, out sql.NullTime
		if err := rows.Scan(&t.EmployeeID, &t.Name, &t.Department, &in, &out, &t.LateMinutes, &t.Flagged); err != nil {
			internalError(w, r, err)
			return
		}
		t.Status = attendance.TeamStatus(workday, len(leaves[t.EmployeeID]) > 0, in.Valid, out.Valid, t.LateMinutes)
		if in.Valid {
			t.ClockIn = in.Time.In(loc).Format("15:04")
		}
		if out.Valid {
			t.ClockOut = out.Time.In(loc).Format("15:04")
		}
		counts["total"]++
		counts[t.Status]++
		if in.Valid && t.LateMinutes > 0 {
			counts["late_today"]++
		}
		if t.Flagged {
			counts["flagged"]++
		}
		if t.Department != "" {
			departments[t.Department] = true
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}

	q := r.URL.Query()
	status, dept, term := q.Get("status"), q.Get("department"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	filtered := make([]teamRow, 0, len(items))
	for _, t := range items {
		switch {
		case status == "flagged" && !t.Flagged, status != "" && status != "flagged" && t.Status != status:
			continue
		case dept != "" && t.Department != dept:
			continue
		case term != "" && !strings.Contains(strings.ToLower(t.Name), term) && !strings.Contains(strings.ToLower(t.EmployeeID), term):
			continue
		}
		filtered = append(filtered, t)
	}
	page := pageOf(r, maxPageLimit)
	w.Header().Set("X-Total-Count", strconv.Itoa(len(filtered)))
	total := len(filtered)
	filtered = pageSlice(filtered, page)
	deptList := make([]string, 0, len(departments))
	for d := range departments {
		deptList = append(deptList, d)
	}
	sort.Strings(deptList)
	writeJSON(w, http.StatusOK, map[string]any{
		"date": today.Format(dateLayout), "is_workday": workday, "scope": map[bool]string{true: "company", false: "team"}[all],
		"counts": counts, "departments": deptList, "total": total, "items": filtered,
	})
}

// pageSlice windows an in-memory list the way withPage windows a query.
func pageSlice[T any](list []T, p pageWindow) []T {
	if p.Offset >= len(list) {
		return []T{}
	}
	end := p.Offset + p.Limit
	if end > len(list) {
		end = len(list)
	}
	return list[p.Offset:end]
}
