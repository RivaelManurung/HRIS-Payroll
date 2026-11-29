package http

import (
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/rbac"
)

// HandleCreateRole makes a new role, optionally with permissions. The caller can only grant what they hold themselves.
func (s *Server) HandleCreateRole(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	actor := principalFrom(r.Context())
	var in struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
		CopyFrom    string   `json:"copy_from"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.CopyFrom != "" {
		if !isUUID(in.CopyFrom) {
			writeError(w, http.StatusBadRequest, "Peran sumber salinan tidak valid")
			return
		}
		// Copying never hands out more than the actor holds: permissions they lack are left out.
		rows, err := s.DB.Query(`SELECT permission FROM role_permissions WHERE role_id = $1::uuid`, in.CopyFrom)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Peran sumber tidak valid")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && actor.Perms[p] {
				in.Permissions = append(in.Permissions, p)
			}
		}
	}
	if err := rbac.ValidateRoleName(in.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	if len(in.Description) > 300 {
		writeError(w, http.StatusBadRequest, "Deskripsi maksimal 300 karakter")
		return
	}
	for _, p := range in.Permissions {
		if !rbac.IsValid(p) {
			writeError(w, http.StatusBadRequest, "Permission tidak dikenal: "+p)
			return
		}
	}
	if missing := rbac.MissingFrom(actor.Perms, in.Permissions); len(missing) > 0 {
		sort.Strings(missing)
		writeError(w, http.StatusForbidden, "Anda tidak dapat memberikan permission yang tidak Anda miliki: "+missing[0])
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRow(`INSERT INTO roles (id, name, description, is_system) VALUES (uuid_generate_v4(), $1, NULLIF($2, ''), FALSE) RETURNING id::text`, in.Name, in.Description).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "Nama peran sudah dipakai")
			return
		}
		writeError(w, http.StatusInternalServerError, "Gagal membuat peran")
		return
	}
	for _, p := range in.Permissions {
		if _, err := tx.Exec(`INSERT INTO role_permissions (role_id, permission) VALUES ($1::uuid, $2) ON CONFLICT DO NOTHING`, id, p); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan hak akses")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat peran")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_ROLE", "Role", id, map[string]interface{}{"name": in.Name, "permissions": len(in.Permissions)}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Peran dibuat", "id": id})
}

// HandleUpdateRole renames a role or changes its description; system roles and the caller's own role are untouched.
func (s *Server) HandleUpdateRole(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := rbac.ValidateRoleName(in.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var system bool
	if err := s.DB.QueryRow(`SELECT is_system FROM roles WHERE id = $1::uuid`, id).Scan(&system); err != nil {
		writeError(w, http.StatusNotFound, "Peran tidak ditemukan")
		return
	}
	if system {
		writeError(w, http.StatusForbidden, "Peran sistem tidak dapat diubah")
		return
	}
	if id == principalFrom(r.Context()).RoleID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat mengubah peran Anda sendiri")
		return
	}
	if _, err := s.DB.Exec(`UPDATE roles SET name = $1, description = NULLIF($2, '') WHERE id = $3::uuid`, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), id); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "Nama peran sudah dipakai")
			return
		}
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan peran")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPDATE_ROLE", "Role", id, map[string]interface{}{"name": strings.TrimSpace(in.Name)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Peran diperbarui"})
}

// HandleDeleteRole removes a custom role that nobody uses.
func (s *Server) HandleDeleteRole(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	var system bool
	var name string
	var users int
	if err := s.DB.QueryRow(`SELECT is_system, name, (SELECT COUNT(*) FROM users WHERE role_id = $1::uuid) FROM roles WHERE id = $1::uuid`, id).Scan(&system, &name, &users); err != nil {
		writeError(w, http.StatusNotFound, "Peran tidak ditemukan")
		return
	}
	if system {
		writeError(w, http.StatusForbidden, "Peran sistem tidak dapat dihapus")
		return
	}
	if id == principalFrom(r.Context()).RoleID {
		writeError(w, http.StatusForbidden, "Anda tidak dapat menghapus peran Anda sendiri")
		return
	}
	if users > 0 {
		writeError(w, http.StatusConflict, "Peran masih dipakai pengguna. Pindahkan pengguna ke peran lain lebih dulu.")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM role_permissions WHERE role_id = $1::uuid`, id); err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := tx.Exec(`DELETE FROM roles WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusConflict, "Peran masih dirujuk data lain dan tidak dapat dihapus")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghapus peran")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "DELETE_ROLE", "Role", id, map[string]interface{}{"name": name}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Peran dihapus"})
}

// HandleDisabledMenus tells every signed-in user which sidebar entries the company switched off.
func (s *Server) HandleDisabledMenus(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`SELECT menu_key FROM disabled_menus WHERE company_id = $1 ORDER BY menu_key`, claimsOf(r).CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pengaturan menu")
		return
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			out = append(out, k)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"disabled": out})
}

// HandleSetDisabledMenus replaces the list of switched-off entries. Hiding a menu is not a security control; permissions still guard every route.
func (s *Server) HandleSetDisabledMenus(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Disabled []string `json:"disabled"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	seen := map[string]bool{}
	for _, k := range in.Disabled {
		if !rbac.ValidMenuKey(k) {
			writeError(w, http.StatusBadRequest, "Kunci menu tidak valid: "+k)
			return
		}
		if rbac.IsProtectedMenu(k) {
			writeError(w, http.StatusBadRequest, "Menu "+k+" tidak dapat dinonaktifkan")
			return
		}
		seen[k] = true
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM disabled_menus WHERE company_id = $1`, c.CompanyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan menu")
		return
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		if _, err := tx.Exec(`INSERT INTO disabled_menus (company_id, menu_key, disabled_by) SELECT $1, k, $3::uuid FROM unnest($2::text[]) AS k`, c.CompanyID, pq.Array(keys), c.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan menu")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan menu")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SET_DISABLED_MENUS", "Company", c.CompanyID, map[string]interface{}{"disabled": keys}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Pengaturan menu disimpan"})
}
