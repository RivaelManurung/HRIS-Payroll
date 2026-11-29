package http

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

const (
	maxHolidayImportRows = 400
	minHolidayYear       = 2000
	maxHolidayYear       = 2100
)

// holidayKinds maps every accepted spelling (API codes and the Indonesian labels used in CSV files) to the stored kind.
var holidayKinds = map[string]string{
	"national": "national", "nasional": "national", "libur nasional": "national",
	"joint_leave": "joint_leave", "cuti bersama": "joint_leave",
	"company": "company", "perusahaan": "company", "libur perusahaan": "company",
}

type holidayRow struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	IsActive bool   `json:"is_active"`
	Shared   bool   `json:"is_shared"` // national calendar rows shared by every company; read-only here
}

type holidayInput struct {
	Date string `json:"date"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (in *holidayInput) normalise() (time.Time, error) {
	date, err := time.Parse(dateLayout, strings.TrimSpace(in.Date))
	if err != nil || date.Year() < minHolidayYear || date.Year() > maxHolidayYear {
		return date, fmt.Errorf("Tanggal tidak valid (gunakan format TTTT-BB-HH)")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 255 {
		return date, fmt.Errorf("Nama libur wajib diisi (maksimal 255 karakter)")
	}
	kind, ok := holidayKinds[strings.ToLower(strings.TrimSpace(in.Kind))]
	if !ok {
		return date, fmt.Errorf("Jenis libur harus nasional, cuti bersama, atau perusahaan")
	}
	in.Kind = kind
	return date, nil
}

func (s *Server) HandleListHolidays(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < minHolidayYear || year > maxHolidayYear {
		year = businessDate(s.now(), s.companyZone(claims.CompanyID)).Year()
	}
	rows, err := s.DB.Query(`SELECT id::text, date, name, kind, is_active, company_id IS NULL FROM holidays
		WHERE year = $1 AND (company_id IS NULL OR company_id = $2) ORDER BY date, company_id NULLS FIRST`, year, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	list := []holidayRow{}
	for rows.Next() {
		var h holidayRow
		var d time.Time
		if err := rows.Scan(&h.ID, &d, &h.Name, &h.Kind, &h.IsActive, &h.Shared); err != nil {
			internalError(w, r, err)
			return
		}
		h.Date = d.Format(dateLayout)
		list = append(list, h)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"year": year, "items": list})
}

func (s *Server) HandleGetHoliday(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var h holidayRow
	var d time.Time
	err := s.DB.QueryRow(`SELECT id::text, date, name, kind, is_active, company_id IS NULL FROM holidays WHERE id = $1::uuid AND (company_id IS NULL OR company_id = $2)`,
		chi.URLParam(r, "id"), claims.CompanyID).Scan(&h.ID, &d, &h.Name, &h.Kind, &h.IsActive, &h.Shared)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Hari libur tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	h.Date = d.Format(dateLayout)
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) HandleCreateHoliday(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var in holidayInput
	if !decodeBody(w, r, &in) {
		return
	}
	date, err := in.normalise()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRow(`INSERT INTO holidays (company_id, date, name, kind, is_joint_leave, year) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
		claims.CompanyID, date, in.Name, in.Kind, in.Kind == "joint_leave", date.Year()).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Tanggal "+in.Date+" sudah ada di kalender perusahaan. Ubah atau aktifkan kembali entri yang ada.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CREATE_HOLIDAY", "Holiday", id, map[string]interface{}{"date": in.Date, "name": in.Name, "kind": in.Kind}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Hari libur disimpan", "id": id})
}

func (s *Server) HandleUpdateHoliday(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	id := chi.URLParam(r, "id")
	var in holidayInput
	if !decodeBody(w, r, &in) {
		return
	}
	date, err := in.normalise()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE holidays SET date = $1, name = $2, kind = $3, is_joint_leave = $4, year = $5, updated_at = CURRENT_TIMESTAMP
		WHERE id = $6::uuid AND company_id = $7`, date, in.Name, in.Kind, in.Kind == "joint_leave", date.Year(), id, claims.CompanyID)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Tanggal "+in.Date+" sudah dipakai entri lain di kalender perusahaan.")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Hari libur tidak ditemukan atau milik kalender nasional bersama")
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "UPDATE_HOLIDAY", "Holiday", id, map[string]interface{}{"date": in.Date, "name": in.Name, "kind": in.Kind}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Hari libur diperbarui"})
}

func (s *Server) setHolidayActive(w http.ResponseWriter, r *http.Request, active bool) {
	claims := claimsOf(r)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE holidays SET is_active = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2::uuid AND company_id = $3`, active, id, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Hari libur tidak ditemukan atau milik kalender nasional bersama")
		return
	}
	action := "DEACTIVATE_HOLIDAY"
	if active {
		action = "ACTIVATE_HOLIDAY"
	}
	if err := RecordAuditLogTx(tx, claims.UserID, action, "Holiday", id, nil, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Status hari libur diperbarui"})
}

