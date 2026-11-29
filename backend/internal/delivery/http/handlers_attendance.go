package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

// jakarta is the single place the application timezone is decided.
func jakarta() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

func localDate(t time.Time) time.Time {
	l := t.In(jakarta())
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func clockText(min int) string {
	return strconv.Itoa(min/60/10) + strconv.Itoa(min/60%10) + ":" + strconv.Itoa(min%60/10) + strconv.Itoa(min%60%10)
}

type shiftRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Grace   int    `json:"grace_minutes"`
	Default bool   `json:"is_default"`
	Active  bool   `json:"is_active"`
	startM  int
	endM    int
}

// shiftFor returns the shift in force for an employee on a date: the latest assignment, else the company default.
func (s *Server) shiftFor(companyID, ext string, date time.Time) (shiftRow, error) {
	var sh shiftRow
	err := s.DB.QueryRow(`
		SELECT sh.id::text, sh.name, sh.start_min, sh.end_min, sh.grace_min, sh.is_default, sh.is_active
		FROM shifts sh
		WHERE sh.company_id = $1 AND sh.id = COALESCE(
			(SELECT a.shift_id FROM shift_assignments a WHERE a.company_id = $1 AND a.employee_external_id = $2 AND a.effective_from <= $3
			 ORDER BY a.effective_from DESC LIMIT 1),
			(SELECT d.id FROM shifts d WHERE d.company_id = $1 AND d.is_default))`, companyID, ext, date).
		Scan(&sh.ID, &sh.Name, &sh.startM, &sh.endM, &sh.Grace, &sh.Default, &sh.Active)
	sh.Start, sh.End = clockText(sh.startM), clockText(sh.endM)
	return sh, err
}

