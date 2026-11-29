package http

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/leave"
)

func (s *Server) HandleListLeaveTypes(w http.ResponseWriter, r *http.Request) {
	s.respondList(w, `
		SELECT lt.id::text, lt.code, lt.name, lt.is_paid::text, lt.requires_attachment::text, COALESCE(lt.max_consecutive_days, 0)::text, COALESCE(lt.gender_specific, 'all'),
		       lt.half_day_allowed::text, lt.is_active::text, lt.allow_negative::text, lt.max_negative::text, lt.balance_mode,
		       (SELECT COUNT(*) FROM leave_requests lr WHERE lr.leave_type_id = lt.id)::text
		FROM leave_types lt WHERE lt.company_id = $1 ORDER BY lt.is_active DESC, lt.name`,
		[]string{"id", "code", "name", "is_paid", "requires_attachment", "max_consecutive_days", "gender", "half_day_allowed", "is_active", "allow_negative", "max_negative", "balance_mode", "requests"}, claimsOf(r).CompanyID)
}

type leaveTypeBody struct {
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	IsPaid             bool    `json:"is_paid"`
	RequiresAttachment bool    `json:"requires_attachment"`
	MaxConsecutiveDays int     `json:"max_consecutive_days"`
	Gender             string  `json:"gender"`
	HalfDayAllowed     bool    `json:"half_day_allowed"`
	AllowNegative      bool    `json:"allow_negative"`
	MaxNegative        float64 `json:"max_negative"`
	BalanceMode        string  `json:"balance_mode"`
	Active             *bool   `json:"is_active"`
}

func (s *Server) saveLeaveType(w http.ResponseWriter, r *http.Request, id string) {
	c := claimsOf(r)
	var body leaveTypeBody
	if !decodeBody(w, r, &body) {
		return
	}
	in := leave.LeaveTypeInput{Code: body.Code, Name: body.Name, IsPaid: body.IsPaid, RequiresAttachment: body.RequiresAttachment,
		MaxConsecutiveDays: body.MaxConsecutiveDays, Gender: body.Gender, HalfDayAllowed: body.HalfDayAllowed,
		AllowNegative: body.AllowNegative, MaxNegative: body.MaxNegative, BalanceMode: body.BalanceMode}
	if err := in.Validate(id == ""); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	active := true
	if body.Active != nil {
		active = *body.Active
	}
	var err error
	if id == "" {
		err = s.DB.QueryRow(`INSERT INTO leave_types (id, company_id, code, name, is_paid, requires_attachment, max_consecutive_days, gender_specific, half_day_allowed, is_active, created_by, allow_negative, max_negative, balance_mode)
			VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING id::text`,
			c.CompanyID, in.Code, in.Name, in.IsPaid, in.RequiresAttachment, in.MaxConsecutiveDays, in.Gender, in.HalfDayAllowed, active, c.UserID,
			in.AllowNegative, in.MaxNegative, in.BalanceMode).Scan(&id)
	} else {
		var res sql.Result
		if res, err = s.DB.Exec(`UPDATE leave_types SET name = $1, is_paid = $2, requires_attachment = $3, max_consecutive_days = $4, gender_specific = $5, half_day_allowed = $6, is_active = $7,
			allow_negative = $10, max_negative = $11, balance_mode = $12
			WHERE id = $8::uuid AND company_id = $9`, in.Name, in.IsPaid, in.RequiresAttachment, in.MaxConsecutiveDays, in.Gender, in.HalfDayAllowed, active, id, c.CompanyID,
			in.AllowNegative, in.MaxNegative, in.BalanceMode); err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Jenis cuti tidak ditemukan")
				return
			}
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Kode jenis cuti sudah dipakai")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_LEAVE_TYPE", "LeaveType", id, map[string]interface{}{"name": in.Name, "active": active, "balance_mode": in.BalanceMode, "allow_negative": in.AllowNegative, "max_negative": in.MaxNegative}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Jenis cuti disimpan", "id": id})
}

func (s *Server) HandleCreateLeaveType(w http.ResponseWriter, r *http.Request) {
	s.saveLeaveType(w, r, "")
}
func (s *Server) HandleUpdateLeaveType(w http.ResponseWriter, r *http.Request) {
	s.saveLeaveType(w, r, chi.URLParam(r, "id"))
}
