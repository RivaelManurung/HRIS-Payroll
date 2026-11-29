package http

import (
	"net/http"
	"strconv"
	"time"

	"sistem-payroll/backend/internal/domain/people"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const auditPageSize = 25

// HandleListAuditLogs lists audit rows written by users of the actor's company.
func (s *Server) HandleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	where := ` WHERE u.company_id = $1`
	args := []interface{}{claims.CompanyID}
	add := func(cond string, v interface{}) {
		args = append(args, v)
		where += " AND " + cond + "$" + strconv.Itoa(len(args))
	}
	if a := q.Get("action"); a != "" {
		add("a.action = ", a)
	}
	if t := q.Get("q"); t != "" {
		add("(u.name ILIKE ", "%"+people.EscapeLike(t)+"%")
		where += " OR a.entity_id ILIKE $" + strconv.Itoa(len(args)) + " OR a.entity_type ILIKE $" + strconv.Itoa(len(args)) + ")"
	}
	if d, err := time.Parse(dateLayout, q.Get("from")); err == nil {
		add("a.created_at >= ", d)
	}
	if d, err := time.Parse(dateLayout, q.Get("to")); err == nil {
		add("a.created_at < ", d.AddDate(0, 0, 1))
	}

	var total int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM audit_logs a JOIN users u ON u.id = a.user_id`+where, args...), &total); err != nil {
		internalError(w, r, err)
		return
	}

	args = append(args, auditPageSize, (page-1)*auditPageSize)
	rows, err := s.DB.Query(`
		SELECT a.id::text, COALESCE(u.name, ''), a.action, a.entity_type, a.entity_id, COALESCE(a.changes_json::text, ''), COALESCE(a.ip_address, ''), a.created_at
		FROM audit_logs a JOIN users u ON u.id = a.user_id`+where+`
		ORDER BY a.created_at DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat log audit")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, user, action, et, eid, changes, ip string
		var at time.Time
		if rows.Scan(&id, &user, &action, &et, &eid, &changes, &ip, &at) != nil {
			continue
		}
		items = append(items, map[string]interface{}{"id": id, "user": user, "action": action, "entity_type": et, "entity_id": eid, "changes": changes, "ip": ip, "created_at": at})
	}
	actions := []string{}
	if ar, err := s.DB.Query(`SELECT DISTINCT a.action FROM audit_logs a JOIN users u ON u.id = a.user_id WHERE u.company_id = $1 ORDER BY 1`, claims.CompanyID); err == nil {
		for ar.Next() {
			var a string
			if ar.Scan(&a) == nil {
				actions = append(actions, a)
			}
		}
		ar.Close()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total, "page": page, "page_size": auditPageSize, "actions": actions})
}
