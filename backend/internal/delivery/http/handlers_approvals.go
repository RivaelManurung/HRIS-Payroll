package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sistem-payroll/backend/internal/domain/people"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/approval"
	"sistem-payroll/backend/internal/domain/leave"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const requestsUnion = `
	SELECT 'leave' AS kind, lr.id::text AS id, lr.company_id, lr.employee_external_id AS ext_id,
	       lt.name AS label, COALESCE(lr.reason, '') AS detail, lr.status, lr.created_at,
	       lr.start_date::text AS start_date, lr.end_date::text AS end_date,
	       lr.total_days::float8 AS days, 0::bigint AS amount, 0::float8 AS hours,
	       COALESCE(lr.decision_note, '') AS note
	FROM leave_requests lr JOIN leave_types lt ON lt.id = lr.leave_type_id
	UNION ALL
	SELECT er.type, er.id::text, er.company_id, er.employee_external_id,
	       CASE er.type WHEN 'overtime' THEN 'Lembur' WHEN 'reimbursement' THEN 'Reimbursement' ELSE 'Pinjaman' END,
	       COALESCE(er.reason, ''), er.status, er.created_at,
	       er.request_date::text, er.request_date::text,
	       0::float8, COALESCE(er.amount, 0), COALESCE(er.hours, 0)::float8, COALESCE(er.decision_note, '')
	FROM employee_requests er`

const (
	minRejectReasonLength = 10
	maxDecisionNoteLength = 500
)

const requestColumns = `q.kind, q.id, q.ext_id, q.label, q.detail, q.status, q.created_at, q.start_date, q.end_date, q.days, q.amount, q.hours, q.note,
	COALESCE((SELECT u.name FROM users u WHERE u.employee_external_id = q.ext_id LIMIT 1),
	         (SELECT es.name FROM employee_snapshots es WHERE es.employee_external_id = q.ext_id AND es.company_id = q.company_id LIMIT 1),
	         q.ext_id) AS employee_name`

