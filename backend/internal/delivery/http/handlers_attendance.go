package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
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
	// Overnight shifts end the next day; UsesDefaultGrace means Grace comes from the company setting.
	Overnight        bool `json:"overnight"`
	UsesDefaultGrace bool `json:"uses_default_grace"`
	startM           int
	endM             int
}

// shiftFor returns the shift in force for an employee on a date: the latest assignment, else the company default.
// With activeOnly a deactivated shift counts as no shift (sql.ErrNoRows), which clocking turns into NO_SHIFT.
func (s *Server) shiftFor(companyID, ext string, date time.Time, activeOnly bool) (shiftRow, error) {
	var sh shiftRow
	var grace sql.NullInt64
	err := s.DB.QueryRow(`
		SELECT sh.id::text, sh.name, sh.start_min, sh.end_min, sh.grace_min, sh.is_default, sh.is_active
		FROM shifts sh
		WHERE sh.company_id = $1 AND (NOT $4 OR sh.is_active) AND sh.id = COALESCE(
			(SELECT a.shift_id FROM shift_assignments a WHERE a.company_id = $1 AND a.employee_external_id = $2 AND a.effective_from <= $3
			 ORDER BY a.effective_from DESC LIMIT 1),
			(SELECT d.id FROM shifts d WHERE d.company_id = $1 AND d.is_default))`, companyID, ext, date, activeOnly).
		Scan(&sh.ID, &sh.Name, &sh.startM, &sh.endM, &grace, &sh.Default, &sh.Active)
	sh.Start, sh.End = clockText(sh.startM), clockText(sh.endM)
	sh.Overnight = sh.endM <= sh.startM
	sh.UsesDefaultGrace = !grace.Valid
	sh.Grace = s.effectiveGrace(companyID, grace)
	return sh, err
}

// effectiveGrace is the shift's own tolerance, or the company setting when the shift leaves it empty.
func (s *Server) effectiveGrace(companyID string, own sql.NullInt64) int {
	if own.Valid {
		return int(own.Int64)
	}
	return int(num(s.loadSettings(companyID), "attendance.late_grace_min"))
}

func (s *Server) isWorkday(companyID string, date time.Time) (bool, error) {
	cfg := s.loadSettings(companyID)
	sat, _ := cfg["overtime.saturday_is_rest_day"].(bool)
	if overtime.DayTypeFor(date, sat) != overtime.Workday {
		return false, nil
	}
	var holiday bool
	err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM holidays WHERE date = $1 AND is_active AND (company_id IS NULL OR company_id = $2))`, date, companyID), &holiday)
	return !holiday, err
}

type recordView struct {
	ID         string `json:"id,omitempty"`
	Date       string `json:"date"`
	ClockIn    string `json:"clock_in"`
	ClockOut   string `json:"clock_out"`
	Late       int    `json:"late_minutes"`
	EarlyLeave int    `json:"early_leave_minutes"`
	Worked     int    `json:"worked_minutes"`
	Source     string `json:"source"`
	Note       string `json:"note"`
	// ReviewStatus and Flags come from the evidence checks; HR clears them through the review endpoint.
	ReviewStatus string   `json:"review_status,omitempty"`
	Flags        []string `json:"flags,omitempty"`
}

func recordFrom(date time.Time, in, out sql.NullTime, late, early int, source, note string, loc *time.Location) recordView {
	v := recordView{Date: date.Format(dateLayout), Late: late, EarlyLeave: early, Source: source, Note: note}
	if in.Valid {
		v.ClockIn = in.Time.In(loc).Format("15:04")
	}
	if out.Valid {
		v.ClockOut = out.Time.In(loc).Format("15:04")
	}
	if in.Valid && out.Valid {
		v.Worked = attendance.WorkedMinutes(in.Time, out.Time)
	}
	return v
}

func monthRange(month string) (time.Time, time.Time, bool) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return t, t.AddDate(0, 1, -1), true
}

func (s *Server) queryRecords(companyID, ext string, from, to time.Time, loc *time.Location) []recordView {
	rows, err := s.DB.Query(`SELECT id::text, work_date, clock_in, clock_out, late_minutes, early_leave_minutes, source, COALESCE(note, ''), review_status, flags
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
		var id, source, note, review string
		var flags pq.StringArray
		if rows.Scan(&id, &d, &in, &outT, &late, &early, &source, &note, &review, &flags) == nil {
			v := recordFrom(d, in, outT, late, early, source, note, loc)
			v.ID, v.ReviewStatus, v.Flags = id, review, flags
			out = append(out, v)
		}
	}
	return out
}

type calendarMark struct {
	Date  string `json:"date"`
	Kind  string `json:"kind"` // holiday or leave
	Label string `json:"label"`
}

