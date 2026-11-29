package http

import (
	"net/http"
	"strings"

	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/domain/company"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type companyBody struct {
	ID        string `json:"id,omitempty"`
	Code      string `json:"code,omitempty"`
	Name      string `json:"name"`
	LegalName string `json:"legal_name"`
	Address   string `json:"address"`
	City      string `json:"city"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	NPWP      string `json:"npwp"`
	Website   string `json:"website"`
	// Timezone is an IANA zone name; an empty value on update keeps the stored one.
	Timezone string `json:"timezone"`
}

func (s *Server) loadCompany(id string) (companyBody, error) {
	var b companyBody
	b.ID = id
	err := s.DB.QueryRow(`SELECT code, name, COALESCE(legal_name, ''), COALESCE(address, ''), COALESCE(city, ''), COALESCE(phone, ''), COALESCE(email, ''), COALESCE(npwp, ''), COALESCE(website, ''), timezone
		FROM companies WHERE id = $1`, id).Scan(&b.Code, &b.Name, &b.LegalName, &b.Address, &b.City, &b.Phone, &b.Email, &b.NPWP, &b.Website, &b.Timezone)
	return b, err
}

// companyLine is the contact line printed under the company name on documents without a letterhead image.
func (b companyBody) line() string {
	parts := []string{}
	for _, p := range []string{b.Address, b.City, b.Phone, b.Email} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "  |  ")
}

// HandleCompanyName serves the display name to every signed-in user, for the sidebar.
func (s *Server) HandleCompanyName(w http.ResponseWriter, r *http.Request) {
	b, err := s.loadCompany(claimsOf(r).CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": b.Name, "id": b.ID, "code": b.Code})
}

func (s *Server) HandleGetCompany(w http.ResponseWriter, r *http.Request) {
	b, err := s.loadCompany(claimsOf(r).CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) HandleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in companyBody
	if !decodeBody(w, r, &in) {
		return
	}
	p := company.Profile{Name: in.Name, LegalName: in.LegalName, Address: in.Address, City: in.City, Phone: in.Phone, Email: in.Email, NPWP: in.NPWP, Website: in.Website}
	if err := p.Normalise(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	zone := strings.TrimSpace(in.Timezone)
	if zone != "" {
		if _, err := attendance.LoadZone(zone); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if _, err := s.DB.Exec(`UPDATE companies SET timezone = COALESCE(NULLIF($10, ''), timezone), name = $1, legal_name = NULLIF($2, ''), address = NULLIF($3, ''), city = NULLIF($4, ''), phone = NULLIF($5, ''), email = NULLIF($6, ''),
		npwp = NULLIF($7, ''), website = NULLIF($8, ''), updated_at = CURRENT_TIMESTAMP WHERE id = $9`,
		p.Name, p.LegalName, p.Address, p.City, p.Phone, p.Email, p.NPWP, p.Website, c.CompanyID, zone); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan profil perusahaan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPDATE_COMPANY_PROFILE", "Company", c.CompanyID, map[string]interface{}{"name": p.Name, "timezone": zone}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Profil perusahaan disimpan"})
}

// HandleListCompanies returns all available companies for organization switching
func (s *Server) HandleListCompanies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT c.id, c.code, c.name, COALESCE(c.legal_name, c.name), COALESCE(c.city, '')
		FROM companies c
		WHERE $2 OR c.id = $3::uuid OR EXISTS (SELECT 1 FROM user_companies uc WHERE uc.user_id = $1::uuid AND uc.company_id = c.id)
		ORDER BY c.name ASC`, claimsOf(r).UserID, principalFrom(r.Context()).Role == "Super Admin", claimsOf(r).CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat daftar perusahaan")
		return
	}
	defer rows.Close()

	var comps []map[string]interface{}
	for rows.Next() {
		var id, code, name, legalName, city string
		if err := rows.Scan(&id, &code, &name, &legalName, &city); err == nil {
			comps = append(comps, map[string]interface{}{
				"id":         id,
				"code":       code,
				"name":       name,
				"legal_name": legalName,
				"city":       city,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"companies": comps})
}

// HandleCreateCompany allows Super Admin to create a new company/subsidiary
func (s *Server) HandleCreateCompany(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in companyBody
	if !decodeBody(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "Kode dan Nama perusahaan wajib diisi")
		return
	}

	var newID string
	err := s.DB.QueryRow(`
		INSERT INTO companies (code, name, legal_name, address, city, phone, email, npwp, website)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''))
		RETURNING id`,
		strings.ToUpper(strings.TrimSpace(in.Code)), strings.TrimSpace(in.Name), in.LegalName, in.Address, in.City, in.Phone, in.Email, in.NPWP, in.Website).Scan(&newID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Gagal membuat perusahaan: kode mungkin sudah terpakai")
		return
	}

	RecordAuditLog(s.DB, c.UserID, "CREATE_COMPANY", "Company", newID, map[string]interface{}{"code": in.Code, "name": in.Name}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":      newID,
		"message": "Perusahaan baru berhasil dibuat",
	})
}

// HandleSwitchCompany issues a new JWT token scoped to the selected company
func (s *Server) HandleSwitchCompany(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		CompanyID string `json:"company_id"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.CompanyID == "" {
		writeError(w, http.StatusBadRequest, "company_id wajib diisi")
		return
	}

	if !isUUID(in.CompanyID) {
		writeError(w, http.StatusNotFound, "Perusahaan tujuan tidak ditemukan")
		return
	}
	member, err := s.companyMember(c.UserID, in.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !member {
		RecordAuditLog(s.DB, c.UserID, "SWITCH_COMPANY_DENIED", "Company", in.CompanyID, nil, r.RemoteAddr)
		writeError(w, http.StatusForbidden, "Anda tidak terdaftar pada perusahaan tujuan")
		return
	}
	var compName, compCode string
	err = s.DB.QueryRow(`SELECT code, name FROM companies WHERE id = $1`, in.CompanyID).Scan(&compCode, &compName)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tujuan tidak ditemukan")
		return
	}

	// Generate new token for the user under the switched company
	token, err := auth.GenerateToken(c.UserID, in.CompanyID, c.EmployeeExternalID, c.Email, c.Role, c.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat sesi baru")
		return
	}

	RecordAuditLog(s.DB, c.UserID, "SWITCH_COMPANY", "Company", in.CompanyID, map[string]interface{}{"target_code": compCode}, r.RemoteAddr)

	setSessionCookie(w, token)
	resp := map[string]interface{}{
		"company_id":   in.CompanyID,
		"company_name": compName,
		"company_code": compCode,
	}
	if wantsTokenInBody(r) {
		resp["token"] = token
	}
	writeJSON(w, http.StatusOK, resp)
}
