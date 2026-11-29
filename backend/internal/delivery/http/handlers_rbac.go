package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type roleView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"user_count"`
}

func (s *Server) queryRoles() ([]roleView, error) {
	rows, err := s.DB.Query(`
		SELECT r.id::text, r.name, COALESCE(r.description, ''), r.is_system,
		       COALESCE((SELECT ARRAY_AGG(rp.permission ORDER BY rp.permission) FROM role_permissions rp WHERE rp.role_id = r.id), '{}'),
		       (SELECT COUNT(*) FROM users u WHERE u.role_id = r.id AND u.is_active)
		FROM roles r ORDER BY r.is_system DESC, r.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []roleView{}
	for rows.Next() {
		var v roleView
		if err := rows.Scan(&v.ID, &v.Name, &v.Description, &v.IsSystem, pq.Array(&v.Permissions), &v.UserCount); err != nil {
			return nil, err
		}
		if v.Name == "Super Admin" {
			v.Permissions = rbac.DefaultRolePermissions["Super Admin"]
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (s *Server) HandleListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.queryRoles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat peran")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"roles": roles, "catalog": rbac.Catalog})
}

// HandleSetRolePermissions replaces a role's permissions. The caller may only add or remove
// permissions they hold themselves, and never edits their own role or the locked Super Admin role.
func (s *Server) HandleSetRolePermissions(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	actor := principalFrom(r.Context())
	roleID := chi.URLParam(r, "id")

	var req struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	next := map[string]bool{}
	for _, p := range req.Permissions {
		if !rbac.IsValid(p) {
			writeError(w, http.StatusBadRequest, "Permission tidak dikenal: "+p)
			return
		}
		next[p] = true
	}
	wanted := make([]string, 0, len(next))
	for p := range next {
		wanted = append(wanted, p)
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	var name string
	var isSystem bool
	err = tx.QueryRow(`SELECT name, is_system FROM roles WHERE id = $1 FOR UPDATE`, roleID).Scan(&name, &isSystem)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Peran tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Peran tidak valid")
		return
	}
	if isSystem {
		writeError(w, http.StatusForbidden, "Peran sistem tidak dapat diubah")
		return
	}
	if roleID == actor.RoleID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat mengubah hak akses peran Anda sendiri")
		return
	}

	var current []string
	if err := tx.QueryRow(`SELECT COALESCE(ARRAY_AGG(permission), '{}') FROM role_permissions WHERE role_id = $1`, roleID).
		Scan(pq.Array(&current)); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca hak akses")
		return
	}
	added, removed := rbac.Diff(current, wanted)
	if missing := rbac.MissingFrom(actor.Perms, append(append([]string{}, added...), removed...)); len(missing) > 0 {
		sort.Strings(missing)
		writeError(w, http.StatusForbidden, "Anda tidak dapat mengubah permission yang tidak Anda miliki: "+missing[0])
		return
	}

	if _, err := tx.Exec(`DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan hak akses")
		return
	}
	for _, p := range wanted {
		if _, err := tx.Exec(`INSERT INTO role_permissions (role_id, permission) VALUES ($1, $2)`, roleID, p); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan hak akses")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan hak akses")
		return
	}
	sort.Strings(added)
	sort.Strings(removed)
	RecordAuditLog(s.DB, claims.UserID, "SET_ROLE_PERMISSIONS", "Role", roleID,
		map[string]interface{}{"role": name, "added": added, "removed": removed}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Hak akses peran " + name + " diperbarui"})
}

type userView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	EmployeeID string `json:"employee_external_id"`
	RoleID     string `json:"role_id"`
	Role       string `json:"role"`
	IsActive   bool   `json:"is_active"`
}

func (s *Server) HandleListUsers(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	rows, err := s.DB.Query(`
		SELECT u.id::text, u.name, u.email, COALESCE(u.employee_external_id, ''), r.id::text, r.name, u.is_active
		FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.company_id = $1 ORDER BY u.is_active DESC, u.name`, claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pengguna")
		return
	}
	defer rows.Close()
	users := []userView{}
	for rows.Next() {
		var u userView
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.EmployeeID, &u.RoleID, &u.Role, &u.IsActive); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat pengguna")
			return
		}
		users = append(users, u)
	}
	roles, err := s.queryRoles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat peran")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"users": users, "roles": roles})
}

func (s *Server) rolePermissions(tx execer, roleID string) (name string, perms map[string]bool, err error) {
	var list []string
	if err = tx.QueryRow(`SELECT r.name, COALESCE((SELECT ARRAY_AGG(permission) FROM role_permissions WHERE role_id = r.id), '{}')
		FROM roles r WHERE r.id = $1`, roleID).Scan(&name, pq.Array(&list)); err != nil {
		return "", nil, err
	}
	if name == "Super Admin" {
		list = rbac.DefaultRolePermissions["Super Admin"]
	}
	return name, rbac.SetOf(list), nil
}

// HandleUpdateUser changes a user's role or active flag. Callers cannot touch their own account,
// cannot manage an account that holds more than they do, and the last active Super Admin is protected.
func (s *Server) HandleUpdateUser(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	actor := principalFrom(r.Context())
	targetID := chi.URLParam(r, "id")

	var req struct {
		RoleID   *string `json:"role_id"`
		IsActive *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.RoleID == nil && req.IsActive == nil) {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	if targetID == claims.UserID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat mengubah akun Anda sendiri")
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()

	// Lock every active Super Admin first (fixed order), then the target, so the last-admin check is race free.
	adminRows, err := tx.Query(`SELECT u.id::text FROM users u JOIN roles r ON r.id = u.role_id
		WHERE r.name = 'Super Admin' AND u.is_active ORDER BY u.id FOR UPDATE OF u`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memeriksa administrator")
		return
	}
	activeAdmins := 0
	for adminRows.Next() {
		activeAdmins++
	}
	adminRows.Close()

	var curRoleID, curRole string
	var curActive bool
	err = tx.QueryRow(`SELECT u.role_id::text, r.name, u.is_active FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.id = $1 AND u.company_id = $2 FOR UPDATE OF u`, targetID, claims.CompanyID).Scan(&curRoleID, &curRole, &curActive)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Pengguna tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pengguna tidak valid")
		return
	}

	_, curPerms, err := s.rolePermissions(tx, curRoleID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca peran")
		return
	}
	if len(rbac.MissingFrom(actor.Perms, mapKeys(curPerms))) > 0 {
		writeError(w, http.StatusForbidden, "Akun ini memiliki wewenang lebih besar dari Anda")
		return
	}

	newRoleID, newRole, newActive := curRoleID, curRole, curActive
	if req.RoleID != nil {
		name, perms, err := s.rolePermissions(tx, *req.RoleID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Peran tidak ditemukan")
			return
		}
		if len(rbac.MissingFrom(actor.Perms, mapKeys(perms))) > 0 {
			writeError(w, http.StatusForbidden, "Anda tidak dapat memberikan peran yang wewenangnya melebihi milik Anda")
			return
		}
		newRoleID, newRole = *req.RoleID, name
	}
	if req.IsActive != nil {
		newActive = *req.IsActive
	}

	losesAdmin := curRole == "Super Admin" && curActive && (newRole != "Super Admin" || !newActive)
	if losesAdmin && activeAdmins <= 1 {
		writeError(w, http.StatusConflict, "Super Admin terakhir tidak dapat diubah atau dinonaktifkan")
		return
	}

	if _, err := tx.Exec(`UPDATE users SET role_id = $1, is_active = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $3`,
		newRoleID, newActive, targetID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_USER_ACCESS", "User", targetID, map[string]interface{}{
		"role_from": curRole, "role_to": newRole, "active_from": curActive, "active_to": newActive,
	}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Akses pengguna diperbarui"})
}

func mapKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			keys = append(keys, k)
		}
	}
	return keys
}