type requestView struct {
	Kind         string    `json:"kind"`
	ID           string    `json:"id"`
	EmployeeID   string    `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Label        string    `json:"label"`
	Detail       string    `json:"detail"`
	Status       string    `json:"status"`
	SubmittedAt  time.Time `json:"submitted_at"`
	StartDate    string    `json:"start_date"`
	EndDate      string    `json:"end_date"`
	Days         float64   `json:"days"`
	Amount       int64     `json:"amount"`
	Hours        float64   `json:"hours"`
	Note         string    `json:"note"`
}

func (s *Server) queryRequests(where string, args ...interface{}) ([]requestView, error) {
	rows, err := s.DB.Query(
		`SELECT `+requestColumns+` FROM (`+requestsUnion+`) q WHERE `+where+` ORDER BY q.created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []requestView{}
	for rows.Next() {
		var v requestView
		if err := rows.Scan(&v.Kind, &v.ID, &v.EmployeeID, &v.Label, &v.Detail, &v.Status, &v.SubmittedAt,
			&v.StartDate, &v.EndDate, &v.Days, &v.Amount, &v.Hours, &v.Note, &v.EmployeeName); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func statusFilter(r *http.Request, argPos int) (string, []interface{}) {
	status := r.URL.Query().Get("status")
	switch status {
	case "pending", "approved", "rejected", "cancelled":
		return fmt.Sprintf(" AND q.status = $%d", argPos), []interface{}{status}
	}
	return "", nil
}

// requestFilters turns the list query string into extra SQL conditions on the request view (alias q), numbering placeholders after the scope's own.
func requestFilters(r *http.Request, next int, withStatus bool) (string, []interface{}) {
	q := r.URL.Query()
	var cond strings.Builder
	var args []interface{}
	add := func(sql string, v interface{}) {
		args = append(args, v)
		cond.WriteString(" AND " + strings.ReplaceAll(sql, "?", fmt.Sprintf("$%d", next+len(args)-1)))
	}
	if withStatus {
		switch q.Get("status") {
		case "pending", "approved", "rejected", "cancelled":
			add("q.status = ?", q.Get("status"))
		}
	}
	switch q.Get("kind") {
	case "leave", "overtime", "reimbursement", "loan":
		add("q.kind = ?", q.Get("kind"))
	}
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		pat := "%" + people.EscapeLike(t) + "%"
		args = append(args, pat)
		cond.WriteString(fmt.Sprintf(" AND (q.ext_id ILIKE $%[1]d OR q.detail ILIKE $%[1]d OR q.label ILIKE $%[1]d OR EXISTS (SELECT 1 FROM employee_snapshots es WHERE es.company_id = q.company_id AND es.employee_external_id = q.ext_id AND es.name ILIKE $%[1]d))", next+len(args)-1))
	}
	if d, err := time.Parse("2006-01-02", q.Get("from")); err == nil {
		add("q.created_at >= ?", d)
	}
	if d, err := time.Parse("2006-01-02", q.Get("to")); err == nil {
		add("q.created_at < ?", d.AddDate(0, 0, 1))
	}
	if v, err := strconv.ParseInt(q.Get("min_amount"), 10, 64); err == nil && v > 0 {
		add("q.amount >= ?", v)
	}
	if v, err := strconv.ParseInt(q.Get("max_amount"), 10, 64); err == nil && v > 0 {
		add("q.amount <= ?", v)
	}
	if dep := q.Get("department_id"); dep != "" {
		add("EXISTS (SELECT 1 FROM employee_snapshots es WHERE es.company_id = q.company_id AND es.employee_external_id = q.ext_id AND es.period_id IS NULL AND es.department_id::text = ?)", dep)
	}
	return cond.String(), args
}

var requestSorts = map[string]string{
	"newest": "q.created_at DESC", "oldest": "q.created_at ASC", "amount_desc": "q.amount DESC, q.created_at DESC", "amount_asc": "q.amount ASC, q.created_at DESC",
}

// HandleListApprovals returns the requests the caller is allowed to decide, scoped by role. With ?page= it filters, sorts and pages on the server
// and answers with totals; without it the older plain list is kept.
func (s *Server) HandleListApprovals(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	where, args, ok := approvalScope(principalFrom(r.Context()), claims)
	if !ok {
		writeError(w, http.StatusForbidden, "Anda tidak memiliki akses ke antrean persetujuan")
		return
	}
	if r.URL.Query().Get("page") == "" {
		extra, extraArgs := statusFilter(r, len(args)+1)
		list, err := s.queryRequests(where+extra, append(args, extraArgs...)...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat antrean persetujuan")
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 25
	}
	extra, extraArgs := requestFilters(r, len(args)+1, true)
	all := append(append([]interface{}{}, args...), extraArgs...)
	var total int
	var amount int64
	if err := s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(q.amount), 0) FROM (`+requestsUnion+`) q WHERE `+where+extra, all...).Scan(&total, &amount); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat antrean persetujuan")
		return
	}
	order := requestSorts[r.URL.Query().Get("sort")]
	if order == "" {
		order = requestSorts["newest"]
	}
	rows, err := s.DB.Query(`SELECT `+requestColumns+` FROM (`+requestsUnion+`) q WHERE `+where+extra+` ORDER BY `+order+fmt.Sprintf(` LIMIT %d OFFSET %d`, size, (page-1)*size), all...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat antrean persetujuan")
		return
	}
	defer rows.Close()
	items := []requestView{}
	for rows.Next() {
		var v requestView
		if err := rows.Scan(&v.Kind, &v.ID, &v.EmployeeID, &v.Label, &v.Detail, &v.Status, &v.SubmittedAt, &v.StartDate, &v.EndDate, &v.Days, &v.Amount, &v.Hours, &v.Note, &v.EmployeeName); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat antrean persetujuan")
			return
		}
		items = append(items, v)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total, "page": page, "page_size": size, "total_amount": amount})
}

func (s *Server) HandlePortalListRequests(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	list, err := s.queryRequests("q.company_id = $1 AND q.ext_id = $2", claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pengajuan")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

const maxRequestAmount = 999_999_999_999

func (s *Server) HandlePortalCreateRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	var req struct {
		Type           string  `json:"type"`
		Amount         int64   `json:"amount"`
		Hours          float64 `json:"hours"`
		RequestDate    string  `json:"request_date"`
		Reason         string  `json:"reason"`
		IdempotencyKey string  `json:"idempotency_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Data pengajuan tidak valid")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if _, err := time.Parse("2006-01-02", req.RequestDate); err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal pengajuan tidak valid")
		return
	}
	if req.Reason == "" {
		writeError(w, http.StatusBadRequest, "Alasan wajib diisi")
		return
	}
	switch req.Type {
	case "overtime":
		if req.Hours <= 0 || req.Hours > 24 {
			writeError(w, http.StatusBadRequest, "Jam lembur harus antara 0 dan 24")
			return
		}
		req.Amount = 0
	case "reimbursement":
		if req.Amount < 1 || req.Amount > maxRequestAmount {
			writeError(w, http.StatusBadRequest, "Nominal reimbursement tidak valid")
			return
		}
		req.Hours = 0
	default:
		writeError(w, http.StatusBadRequest, "Jenis pengajuan tidak didukung")
		return
	}
	if len(req.IdempotencyKey) > 64 {
		writeError(w, http.StatusBadRequest, "Kunci idempotensi terlalu panjang")
		return
	}
	var key interface{}
	if req.IdempotencyKey != "" {
		key = req.IdempotencyKey
	}

	var active bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL AND is_active)`,
		claims.CompanyID, claims.EmployeeExternalID), &active); err != nil {
		internalError(w, r, err)
		return
	}
	if !active {
		writeError(w, http.StatusBadRequest, "Karyawan aktif tidak ditemukan")
		return
	}

	if req.Type == "overtime" {
		if msg, err := s.overtimeLimitViolation(claims.CompanyID, claims.EmployeeExternalID, req.RequestDate, req.Hours, req.IdempotencyKey); err != nil {
			internalError(w, r, err)
			return
		} else if msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}

	var id string
	err := s.DB.QueryRow(`
		INSERT INTO employee_requests (id, company_id, employee_external_id, type, amount, hours, request_date, reason, status, idempotency_key)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7, 'pending', $8)
		ON CONFLICT (company_id, employee_external_id, idempotency_key) WHERE idempotency_key IS NOT NULL
		DO UPDATE SET updated_at = employee_requests.updated_at
		RETURNING id`,
		claims.CompanyID, claims.EmployeeExternalID, req.Type, req.Amount, req.Hours, req.RequestDate, req.Reason, key,
	).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengajuan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "SUBMIT_REQUEST", "EmployeeRequest", id, map[string]interface{}{"type": req.Type}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Pengajuan berhasil dikirim", "id": id})
}

func requestTable(kind approval.Kind) string {
	if kind == approval.KindLeave {
		return "leave_requests"
	}
	return "employee_requests"
}

func (s *Server) HandlePortalCancelRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	kind, ok := approval.ParseKind(chi.URLParam(r, "kind"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Jenis pengajuan tidak dikenal")
		return
	}
	reason, ok := requireReason(w, r)
	if !ok {
		return
	}
	res, err := s.DB.Exec(
		`UPDATE `+requestTable(kind)+` SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP
		 WHERE id = $1 AND company_id = $2 AND employee_external_id = $3 AND status = 'pending'`,
		chi.URLParam(r, "id"), claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pengajuan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Hanya pengajuan milik Anda yang masih menunggu yang dapat dibatalkan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CANCEL_REQUEST", string(kind), chi.URLParam(r, "id"), map[string]interface{}{"reason": reason}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengajuan dibatalkan"})
}

type lockedRequest struct {
	extID       string
	status      string
	leaveTypeID string
	days        float64
}

func lockRequest(tx *sql.Tx, kind approval.Kind, id, companyID string) (lockedRequest, error) {
	var lr lockedRequest
	if kind == approval.KindLeave {
		err := tx.QueryRow(`
			SELECT employee_external_id, status, leave_type_id::text, total_days::float8
			FROM leave_requests WHERE id = $1 AND company_id = $2 FOR UPDATE`, id, companyID,
		).Scan(&lr.extID, &lr.status, &lr.leaveTypeID, &lr.days)
		return lr, err
	}
	err := tx.QueryRow(`
		SELECT employee_external_id, status FROM employee_requests
		WHERE id = $1 AND company_id = $2 AND type = $3 FOR UPDATE`, id, companyID, string(kind),
	).Scan(&lr.extID, &lr.status)
	return lr, err
}

func (s *Server) HandleDecideRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	kind, ok := approval.ParseKind(chi.URLParam(r, "kind"))
	decision := chi.URLParam(r, "decision")
	if !ok || (decision != "approve" && decision != "reject") {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	note := strings.TrimSpace(body.Note)
	if decision == "reject" && utf8.RuneCountInString(note) < minRejectReasonLength {
		writeError(w, http.StatusBadRequest, "Alasan penolakan wajib diisi (minimal 10 karakter)")
		return
	}
	if utf8.RuneCountInString(note) > maxDecisionNoteLength {
		writeError(w, http.StatusBadRequest, "Catatan maksimal 500 karakter")
		return
	}
	id := chi.URLParam(r, "id")

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	lr, err := lockRequest(tx, kind, id, claims.CompanyID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Pengajuan tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pengajuan tidak valid")
		return
	}

	var isTeam bool
	if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM supervisor_mappings
		WHERE company_id = $1 AND employee_external_id = $2 AND supervisor_external_id = $3)`,
		claims.CompanyID, lr.extID, claims.EmployeeExternalID), &isTeam); err != nil {
		internalError(w, r, err)
		return
	}
	rel := approval.Relation{IsTeamMember: isTeam, IsSelf: lr.extID == claims.EmployeeExternalID}
	if !approval.CanDecide(principalFrom(r.Context()).Has, kind, rel) {
		writeError(w, http.StatusForbidden, "Anda tidak berwenang memutuskan pengajuan ini")
		return
	}
	if lr.status != "pending" {
		writeError(w, http.StatusConflict, "Pengajuan sudah diputuskan")
		return
	}

	newStatus := "approved"
	if decision == "reject" {
		newStatus = "rejected"
	}
	if _, err := tx.Exec(`UPDATE `+requestTable(kind)+`
		SET status = $1, decided_by = $2, decided_at = CURRENT_TIMESTAMP, decision_note = NULLIF($3, ''), updated_at = CURRENT_TIMESTAMP
		WHERE id = $4`, newStatus, claims.UserID, note, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan keputusan")
		return
	}
	if kind == approval.KindLeave && newStatus == "approved" {
		if err := writeLeaveUsage(tx, claims.CompanyID, lr.extID, lr.leaveTypeID, id, lr.days); err != nil {
			var refused leaveBalanceError
			if errors.As(err, &refused) {
				writeError(w, http.StatusConflict, refused.Error())
				return
			}
			internalError(w, r, err)
			return
		}
	}
	title := "Pengajuan disetujui"
	if newStatus == "rejected" {
		title = "Pengajuan ditolak"
	}
	if _, err := tx.Exec(`
		INSERT INTO notifications (id, user_id, title, message, channel, metadata_json)
		SELECT uuid_generate_v4(), u.id, $1, $2, 'in_app', $3::jsonb
		FROM users u WHERE u.employee_external_id = $4 AND u.company_id = $5`,
		title, note, fmt.Sprintf(`{"kind":%q,"request_id":%q}`, kind, id), lr.extID, claims.CompanyID); err != nil {
		internalError(w, r, err)
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan keputusan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "DECIDE_REQUEST", string(kind), id,
		map[string]interface{}{"decision": newStatus, "employee": lr.extID}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": title, "status": newStatus})
}

