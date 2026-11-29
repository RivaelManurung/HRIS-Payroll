package http

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/lib/pq"
)

const internalErrorMessage = "Terjadi kesalahan pada server. Silakan coba lagi atau hubungi administrator."

// internalError logs the real cause with the request id and answers with a generic message,
// so driver, table and library details never reach the client.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal error", "request_id", middleware.GetReqID(r.Context()), "method", r.Method, "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, internalErrorMessage)
}

// rulesError reports a missing statutory rule version as a 422 the operator can act on; anything else is an internal error.
func rulesError(w http.ResponseWriter, r *http.Request, err error) {
	var missing *ruleMissingError
	if errors.As(err, &missing) {
		writeError(w, http.StatusUnprocessableEntity, missing.Error())
		return
	}
	internalError(w, r, err)
}

// scanOptional scans a single-row query where "no row" is an empty result, not a failure.
// Any other error (connection loss, cancelled context) is returned so the caller can fail
// instead of continuing with a silent zero value. A malformed uuid in a caller-supplied id
// (SQLSTATE 22P02) means that record does not exist, so it also counts as an empty result.
func scanOptional(row *sql.Row, dest ...any) error {
	err := row.Scan(dest...)
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "22P02" {
		return nil
	}
	return err
}
