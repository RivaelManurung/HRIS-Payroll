package http

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
)

const (
	minLocationRadius = 10
	maxLocationRadius = 5000
	maxLocationName   = 120
	maxAssignedPerSet = 5000
)

type workLocationView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
	RadiusM       int     `json:"radius_m"`
	IsActive      bool    `json:"is_active"`
	AssignedCount int     `json:"assigned_count"`
}

type workLocationInput struct {
	Name      string   `json:"name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

func (in *workLocationInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > maxLocationName {
		return fmt.Errorf("Nama lokasi wajib diisi (maksimal %d karakter)", maxLocationName)
	}
	if in.Latitude == nil || math.IsNaN(*in.Latitude) || *in.Latitude < -90 || *in.Latitude > 90 {
		return errors.New("Lintang harus antara -90 dan 90")
	}
	if in.Longitude == nil || math.IsNaN(*in.Longitude) || *in.Longitude < -180 || *in.Longitude > 180 {
		return errors.New("Bujur harus antara -180 dan 180")
	}
	if in.RadiusM == nil || *in.RadiusM < minLocationRadius || *in.RadiusM > maxLocationRadius {
		return fmt.Errorf("Radius harus antara %d dan %d meter", minLocationRadius, maxLocationRadius)
	}
	return nil
}

const workLocationSelect = `SELECT l.id::text, l.name, l.latitude::float8, l.longitude::float8, l.radius_m, l.is_active,
	(SELECT COUNT(*) FROM employee_work_locations a WHERE a.location_id = l.id) FROM work_locations l`

func scanWorkLocation(row interface{ Scan(...any) error }) (workLocationView, error) {
	var v workLocationView
	err := row.Scan(&v.ID, &v.Name, &v.Latitude, &v.Longitude, &v.RadiusM, &v.IsActive, &v.AssignedCount)
	return v, err
}

func (s *Server) HandleListWorkLocations(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	rows, err := s.DB.Query(workLocationSelect+` WHERE l.company_id = $1 ORDER BY l.is_active DESC, l.name`, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []workLocationView{}
	for rows.Next() {
		v, err := scanWorkLocation(rows)
		if err != nil {
			internalError(w, r, err)
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func (s *Server) HandleGetWorkLocation(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	v, err := scanWorkLocation(s.DB.QueryRow(workLocationSelect+` WHERE l.id = $1::uuid AND l.company_id = $2`, chi.URLParam(r, "id"), claims.CompanyID))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Lokasi kerja tidak ditemukan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) HandleCreateWorkLocation(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var in workLocationInput
	if !decodeBody(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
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
	err = tx.QueryRow(`INSERT INTO work_locations (company_id, name, latitude, longitude, radius_m) VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		claims.CompanyID, in.Name, *in.Latitude, *in.Longitude, *in.RadiusM).Scan(&id)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama lokasi sudah dipakai")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "CREATE_WORK_LOCATION", "WorkLocation", id,
		map[string]interface{}{"name": in.Name, "latitude": *in.Latitude, "longitude": *in.Longitude, "radius_m": *in.RadiusM}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Lokasi kerja disimpan", "id": id})
}

func (s *Server) HandleUpdateWorkLocation(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var in workLocationInput
	if !decodeBody(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE work_locations SET name = $3, latitude = $4, longitude = $5, radius_m = $6, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::uuid AND company_id = $2`, id, claims.CompanyID, in.Name, *in.Latitude, *in.Longitude, *in.RadiusM)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Nama lokasi sudah dipakai")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Lokasi kerja tidak ditemukan")
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "UPDATE_WORK_LOCATION", "WorkLocation", id,
		map[string]interface{}{"name": in.Name, "latitude": *in.Latitude, "longitude": *in.Longitude, "radius_m": *in.RadiusM}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Lokasi kerja diperbarui"})
}

// HandleSetWorkLocationActive deactivates or reactivates a location; rows are never deleted because events refer to them.
func (s *Server) HandleSetWorkLocationActive(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	active := strings.HasSuffix(r.URL.Path, "/activate")
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE work_locations SET is_active = $3, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid AND company_id = $2`, id, claims.CompanyID, active)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Lokasi kerja tidak ditemukan")
		return
	}
	action, msg := "DEACTIVATE_WORK_LOCATION", "Lokasi kerja dinonaktifkan"
	if active {
		action, msg = "ACTIVATE_WORK_LOCATION", "Lokasi kerja diaktifkan"
	}
	if err := RecordAuditLogTx(tx, claims.UserID, action, "WorkLocation", id, map[string]interface{}{"is_active": active}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

func (s *Server) HandleListWorkLocationEmployees(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	rows, err := s.DB.Query(`SELECT a.employee_external_id, COALESCE(e.name, a.employee_external_id)
		FROM employee_work_locations a
		JOIN work_locations l ON l.id = a.location_id AND l.company_id = a.company_id
		LEFT JOIN employee_snapshots e ON e.company_id = a.company_id AND e.employee_external_id = a.employee_external_id AND e.period_id IS NULL
		WHERE a.location_id = $1::uuid AND a.company_id = $2 ORDER BY 2`, chi.URLParam(r, "id"), claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var ext, name string
		if err := rows.Scan(&ext, &name); err != nil {
			internalError(w, r, err)
			return
		}
		items = append(items, map[string]string{"employee_external_id": ext, "name": name})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

// HandleSetWorkLocationEmployees replaces the set of employees tied to a location. An empty set means everyone may use it.
func (s *Server) HandleSetWorkLocationEmployees(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	var in struct {
		EmployeeExternalIDs []string `json:"employee_external_ids"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	ids := dedupe(in.EmployeeExternalIDs)
	if len(ids) > maxAssignedPerSet {
		writeError(w, http.StatusBadRequest, "Terlalu banyak karyawan dalam satu penugasan")
		return
	}
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM work_locations WHERE id = $1::uuid AND company_id = $2)`, id, claims.CompanyID).Scan(&exists); err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Lokasi kerja tidak ditemukan")
		return
	}
	var known int
	if err := tx.QueryRow(`SELECT COUNT(DISTINCT employee_external_id) FROM employee_snapshots WHERE company_id = $1 AND period_id IS NULL AND is_active AND employee_external_id = ANY($2)`,
		claims.CompanyID, pq.Array(ids)).Scan(&known); err != nil {
		internalError(w, r, err)
		return
	}
	if known != len(ids) {
		writeError(w, http.StatusBadRequest, "Ada karyawan yang tidak ditemukan atau tidak aktif")
		return
	}
	if _, err := tx.Exec(`DELETE FROM employee_work_locations WHERE location_id = $1::uuid AND company_id = $2`, id, claims.CompanyID); err != nil {
		internalError(w, r, err)
		return
	}
	if len(ids) > 0 {
		if _, err := tx.Exec(`INSERT INTO employee_work_locations (company_id, employee_external_id, location_id)
			SELECT $1, e, $2::uuid FROM unnest($3::text[]) e`, claims.CompanyID, id, pq.Array(ids)); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "ASSIGN_WORK_LOCATION", "WorkLocation", id, map[string]interface{}{"employee_external_ids": ids}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Penugasan lokasi disimpan"})
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