// calendarMarks lists the holidays and approved leave days of an employee inside a month, so the history can show
// why a day has no clock record.
func (s *Server) calendarMarks(companyID, ext string, from, to time.Time) []calendarMark {
	marks := []calendarMark{}
	rows, err := s.DB.Query(`SELECT date, name FROM holidays WHERE is_active AND date BETWEEN $1 AND $2 AND (company_id IS NULL OR company_id = $3) ORDER BY date`, from, to, companyID)
	if err == nil {
		for rows.Next() {
			var d time.Time
			var name string
			if rows.Scan(&d, &name) == nil {
				marks = append(marks, calendarMark{Date: d.Format(dateLayout), Kind: "holiday", Label: name})
			}
		}
		rows.Close()
	}
	lrows, err := s.DB.Query(`SELECT l.start_date, l.end_date, COALESCE(t.name, 'Cuti') FROM leave_requests l LEFT JOIN leave_types t ON t.id = l.leave_type_id
		WHERE l.company_id = $1 AND l.employee_external_id = $2 AND l.status = 'approved' AND l.end_date >= $3 AND l.start_date <= $4`, companyID, ext, from, to)
	if err == nil {
		for lrows.Next() {
			var start, end time.Time
			var name string
			if lrows.Scan(&start, &end, &name) != nil {
				continue
			}
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				if !d.Before(from) && !d.After(to) {
					marks = append(marks, calendarMark{Date: d.Format(dateLayout), Kind: "leave", Label: name})
				}
			}
		}
		lrows.Close()
	}
	return marks
}

func (s *Server) HandlePortalAttendance(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	loc := s.companyZone(claims.CompanyID)
	date := businessDate(s.now(), loc)
	month := r.URL.Query().Get("month")
	if month == "" {
		month = date.Format("2006-01")
	}
	from, to, ok := monthRange(month)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bulan tidak valid")
		return
	}
	shift, _ := s.shiftFor(claims.CompanyID, claims.EmployeeExternalID, date, false)
	_, maxDays := s.correctionEarliest(claims.CompanyID, date)
	current := s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, date, loc)
	summary, err := s.portalMonthSummary(claims, from, to)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"shift": shift, "today": current, "records": s.queryRecords(claims.CompanyID, claims.EmployeeExternalID, from, to, loc),
		"summary":   summary,
		"marks":     s.calendarMarks(claims.CompanyID, claims.EmployeeExternalID, from, to),
		"work_date": date.Format(dateLayout), "correction_max_days_back": maxDays,
	})
}

func (s *Server) HandleAttendanceEmployee(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	loc := s.companyZone(claims.CompanyID)
	month := r.URL.Query().Get("month")
	if month == "" {
		month = businessDate(s.now(), loc).Format("2006-01")
	}
	from, to, ok := monthRange(month)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bulan tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, s.queryRecords(claims.CompanyID, chi.URLParam(r, "ext"), from, to, loc))
}

func (s *Server) HandleAttendanceDaily(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	loc := s.companyZone(claims.CompanyID)
	todayDate := businessDate(s.now(), loc)
	date := todayDate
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
	dayOver := date.Before(todayDate)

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
		v := recordFrom(date, in, out, late, early, "", "", loc)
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
	end := businessDate(s.now(), s.companyZone(claims.CompanyID))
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

// HandleCorrectAttendance lets HR fix or add a record of another employee. The reason is mandatory, the change is audited
// and leaves a before/after history row. HR cannot correct themselves; that goes through a request someone else decides.
func (s *Server) HandleCorrectAttendance(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in struct {
		EmployeeID string `json:"employee_external_id"`
		Date       string `json:"work_date"`
		ClockIn    string `json:"clock_in"`
		ClockOut   string `json:"clock_out"`
		Reason     string `json:"reason"`
	}
	reason := ""
	if err := json.NewDecoder(r.Body).Decode(&in); err == nil {
		reason = strings.TrimSpace(in.Reason)
	}
	if reasonLength(reason) < minCorrectionReason || reasonLength(reason) > maxCorrectionReason {
		writeError(w, http.StatusBadRequest, "Data tidak valid. Alasan koreksi wajib diisi (minimal 10 karakter).")
		return
	}
	loc := s.companyZone(claims.CompanyID)
	today := businessDate(s.now(), loc)
	date, err := time.Parse(dateLayout, in.Date)
	if err != nil || date.After(today) {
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
		if err != nil {
			writeError(w, http.StatusBadRequest, "Jam pulang tidak valid")
			return
		}
		outMin = m
	}
	if in.EmployeeID == claims.EmployeeExternalID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat mengoreksi absensi Anda sendiri. Ajukan koreksi lewat portal agar diputuskan orang lain.")
		return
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
	if earliest, days := s.correctionEarliest(claims.CompanyID, today); date.Before(earliest) {
		writeCorrectionWindow(w, days)
		return
	}
	shift, err := s.shiftForCorrection(claims.CompanyID, in.EmployeeID, date)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "Karyawan belum memiliki jadwal shift pada tanggal itu. Atur shift terlebih dahulu.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	clockIn, clockOut, problem := clockInstants(date, inMin, outMin, shift, loc)
	if problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	_, err = writeCorrection(tx, correctionWrite{CompanyID: claims.CompanyID, Ext: in.EmployeeID, Date: date, ClockIn: clockIn, ClockOut: clockOut,
		Shift: shift, Loc: loc, Note: reason, ActorID: claims.UserID, Kind: historyKindHRCorrected, IP: r.RemoteAddr, Now: s.now()})
	var locked *periodLockedError
	if errors.As(err, &locked) {
		writePeriodLocked(w, locked)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CORRECT_ATTENDANCE", "Employee", in.EmployeeID, map[string]interface{}{"date": in.Date, "reason": reason}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Koreksi kehadiran disimpan"})
}