// approvalScope builds the WHERE clause for requests the caller may decide; ok is false when they may decide none.
func approvalScope(pr *Principal, claims *auth.Claims) (where string, args []interface{}, ok bool) {
	where = "q.company_id = $1"
	args = []interface{}{claims.CompanyID}
	if pr.Has(rbac.ApprovalsAll) {
		return where, args, true
	}
	var scopes []string
	if pr.Has(rbac.ApprovalsTeam) {
		args = append(args, claims.EmployeeExternalID)
		scopes = append(scopes, `q.ext_id IN (SELECT employee_external_id FROM supervisor_mappings
			WHERE company_id = $1 AND supervisor_external_id = $2)`)
	}
	if pr.Has(rbac.ApprovalsMoney) {
		scopes = append(scopes, "q.kind IN ('reimbursement', 'loan')")
	}
	if len(scopes) == 0 {
		return where, args, false
	}
	return where + " AND (" + strings.Join(scopes, " OR ") + ")", args, true
}

type historyEntry struct {
	Action string    `json:"action"`
	Actor  string    `json:"actor"`
	At     time.Time `json:"at"`
}

// HandleGetRequest shows one request to its owner, or to anyone whose approval scope covers it.
// scopedRequests returns the request when the caller owns it or may decide it, otherwise nothing.
func (s *Server) scopedRequests(r *http.Request, kind approval.Kind, id string) ([]requestView, bool, error) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	where, args, scoped := approvalScope(principalFrom(r.Context()), claims)
	cond := "q.company_id = $1 AND q.kind = $2 AND q.id = $3 AND (q.ext_id = $4"
	cargs := []interface{}{claims.CompanyID, string(kind), id, claims.EmployeeExternalID}
	if scoped {
		// Re-number the scope placeholders after the four fixed ones.
		scopeSQL := strings.TrimPrefix(where, "q.company_id = $1")
		scopeSQL = strings.TrimPrefix(scopeSQL, " AND ")
		if scopeSQL != "" {
			scopeSQL = strings.ReplaceAll(scopeSQL, "$2", "$5")
			cond += " OR " + scopeSQL
			cargs = append(cargs, args[1:]...)
		} else {
			cond += " OR TRUE"
		}
	}
	cond += ")"

	items, err := s.queryRequests(cond, cargs...)
	return items, scoped, err
}

