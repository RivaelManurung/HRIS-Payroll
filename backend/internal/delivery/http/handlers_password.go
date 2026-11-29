package http

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"sistem-payroll/backend/internal/domain/identity"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const maxPasswordAttempts, passwordAttemptWindow = 5, 15 * time.Minute

func (s *Server) passwordMinLength(companyID string) int {
	n := int(num(s.loadSettings(companyID), "security.password_min_length"))
	if n < identity.MinPasswordFloor {
		return identity.MinPasswordFloor
	}
	return n
}

// HandleChangePassword lets a signed-in user choose a new password. It returns a fresh token, because every older token stops working.
func (s *Server) HandleChangePassword(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	var hash, email, name string
	var ext sql.NullString
	if err := s.DB.QueryRow(`SELECT password_hash, email, name, employee_external_id FROM users WHERE id::text = $1 AND is_active`, c.UserID).Scan(&hash, &email, &name, &ext); err != nil {
		writeError(w, http.StatusUnauthorized, "Sesi tidak valid")
		return
	}
	var failures int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE user_id::text = $1 AND action = 'PASSWORD_CHANGE_FAILED' AND created_at > $2`, c.UserID, time.Now().Add(-passwordAttemptWindow)), &failures); err != nil {
		internalError(w, r, err)
		return
	}
	if failures >= maxPasswordAttempts {
		writeError(w, http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.")
		return
	}
	if !auth.CheckPasswordHash(in.Current, hash) && !(s.DemoPasswordLogin && in.Current == "password123") {
		RecordAuditLog(s.DB, c.UserID, "PASSWORD_CHANGE_FAILED", "User", c.UserID, nil, r.RemoteAddr)
		writeError(w, http.StatusBadRequest, "Kata sandi saat ini salah")
		return
	}
	if in.New == in.Current {
		writeError(w, http.StatusBadRequest, "Kata sandi baru harus berbeda dari yang lama")
		return
	}
	if err := identity.ValidatePassword(in.New, email, s.passwordMinLength(c.CompanyID)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	newHash, err := auth.HashPassword(in.New)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kata sandi")
		return
	}
	if _, err := s.DB.Exec(`UPDATE users SET password_hash = $1, password_changed_at = date_trunc('second', NOW()), must_change_password = FALSE, updated_at = NOW() WHERE id::text = $2`, newHash, c.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kata sandi")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "PASSWORD_CHANGED", "User", c.UserID, nil, r.RemoteAddr)
	token, err := auth.GenerateToken(c.UserID, c.CompanyID, ext.String, email, c.Role, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kata sandi diubah, silakan masuk kembali")
		return
	}
	setSessionCookie(w, token)
	resp := map[string]string{"message": "Kata sandi diubah"}
	if wantsTokenInBody(r) {
		resp["token"] = token
	}
	writeJSON(w, http.StatusOK, resp)
}

// HandleResetUserPassword sets a random temporary password for another user and shows it once. Sessions of that user end immediately.
func (s *Server) HandleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	actor := principalFrom(r.Context())
	targetID := chi.URLParam(r, "id")
	if targetID == c.UserID {
		writeError(w, http.StatusForbidden, "Gunakan menu ganti kata sandi untuk akun Anda sendiri")
		return
	}
	var roleID, email string
	if err := s.DB.QueryRow(`SELECT role_id::text, email FROM users WHERE id::text = $1 AND company_id = $2`, targetID, c.CompanyID).Scan(&roleID, &email); err != nil {
		writeError(w, http.StatusNotFound, "Pengguna tidak ditemukan")
		return
	}
	_, perms, err := s.rolePermissions(s.DB, roleID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca peran")
		return
	}
	if len(rbac.MissingFrom(actor.Perms, mapKeys(perms))) > 0 {
		writeError(w, http.StatusForbidden, "Akun ini memiliki wewenang lebih besar dari Anda")
		return
	}
	temp := identity.GeneratePassword()
	hash, err := auth.HashPassword(temp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat kata sandi")
		return
	}
	if _, err := s.DB.Exec(`UPDATE users SET password_hash = $1, password_changed_at = date_trunc('second', NOW()), must_change_password = TRUE, updated_at = NOW() WHERE id::text = $2`, hash, targetID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengatur ulang kata sandi")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "PASSWORD_RESET", "User", targetID, map[string]any{"email": email}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kata sandi sementara dibuat. Sampaikan langsung kepada pemiliknya; tidak akan ditampilkan lagi.", "temporary_password": temp})
}

// HandleLogout revokes every token issued to the caller up to now.
func (s *Server) HandleLogout(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	if _, err := s.DB.Exec(`UPDATE users SET tokens_valid_after = NOW() WHERE id::text = $1`, c.UserID); err != nil {
		internalError(w, r, err)
		return
	}
	RecordAuditLog(s.DB, c.UserID, "LOGOUT", "User", c.UserID, nil, r.RemoteAddr)
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Anda sudah keluar"})
}