// shiftForCorrection keeps the copy stored on an existing record while the employee is still on the same shift (so
// editing the shift never rewrites history), and switches to the shift now in force when the employee was moved to
// another one. A deactivated shift still counts, because HR may correct days from before it was retired.
func (s *Server) shiftForCorrection(companyID, ext string, date time.Time) (attendance.Shift, error) {
	var id sql.NullString
	var startM, endM, graceM sql.NullInt64
	err := s.DB.QueryRow(`SELECT shift_id::text, shift_start_min, shift_end_min, shift_grace_min FROM attendance_records
		WHERE company_id = $1 AND employee_external_id = $2 AND work_date = $3`, companyID, ext, date).Scan(&id, &startM, &endM, &graceM)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return attendance.Shift{}, err
	}
	var snapshot *attendance.Shift
	if err == nil && startM.Valid && endM.Valid && graceM.Valid {
		snapshot = &attendance.Shift{ID: id.String, StartMin: int(startM.Int64), EndMin: int(endM.Int64), GraceMin: int(graceM.Int64)}
	}
	current, err := s.shiftFor(companyID, ext, date, false)
	if errors.Is(err, sql.ErrNoRows) && snapshot != nil {
		return *snapshot, nil
	}
	if err != nil {
		return attendance.Shift{}, err
	}
	if snapshot != nil && snapshot.ID == current.ID {
		return *snapshot, nil
	}
	return *current.domain(), nil
}

func (s *Server) HandleListShifts(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`SELECT id::text, name, start_min, end_min, grace_min, is_default, is_active FROM shifts WHERE company_id = $1 ORDER BY is_default DESC, start_min, name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat shift")
		return
	}
	defer rows.Close()
	defaultGrace := int(num(s.loadSettings(claims.CompanyID), "attendance.late_grace_min"))
	list := []shiftRow{}
	for rows.Next() {
		var sh shiftRow
		var grace sql.NullInt64
		if rows.Scan(&sh.ID, &sh.Name, &sh.startM, &sh.endM, &grace, &sh.Default, &sh.Active) == nil {
			sh.Start, sh.End = clockText(sh.startM), clockText(sh.endM)
			sh.Overnight = sh.endM <= sh.startM
			sh.UsesDefaultGrace = !grace.Valid
			sh.Grace = defaultGrace
			if grace.Valid {
				sh.Grace = int(grace.Int64)
			}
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
		Grace   *int   `json:"grace_minutes"` // nil keeps the shift on the company default tolerance
		Default bool   `json:"is_default"`
		Active  *bool  `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	var grace sql.NullInt64
	if in.Grace != nil {
		grace = sql.NullInt64{Int64: int64(*in.Grace), Valid: true}
	}
	startM, e1 := attendance.ParseClock(in.Start)
	endM, e2 := attendance.ParseClock(in.End)
	in.Name = strings.TrimSpace(in.Name)
	if e1 != nil || e2 != nil || endM == startM || in.Name == "" || len(in.Name) > 100 || (in.Grace != nil && (*in.Grace < 0 || *in.Grace > 120)) {
		writeError(w, http.StatusBadRequest, "Nama, jam mulai dan jam selesai (tidak boleh sama; jam selesai lebih awal berarti shift berakhir keesokan harinya), dan toleransi 0-120 menit wajib valid")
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
			VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7) RETURNING id::text`, claims.CompanyID, in.Name, startM, endM, grace, in.Default, active).Scan(&id)
	} else {
		var res sql.Result
		res, err = tx.Exec(`UPDATE shifts SET name = $1, start_min = $2, end_min = $3, grace_min = $4, is_default = CASE WHEN $5 THEN TRUE ELSE is_default END, is_active = $6
			WHERE id = $7::uuid AND company_id = $8`, in.Name, startM, endM, grace, in.Default, active, id, claims.CompanyID)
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
