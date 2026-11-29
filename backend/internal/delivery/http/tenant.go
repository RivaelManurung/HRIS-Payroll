package http

import (
	"database/sql"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(v string) bool { return uuidPattern.MatchString(v) }

// uuidID answers 404 before the handler runs when the {id} path parameter is not a UUID, so id lookups can bind a
// uuid parameter (index-friendly) instead of casting the column to text.
func uuidID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isUUID(chi.URLParam(r, "id")) {
			writeError(w, http.StatusNotFound, "Data tidak ditemukan")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// periodGuard resolves the {id} period of the signed-in company. A malformed id and a period of
// another company both answer 404, so neither reveals whether the id exists elsewhere.
func (s *Server) periodGuard(w http.ResponseWriter, r *http.Request) (periodID, name, status string, ok bool) {
	periodID = chi.URLParam(r, "id")
	if !isUUID(periodID) {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return "", "", "", false
	}
	err := s.DB.QueryRow(`SELECT name, status FROM payroll_periods WHERE id = $1::uuid AND company_id = $2`,
		periodID, claimsOf(r).CompanyID).Scan(&name, &status)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Periode payroll tidak ditemukan")
		return "", "", "", false
	}
	if err != nil {
		internalError(w, r, err)
		return "", "", "", false
	}
	return periodID, name, status, true
}

// moneyExportStatuses are the period states in which a file that moves salary money may be produced.
var moneyExportStatuses = map[string]bool{"approved": true, "locked": true, "paid": true}
