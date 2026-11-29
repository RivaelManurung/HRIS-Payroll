package http

import (
	"database/sql"
	"math"
	"strconv"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
)

type workedSpan struct {
	in, out      time.Time
	hasOut       bool
	startM, endM int
	hasShift     bool
}

// overtimeVerifier answers, from one bulk read of the period's attendance, how many approved overtime minutes the
// attendance supports. Reads use the sync's own transaction.
type overtimeVerifier struct {
	spans     map[string]workedSpan
	isWorkday func(time.Time) bool
	loc       *time.Location
}

type overtimeVerdict struct {
	approvedMinutes, paidMinutes int
	reason                       string
}

func newOvertimeVerifier(q execer, companyID string, cfg map[string]interface{}, from, to time.Time) (*overtimeVerifier, error) {
	isWorkday, err := workdayCalendar(q, companyID, cfg, from, to)
	if err != nil {
		return nil, err
	}
	loc := companyZoneOn(q, companyID) // read before the rows open: one statement at a time per transaction
	rows, err := q.Query(`
		SELECT a.employee_external_id, a.work_date, a.clock_in, a.clock_out, COALESCE(a.shift_start_min, d.start_min), COALESCE(a.shift_end_min, d.end_min)
		FROM attendance_records a LEFT JOIN shifts d ON d.company_id = a.company_id AND d.is_default
		WHERE a.company_id = $1 AND a.work_date BETWEEN $2 AND $3 AND a.clock_in IS NOT NULL`, companyID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v := &overtimeVerifier{spans: map[string]workedSpan{}, isWorkday: isWorkday, loc: loc}
	for rows.Next() {
		var ext string
		var date time.Time
		var sp workedSpan
		var out sql.NullTime
		var start, end sql.NullInt64
		if err := rows.Scan(&ext, &date, &sp.in, &out, &start, &end); err != nil {
			return nil, err
		}
		sp.out, sp.hasOut = out.Time, out.Valid
		sp.startM, sp.endM, sp.hasShift = int(start.Int64), int(end.Int64), start.Valid && end.Valid
		v.spans[ext+"|"+date.Format(dateLayout)] = sp
	}
	return v, rows.Err()
}

func (v *overtimeVerifier) verify(ext string, date time.Time, approvedHours float64) overtimeVerdict {
	approved := int(math.Round(approvedHours * 60))
	sp, ok := v.spans[ext+"|"+date.Format(dateLayout)]
	switch {
	case !ok:
		return overtimeVerdict{approved, 0, "tanpa absensi pada hari itu"}
	case !sp.hasOut:
		return overtimeVerdict{approved, 0, "tanpa absen pulang pada hari itu"}
	case !sp.hasShift && v.isWorkday(date):
		return overtimeVerdict{approved, 0, "tanpa jadwal shift untuk dibandingkan"}
	}
	outside := attendance.OutsideShiftMinutes(sp.in, sp.out, date, sp.startM, sp.endM, v.loc, v.isWorkday(date))
	paid := attendance.CapOvertimeMinutes(approved, outside)
	reason := "kerja di luar shift menurut absensi " + hoursText(outside)
	return overtimeVerdict{approved, paid, reason}
}

// hoursText renders minutes as hours with a decimal comma ("1,5 jam").
func hoursText(minutes int) string {
	h := strconv.FormatFloat(float64(minutes)/60, 'f', 2, 64)
	h = strings.TrimRight(strings.TrimRight(h, "0"), ".")
	return strings.Replace(h, ".", ",", 1) + " jam"
}