func (s *Server) HandleDeactivateHoliday(w http.ResponseWriter, r *http.Request) {
	s.setHolidayActive(w, r, false)
}

func (s *Server) HandleActivateHoliday(w http.ResponseWriter, r *http.Request) {
	s.setHolidayActive(w, r, true)
}

type holidayImportError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// parseHolidayCSV reads "tanggal,nama,jenis" rows. A header row is skipped; every other row must be valid or nothing is imported.
func parseHolidayCSV(text string) ([]holidayInput, []holidayImportError) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, []holidayImportError{{Line: 0, Message: "Format CSV tidak valid: " + err.Error()}}
	}
	var items []holidayInput
	var problems []holidayImportError
	seen := map[string]int{}
	for i, rec := range records {
		line := i + 1
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(rec[0]), "tanggal") {
			continue
		}
		if len(rec) < 3 {
			problems = append(problems, holidayImportError{line, "Baris harus berisi tanggal, nama, dan jenis"})
			continue
		}
		in := holidayInput{Date: rec[0], Name: rec[1], Kind: rec[2]}
		if _, err := in.normalise(); err != nil {
			problems = append(problems, holidayImportError{line, err.Error()})
			continue
		}
		if first, dup := seen[in.Date]; dup {
			problems = append(problems, holidayImportError{line, fmt.Sprintf("Tanggal %s muncul lagi (sudah ada di baris %d)", in.Date, first)})
			continue
		}
		seen[in.Date] = line
		items = append(items, in)
	}
	if len(items) > maxHolidayImportRows {
		problems = append(problems, holidayImportError{0, fmt.Sprintf("Maksimal %d baris per impor", maxHolidayImportRows)})
	}
	if len(items) == 0 && len(problems) == 0 {
		problems = append(problems, holidayImportError{0, "Tidak ada baris data pada berkas"})
	}
	return items, problems
}

// importProblemsText puts the first problems in the error message itself, since clients only surface that field.
func importProblemsText(problems []holidayImportError) string {
	const shown = 8
	lines := []string{"Berkas libur memuat kesalahan; tidak ada data yang diimpor."}
	for i, p := range problems {
		if i == shown {
			lines = append(lines, fmt.Sprintf("...dan %d kesalahan lain.", len(problems)-shown))
			break
		}
		if p.Line > 0 {
			lines = append(lines, fmt.Sprintf("Baris %d: %s", p.Line, p.Message))
		} else {
			lines = append(lines, p.Message)
		}
	}
	return strings.Join(lines, "\n")
}

// HandleImportHolidays loads the company calendar from CSV text (tanggal,nama,jenis). A date that already exists is updated and reactivated.
func (s *Server) HandleImportHolidays(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var in struct {
		CSV string `json:"csv"`
	}
	if !decodeBodyLimit(w, r, &in, 256<<10) {
		return
	}
	items, problems := parseHolidayCSV(in.CSV)
	if len(problems) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": importProblemsText(problems), "problems": problems})
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	created, updated := 0, 0
	for _, h := range items {
		date, _ := h.normalise()
		var inserted bool
		if err := tx.QueryRow(`
			INSERT INTO holidays (company_id, date, name, kind, is_joint_leave, year) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (company_id, date) DO UPDATE SET name = EXCLUDED.name, kind = EXCLUDED.kind, is_joint_leave = EXCLUDED.is_joint_leave,
				is_active = TRUE, updated_at = CURRENT_TIMESTAMP
			RETURNING (xmax = 0)`, claims.CompanyID, date, h.Name, h.Kind, h.Kind == "joint_leave", date.Year()).Scan(&inserted); err != nil {
			internalError(w, r, err)
			return
		}
		if inserted {
			created++
		} else {
			updated++
		}
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "IMPORT_HOLIDAYS", "Holiday", claims.CompanyID, map[string]interface{}{"created": created, "updated": updated}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": fmt.Sprintf("%d hari libur ditambahkan, %d diperbarui", created, updated), "created": created, "updated": updated})
}

// holidayCountForYear counts active calendar rows visible to the company, so payroll can refuse to treat every holiday as an absence.
func holidayCountForYear(q execer, companyID string, year int) (int, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM holidays WHERE year = $1 AND is_active AND (company_id IS NULL OR company_id = $2)`, year, companyID).Scan(&n)
	return n, err
}