func (s *Server) HandleGetRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	kind, ok := approval.ParseKind(chi.URLParam(r, "kind"))
	id := chi.URLParam(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "Jenis pengajuan tidak dikenal")
		return
	}

	items, scoped, err := s.scopedRequests(r, kind, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pengajuan tidak valid")
		return
	}
	if len(items) == 0 {
		writeError(w, http.StatusNotFound, "Pengajuan tidak ditemukan")
		return
	}

	history := []historyEntry{}
	rows, err := s.DB.Query(`
		SELECT a.action, COALESCE(u.name, 'Sistem'), a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id
		WHERE a.entity_id = $1 AND a.action IN ('SUBMIT_REQUEST', 'CANCEL_REQUEST', 'DECIDE_REQUEST')
		ORDER BY a.created_at`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var h historyEntry
			if rows.Scan(&h.Action, &h.Actor, &h.At) == nil {
				history = append(history, h)
			}
		}
	}
	attachment := ""
	if kind == approval.KindLeave {
		_ = s.DB.QueryRow(`SELECT COALESCE(a.filename, '') FROM leave_requests lr LEFT JOIN leave_attachments a ON a.id = lr.attachment_id WHERE lr.id = $1::uuid AND lr.company_id = $2`, id, claims.CompanyID).Scan(&attachment)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"request":    items[0],
		"attachment": attachment,
		"history":    history,
		"can_decide": scoped && items[0].Status == "pending" && items[0].EmployeeID != claims.EmployeeExternalID,
		"can_cancel": items[0].Status == "pending" && items[0].EmployeeID == claims.EmployeeExternalID,
	})
}

