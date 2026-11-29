package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

type contextKey string

const (
	UserContextKey contextKey = "authUser"
)

func contextWithClaims(r *http.Request, claims *auth.Claims) context.Context {
	return context.WithValue(r.Context(), UserContextKey, claims)
}

// RequireRole checks whether the authenticated user has one of the allowed roles
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := r.Context().Value(UserContextKey).(*auth.Claims)
			if !ok || claims == nil {
				http.Error(w, `{"error": "Forbidden: No user context found"}`, http.StatusForbidden)
				return
			}

			// Super Admin always bypasses role check
			if claims.Role == "Super Admin" {
				next.ServeHTTP(w, r)
				return
			}

			for _, allowed := range allowedRoles {
				if strings.EqualFold(claims.Role, allowed) {
					next.ServeHTTP(w, r)
					return
				}
			}

			writeError(w, http.StatusForbidden, "Akses ditolak")
		})
	}
}

// auditExecer is satisfied by *sql.DB and *sql.Tx.
type auditExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// RecordAuditLogTx writes the audit row on the caller's transaction so the business change and its trail commit or
// roll back together. Financial actions must treat a returned error as a reason to abort.
func RecordAuditLogTx(q auditExecer, userID, action, entityType, entityID string, changes any, ip string) error {
	changesBytes, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = q.Exec(`
		INSERT INTO audit_logs (id, user_id, action, entity_type, entity_id, changes_json, ip_address)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6)
	`, userID, action, entityType, entityID, changesBytes, ip)
	return err
}

// RecordAuditLog writes an audit trail entry outside any transaction; use it only for non-financial events.
func RecordAuditLog(db *sql.DB, userID, action, entityType, entityID string, changes any, ip string) {
	if db == nil {
		return
	}
	if err := RecordAuditLogTx(db, userID, action, entityType, entityID, changes, ip); err != nil {
		slog.Error("audit log write failed", "action", action, "entity_id", entityID, "error", err)
	}
}
