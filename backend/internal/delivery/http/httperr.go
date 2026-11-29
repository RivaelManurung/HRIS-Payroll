package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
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