// overtimeLimitViolation returns the refusal text when a workday overtime request would break the daily or weekly limit.
// Pending and approved requests count; a retry of the same idempotency key is not counted against itself.
func (s *Server) overtimeLimitViolation(companyID, ext, date string, hours float64, idempotencyKey string) (string, error) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", err
	}
	if workday, err := s.isWorkday(companyID, day); err != nil || !workday {
		return "", err
	}
	cfg := s.loadSettings(companyID)
	weekStart := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	rows, err := s.DB.Query(`SELECT request_date, COALESCE(SUM(hours), 0)::float8 FROM employee_requests
		WHERE company_id = $1 AND employee_external_id = $2 AND type = 'overtime' AND status IN ('pending', 'approved')
		  AND request_date BETWEEN $3 AND $4 AND ($5::text = '' OR idempotency_key IS DISTINCT FROM $5::text)
		GROUP BY request_date`, companyID, ext, weekStart, weekStart.AddDate(0, 0, 6), idempotencyKey)
	if err != nil {
		return "", err
	}
	type dayHours struct {
		date  time.Time
		hours float64
	}
	var existing []dayHours
	for rows.Next() {
		var d dayHours
		if err := rows.Scan(&d.date, &d.hours); err != nil {
			rows.Close()
			return "", err
		}
		existing = append(existing, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	dayTotal, weekTotal := hours, hours
	for _, d := range existing {
		if workday, err := s.isWorkday(companyID, d.date); err != nil {
			return "", err
		} else if !workday {
			continue
		}
		weekTotal += d.hours
		if d.date.Equal(day) {
			dayTotal += d.hours
		}
	}
	if err := overtime.CheckLimits(dayTotal, weekTotal, num(cfg, "overtime.max_hours_per_day"), num(cfg, "overtime.max_hours_per_week")); err != nil {
		return err.Error(), nil
	}
	return "", nil
}

type leaveBalanceError string

func (e leaveBalanceError) Error() string { return string(e) }

// writeLeaveUsage re-reads the balance under a per-employee-and-type lock, so two approvals racing for the same balance
// cannot both pass the check that the submission made earlier.
func writeLeaveUsage(tx *sql.Tx, companyID, ext, leaveTypeID, requestID string, days float64) error {
	var policy leave.BalancePolicy
	if err := tx.QueryRow(`SELECT is_paid, balance_mode, allow_negative, max_negative::float8 FROM leave_types WHERE id = $1::uuid AND company_id = $2`,
		leaveTypeID, companyID).Scan(&policy.IsPaid, &policy.Mode, &policy.AllowNegative, &policy.MaxNegative); err != nil {
		return err
	}
	if policy.Mode == leave.ModeUnlimited {
		return nil
	}
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "leave:"+companyID+":"+ext+":"+leaveTypeID); err != nil {
		return err
	}
	if policy.Tracks() {
		var balance float64
		if err := tx.QueryRow(`SELECT COALESCE(SUM(amount), 0)::float8 FROM leave_balance_ledgers
			WHERE company_id = $1 AND employee_external_id = $2 AND leave_type_id = $3::uuid`, companyID, ext, leaveTypeID).Scan(&balance); err != nil {
			return err
		}
		if err := leave.CheckBalance(policy, balance, days); err != nil {
			return leaveBalanceError("Pengajuan tidak dapat disetujui: " + err.Error())
		}
	}
	_, err := tx.Exec(`
		INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, reference_id, notes)
		VALUES (uuid_generate_v4(), $1, $2, $3, 'usage', $4, $5, 'Cuti disetujui')`,
		companyID, ext, leaveTypeID, -days, requestID)
	return err
}
