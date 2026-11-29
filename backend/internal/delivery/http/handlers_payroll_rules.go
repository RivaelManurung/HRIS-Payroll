package http

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// salariesAt returns the salary in force on date for each employee in names; employees without a positive
// one come back in missing as "Name (ID)". There is deliberately no default salary.
func salariesAt(q execer, companyID string, date time.Time, names map[string]string) (salaries map[string]int64, missing []string, err error) {
	rows, err := q.Query(`
		SELECT DISTINCT ON (employee_external_id) employee_external_id, base_salary
		FROM salary_structures
		WHERE company_id = $1 AND effective_start_date <= $2
		ORDER BY employee_external_id, effective_start_date DESC`, companyID, date)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	salaries = make(map[string]int64, len(names))
	for rows.Next() {
		var ext string
		var base int64
		if err := rows.Scan(&ext, &base); err != nil {
			return nil, nil, err
		}
		salaries[ext] = base
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	for ext, name := range names {
		if salaries[ext] <= 0 {
			missing = append(missing, fmt.Sprintf("%s (%s)", name, ext))
		}
	}
	sort.Strings(missing)
	return salaries, missing, nil
}

// unfinishedEarlierPeriods lists periods of the year before December that are not yet locked or paid.
func unfinishedEarlierPeriods(q execer, companyID string, year int) ([]string, error) {
	rows, err := q.Query(`SELECT name || ' (' || status || ')' FROM payroll_periods
		WHERE company_id = $1 AND year = $2 AND month < 12 AND status NOT IN ('locked', 'paid') ORDER BY month`, companyID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

const (
	minPeriodYear = 2000
	maxPeriodYear = 2100
)

var indonesianMonths = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// validatePeriodRequest checks a new period and returns the cleaned name and dates; msg is empty when valid.
func validatePeriodRequest(name string, year, month int, startRaw, endRaw string) (cleanName string, start, end time.Time, msg string) {
	if month < 1 || month > 12 {
		return "", start, end, "Bulan harus antara 1 dan 12"
	}
	if year < minPeriodYear || year > maxPeriodYear {
		return "", start, end, fmt.Sprintf("Tahun harus antara %d dan %d", minPeriodYear, maxPeriodYear)
	}
	start, err1 := time.Parse("2006-01-02", startRaw)
	end, err2 := time.Parse("2006-01-02", endRaw)
	if err1 != nil || err2 != nil {
		return "", start, end, "Tanggal mulai dan akhir harus berformat YYYY-MM-DD"
	}
	if start.After(end) {
		return "", start, end, "Tanggal mulai tidak boleh setelah tanggal akhir"
	}
	for _, d := range []time.Time{start, end} {
		if d.Year() != year || int(d.Month()) != month {
			return "", start, end, "Tanggal periode harus berada di dalam bulan dan tahun periode"
		}
	}
	cleanName = strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = fmt.Sprintf("Payroll %s %d", indonesianMonths[month-1], year)
	}
	if len([]rune(cleanName)) > 100 {
		return "", start, end, "Nama periode maksimal 100 karakter"
	}
	return cleanName, start, end, ""
}