func (s *Server) isWorkday(companyID string, date time.Time) (bool, error) {
	cfg := s.loadSettings(companyID)
	sat, _ := cfg["overtime.saturday_is_rest_day"].(bool)
	if overtime.DayTypeFor(date, sat) != overtime.Workday {
		return false, nil
	}
	var holiday bool
	err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM holidays WHERE date = $1 AND (company_id IS NULL OR company_id = $2))`, date, companyID), &holiday)
	return !holiday, err
}

type recordView struct {
	Date       string `json:"date"`
	ClockIn    string `json:"clock_in"`
	ClockOut   string `json:"clock_out"`
	Late       int    `json:"late_minutes"`
	EarlyLeave int    `json:"early_leave_minutes"`
	Worked     int    `json:"worked_minutes"`
	Source     string `json:"source"`
	Note       string `json:"note"`
}

func recordFrom(date time.Time, in, out sql.NullTime, late, early int, source, note string) recordView {
	v := recordView{Date: date.Format(dateLayout), Late: late, EarlyLeave: early, Source: source, Note: note}
	if in.Valid {
		v.ClockIn = in.Time.In(jakarta()).Format("15:04")
	}
	if out.Valid {
		v.ClockOut = out.Time.In(jakarta()).Format("15:04")
	}
	if in.Valid && out.Valid {
		v.Worked = attendance.WorkedMinutes(in.Time, out.Time)
	}
	return v
}

func (s *Server) HandlePortalClock(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	now := time.Now()
	date := localDate(now)
	shift, err := s.shiftFor(claims.CompanyID, claims.EmployeeExternalID, date)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Shift belum diatur")
		return
	}
	nowMin := attendance.MinutesOfDay(now, jakarta())

	action := chi.URLParam(r, "action")
	if action != "in" && action != "out" {
		writeError(w, http.StatusNotFound, "Aksi tidak dikenal")
		return
	}
	if action == "in" {
		res, err := s.DB.Exec(`INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, late_minutes, source)
			VALUES ($1, $2, $3, $4, $5, 'self') ON CONFLICT (company_id, employee_external_id, work_date) DO NOTHING`,
			claims.CompanyID, claims.EmployeeExternalID, date, now, attendance.LateMinutes(nowMin, shift.startM, shift.Grace))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal mencatat absen masuk")
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			writeError(w, http.StatusConflict, "Anda sudah absen masuk hari ini")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"message": "Absen masuk tercatat"})
		return
	}
	res, err := s.DB.Exec(`UPDATE attendance_records SET clock_out = $4, early_leave_minutes = $5, updated_at = CURRENT_TIMESTAMP
		WHERE company_id = $1 AND employee_external_id = $2 AND work_date = $3 AND clock_in IS NOT NULL AND clock_out IS NULL`,
		claims.CompanyID, claims.EmployeeExternalID, date, now, attendance.EarlyLeaveMinutes(nowMin, shift.endM))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat absen pulang")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Belum absen masuk, atau absen pulang sudah tercatat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Absen pulang tercatat"})
}

func monthRange(month string) (time.Time, time.Time, bool) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return t, t.AddDate(0, 1, -1), true
}

func (s *Server) queryRecords(companyID, ext string, from, to time.Time) []recordView {
	rows, err := s.DB.Query(`SELECT work_date, clock_in, clock_out, late_minutes, early_leave_minutes, source, COALESCE(note, '')
		FROM attendance_records WHERE company_id = $1 AND employee_external_id = $2 AND work_date BETWEEN $3 AND $4 ORDER BY work_date DESC`, companyID, ext, from, to)
	out := []recordView{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		var in, outT sql.NullTime
		var late, early int
		var source, note string
		if rows.Scan(&d, &in, &outT, &late, &early, &source, &note) == nil {
			out = append(out, recordFrom(d, in, outT, late, early, source, note))
		}
	}
	return out
}

func (s *Server) HandlePortalAttendance(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	month := r.URL.Query().Get("month")
	if month == "" {
		month = localDate(time.Now()).Format("2006-01")
	}
	from, to, ok := monthRange(month)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bulan tidak valid")
		return
	}
	date := localDate(time.Now())
	shift, _ := s.shiftFor(claims.CompanyID, claims.EmployeeExternalID, date)
	today := s.queryRecords(claims.CompanyID, claims.EmployeeExternalID, date, date)
	var current *recordView
	if len(today) > 0 {
		current = &today[0]
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"shift": shift, "today": current, "records": s.queryRecords(claims.CompanyID, claims.EmployeeExternalID, from, to)})
}

func (s *Server) HandleAttendanceEmployee(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	month := r.URL.Query().Get("month")
	if month == "" {
		month = localDate(time.Now()).Format("2006-01")
	}
	from, to, ok := monthRange(month)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bulan tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, s.queryRecords(claims.CompanyID, chi.URLParam(r, "ext"), from, to))
}

func (s *Server) HandleAttendanceDaily(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	date := localDate(time.Now())
	if q := r.URL.Query().Get("date"); q != "" {
		d, err := time.Parse(dateLayout, q)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Tanggal tidak valid")
			return
		}
		date = d
	}
	workday, err := s.isWorkday(claims.CompanyID, date)
	if err != nil {
		internalError(w, r, err)
		return
	}
	dayOver := date.Before(localDate(time.Now()))

	listQuery := `
		SELECT e.employee_external_id, e.name, COALESCE(e.department, ''), a.clock_in, a.clock_out, COALESCE(a.late_minutes, 0), COALESCE(a.early_leave_minutes, 0),
		       EXISTS (SELECT 1 FROM leave_requests l WHERE l.company_id = e.company_id AND l.employee_external_id = e.employee_external_id
		               AND l.status = 'approved' AND l.start_date <= $2 AND l.end_date >= $2)
		FROM employee_snapshots e
		LEFT JOIN attendance_records a ON a.company_id = e.company_id AND a.employee_external_id = e.employee_external_id AND a.work_date = $2
		WHERE e.company_id = $1 AND e.period_id IS NULL AND e.is_active AND e.join_date <= $2`
	listArgs := []interface{}{claims.CompanyID, date}
	page := pageOf(r, maxPageLimit)
	if !s.setTotal(w, r, page, listQuery, listArgs) {
		return
	}
	paged, pagedArgs := page.withPage(listQuery, `e.name, e.employee_external_id`, listArgs)
	rows, err := s.DB.Query(paged, pagedArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat kehadiran")
		return
	}
	defer rows.Close()

	counts := map[string]int{}
	items := []map[string]interface{}{}
	for rows.Next() {
		var ext, name, dept string
		var in, out sql.NullTime
		var late, early int
		var leave bool
		if rows.Scan(&ext, &name, &dept, &in, &out, &late, &early, &leave) != nil {
			continue
		}
		status := attendance.Status(workday, leave, in.Valid, late, dayOver)
		counts[status]++
		v := recordFrom(date, in, out, late, early, "", "")
		items = append(items, map[string]interface{}{
			"employee_id": ext, "name": name, "department": dept, "status": status,
			"clock_in": v.ClockIn, "clock_out": v.ClockOut, "late_minutes": late, "worked_minutes": v.Worked,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"date": date.Format(dateLayout), "is_workday": workday, "items": items, "counts": counts})
}

// HandleAttendanceTrend returns the share of expected employees who clocked in, per day.
func (s *Server) HandleAttendanceTrend(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > 90 {
		days = 14
	}
	end := localDate(time.Now())
	out := []map[string]interface{}{}
	for i := days - 1; i >= 0; i-- {
		d := end.AddDate(0, 0, -i)
		workday, err := s.isWorkday(claims.CompanyID, d)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !workday {
			continue
		}
		var expected, present int
		if err := scanOptional(s.DB.QueryRow(`
			SELECT COUNT(*) FILTER (WHERE NOT on_leave), COUNT(*) FILTER (WHERE clocked)
			FROM (SELECT EXISTS (SELECT 1 FROM leave_requests l WHERE l.company_id = e.company_id AND l.employee_external_id = e.employee_external_id
			                     AND l.status = 'approved' AND l.start_date <= $2 AND l.end_date >= $2) AS on_leave,
			             EXISTS (SELECT 1 FROM attendance_records a WHERE a.company_id = e.company_id AND a.employee_external_id = e.employee_external_id
			                     AND a.work_date = $2 AND a.clock_in IS NOT NULL) AS clocked
			      FROM employee_snapshots e WHERE e.company_id = $1 AND e.period_id IS NULL AND e.is_active AND e.join_date <= $2) x`,
			claims.CompanyID, d), &expected, &present); err != nil {
			internalError(w, r, err)
			return
		}
		rate := 0.0
		if expected > 0 {
			rate = float64(present) / float64(expected) * 100
		}
		out = append(out, map[string]interface{}{"date": d.Format(dateLayout), "expected": expected, "present": present, "rate": rate})
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleCorrectAttendance lets HR fix or add a record. A reason is mandatory and the change is audited.
func (s *Server) HandleCorrectAttendance(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Date       string `json:"work_date"`
		ClockIn    string `json:"clock_in"`
		ClockOut   string `json:"clock_out"`
		Reason     string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Reason) == "" {
		writeError(w, http.StatusBadRequest, "Data tidak valid. Alasan koreksi wajib diisi.")
		return
	}
	date, err := time.Parse(dateLayout, in.Date)
	if err != nil || date.After(localDate(time.Now())) {
		writeError(w, http.StatusBadRequest, "Tanggal tidak valid atau di masa depan")
		return
	}
	inMin, errIn := attendance.ParseClock(in.ClockIn)
	if errIn != nil {
		writeError(w, http.StatusBadRequest, "Jam masuk wajib diisi dengan format HH:MM")
		return
	}
	outMin := -1
	if in.ClockOut != "" {
		m, err := attendance.ParseClock(in.ClockOut)
		if err != nil || m < inMin {
			writeError(w, http.StatusBadRequest, "Jam pulang tidak valid atau lebih awal dari jam masuk")
			return
		}
		outMin = m
	}
	var ok bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active)`,
		claims.CompanyID, in.EmployeeID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}
	shift, err := s.shiftFor(claims.CompanyID, in.EmployeeID, date)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Shift belum diatur")
		return
	}
	at := func(min int) time.Time {
		y, m, d := date.Date()
		return time.Date(y, m, d, min/60, min%60, 0, 0, jakarta())
	}
	var out interface{}
	early := 0
	if outMin >= 0 {
		out = at(outMin)
		early = attendance.EarlyLeaveMinutes(outMin, shift.endM)
	}
	if _, err := s.DB.Exec(`
		INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes, early_leave_minutes, source, note, corrected_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'correction', $8, $9)
		ON CONFLICT (company_id, employee_external_id, work_date) DO UPDATE SET clock_in = EXCLUDED.clock_in, clock_out = EXCLUDED.clock_out,
			late_minutes = EXCLUDED.late_minutes, early_leave_minutes = EXCLUDED.early_leave_minutes, source = 'correction', note = EXCLUDED.note,
			corrected_by = EXCLUDED.corrected_by, updated_at = CURRENT_TIMESTAMP`,
		claims.CompanyID, in.EmployeeID, date, at(inMin), out, attendance.LateMinutes(inMin, shift.startM, shift.Grace), early, strings.TrimSpace(in.Reason), claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan koreksi")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CORRECT_ATTENDANCE", "Employee", in.EmployeeID, map[string]interface{}{"date": in.Date, "reason": strings.TrimSpace(in.Reason)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Koreksi kehadiran disimpan"})
}

func (s *Server) HandleListShifts(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`SELECT id::text, name, start_min, end_min, grace_min, is_default, is_active FROM shifts WHERE company_id = $1 ORDER BY is_default DESC, start_min, name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat shift")
		return
	}
	defer rows.Close()
	list := []shiftRow{}
	for rows.Next() {
		var sh shiftRow
		if rows.Scan(&sh.ID, &sh.Name, &sh.startM, &sh.endM, &sh.Grace, &sh.Default, &sh.Active) == nil {
			sh.Start, sh.End = clockText(sh.startM), clockText(sh.endM)
			list = append(list, sh)
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) saveShift(w http.ResponseWriter, r *http.Request, id string) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		Name    string `json:"name"`
		Start   string `json:"start"`
		End     string `json:"end"`
		Grace   int    `json:"grace_minutes"`
		Default bool   `json:"is_default"`
		Active  *bool  `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	startM, e1 := attendance.ParseClock(in.Start)
	endM, e2 := attendance.ParseClock(in.End)
	in.Name = strings.TrimSpace(in.Name)
	if e1 != nil || e2 != nil || endM <= startM || in.Name == "" || len(in.Name) > 100 || in.Grace < 0 || in.Grace > 120 {
		writeError(w, http.StatusBadRequest, "Nama, jam mulai (sebelum jam selesai), dan toleransi 0-120 menit wajib valid")
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if in.Default {
		if _, err := tx.Exec(`UPDATE shifts SET is_default = FALSE WHERE company_id = $1`, claims.CompanyID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal mengatur shift bawaan")
			return
		}
	}
	if id == "" {
		err = tx.QueryRow(`INSERT INTO shifts (id, company_id, name, start_min, end_min, grace_min, is_default, is_active)
			VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7) RETURNING id::text`, claims.CompanyID, in.Name, startM, endM, in.Grace, in.Default, active).Scan(&id)
	} else {
		var res sql.Result
		res, err = tx.Exec(`UPDATE shifts SET name = $1, start_min = $2, end_min = $3, grace_min = $4, is_default = CASE WHEN $5 THEN TRUE ELSE is_default END, is_active = $6
			WHERE id = $7::uuid AND company_id = $8`, in.Name, startM, endM, in.Grace, in.Default, active, id, claims.CompanyID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Shift tidak ditemukan")
				return
			}
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama shift sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan shift")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan shift")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "SAVE_SHIFT", "Shift", id, map[string]interface{}{"name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Shift disimpan", "id": id})
}

func (s *Server) HandleCreateShift(w http.ResponseWriter, r *http.Request) { s.saveShift(w, r, "") }
func (s *Server) HandleUpdateShift(w http.ResponseWriter, r *http.Request) {
	s.saveShift(w, r, chi.URLParam(r, "id"))
}

func (s *Server) HandleAssignShift(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		ShiftID    string `json:"shift_id"`
		From       string `json:"effective_from"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	from, err := time.Parse(dateLayout, in.From)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal berlaku tidak valid")
		return
	}
	var ok bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM shifts WHERE id = $1::uuid AND company_id = $2 AND is_active)
		AND EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $2 AND employee_external_id = $3 AND period_id IS NULL AND is_active)`,
		in.ShiftID, claims.CompanyID, in.EmployeeID), &ok); err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "Shift aktif atau karyawan aktif tidak ditemukan")
		return
	}
	if _, err := s.DB.Exec(`INSERT INTO shift_assignments (company_id, employee_external_id, shift_id, effective_from) VALUES ($1, $2, $3::uuid, $4)
		ON CONFLICT (company_id, employee_external_id, effective_from) DO UPDATE SET shift_id = EXCLUDED.shift_id`, claims.CompanyID, in.EmployeeID, in.ShiftID, from); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan penugasan shift")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "ASSIGN_SHIFT", "Employee", in.EmployeeID, map[string]interface{}{"shift": in.ShiftID, "from": in.From}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Shift ditugaskan"})
}
