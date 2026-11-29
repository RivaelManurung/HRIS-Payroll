package http

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/customfield"
	"sistem-payroll/backend/internal/domain/identity"
	"sistem-payroll/backend/internal/domain/people"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

// Plain text columns of employee_profiles; nik and kk_number are handled separately because they are encrypted.
var profileTextColumns = []string{
	"nickname", "gender", "birth_place", "birth_date", "religion", "marital_status", "nationality",
	"personal_email", "phone", "address", "city", "province", "postal_code", "domicile_address",
	"emergency_name", "emergency_relation", "emergency_phone", "education_level", "education_institution", "education_major",
}

type fieldDef struct {
	ID string `json:"id"`
	customfield.Definition
	Section  string `json:"section"`
	Position int    `json:"position"`
	Active   bool   `json:"is_active"`
}

func (s *Server) loadFieldDefs(companyID, entity string, onlyActive bool) []fieldDef {
	query := `SELECT id::text, key, label, field_type, options, is_required, is_sensitive, section, position, is_active
		FROM custom_field_defs WHERE company_id = $1 AND entity = $2`
	if onlyActive {
		query += ` AND is_active`
	}
	rows, err := s.DB.Query(query+` ORDER BY section, position, label`, companyID, entity)
	out := []fieldDef{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d fieldDef
		var opts []byte
		var typ string
		if rows.Scan(&d.ID, &d.Key, &d.Label, &typ, &opts, &d.Required, &d.Sensitive, &d.Section, &d.Position, &d.Active) == nil {
			d.Type = customfield.Type(typ)
			_ = json.Unmarshal(opts, &d.Options)
			if d.Options == nil {
				d.Options = []string{}
			}
			out = append(out, d)
		}
	}
	return out
}

func (s *Server) HandleListCustomFields(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	pr := principalFrom(r.Context())
	entity := r.URL.Query().Get("entity")
	if entity == "" {
		entity = "employee"
	}
	e, known := customEntities[entity]
	if !known {
		writeError(w, http.StatusBadRequest, "Halaman tidak dikenal")
		return
	}
	if !pr.Has(e.View) && !pr.Has(rbac.FieldsManage) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak melihat field ini")
		return
	}
	all := r.URL.Query().Get("all") == "1" && pr.Has(rbac.FieldsManage)
	writeJSON(w, http.StatusOK, s.loadFieldDefs(claims.CompanyID, entity, !all))
}

type fieldInput struct {
	Entity    string   `json:"entity"`
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Type      string   `json:"field_type"`
	Options   []string `json:"options"`
	Required  bool     `json:"is_required"`
	Sensitive bool     `json:"is_sensitive"`
	Section   string   `json:"section"`
	Position  int      `json:"position"`
	Active    *bool    `json:"is_active"`
}

func (s *Server) saveCustomField(w http.ResponseWriter, r *http.Request, id string) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var in fieldInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	in.Section = strings.TrimSpace(in.Section)
	if in.Section == "" {
		in.Section = "Data tambahan"
	}
	if len(in.Section) > 60 {
		writeError(w, http.StatusBadRequest, "Nama bagian maksimal 60 karakter")
		return
	}
	for i := range in.Options {
		in.Options[i] = strings.TrimSpace(in.Options[i])
	}
	opts, _ := json.Marshal(in.Options)
	active := true
	if in.Active != nil {
		active = *in.Active
	}

	if in.Entity == "" {
		in.Entity = "employee"
	}
	if _, known := customEntities[in.Entity]; !known && id == "" {
		writeError(w, http.StatusBadRequest, "Halaman tidak dikenal")
		return
	}
	if id == "" {
		def := customfield.Definition{Key: in.Key, Label: in.Label, Type: customfield.Type(in.Type), Options: in.Options}
		if err := customfield.ValidateDefinition(def); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		err := s.DB.QueryRow(`INSERT INTO custom_field_defs (id, company_id, entity, key, label, field_type, options, is_required, is_sensitive, section, position, is_active)
			VALUES (uuid_generate_v4(), $1, $11, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, $10) RETURNING id::text`,
			claims.CompanyID, in.Key, strings.TrimSpace(in.Label), in.Type, string(opts), in.Required, in.Sensitive, in.Section, in.Position, active, in.Entity).Scan(&id)
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "Kunci field sudah dipakai")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan field")
			return
		}
		RecordAuditLog(s.DB, claims.UserID, "CREATE_CUSTOM_FIELD", "CustomField", id, map[string]interface{}{"key": in.Key}, r.RemoteAddr)
		writeJSON(w, http.StatusCreated, map[string]string{"message": "Field ditambahkan", "id": id})
		return
	}

	var typ, key string
	if err := s.DB.QueryRow(`SELECT field_type, key FROM custom_field_defs WHERE id = $1::uuid AND company_id = $2`, id, claims.CompanyID).Scan(&typ, &key); err != nil {
		writeError(w, http.StatusNotFound, "Field tidak ditemukan")
		return
	}
	def := customfield.Definition{Key: key, Label: in.Label, Type: customfield.Type(typ), Options: in.Options}
	if err := customfield.ValidateDefinition(def); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.Exec(`UPDATE custom_field_defs SET label = $1, options = $2::jsonb, is_required = $3, is_sensitive = $4, section = $5, position = $6, is_active = $7
		WHERE id = $8::uuid AND company_id = $9`, strings.TrimSpace(in.Label), string(opts), in.Required, in.Sensitive, in.Section, in.Position, active, id, claims.CompanyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan field")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_CUSTOM_FIELD", "CustomField", id, map[string]interface{}{"key": key}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Field diperbarui. Kunci dan jenis tidak dapat diubah."})
}

func (s *Server) HandleCreateCustomField(w http.ResponseWriter, r *http.Request) {
	s.saveCustomField(w, r, "")
}
func (s *Server) HandleUpdateCustomField(w http.ResponseWriter, r *http.Request) {
	s.saveCustomField(w, r, chi.URLParam(r, "id"))
}

func str2(v interface{}) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func (s *Server) loadProfile(companyID, ext string) (map[string]interface{}, map[string]interface{}, string, string) {
	cols := strings.Join(profileTextColumns, ", ")
	row := s.DB.QueryRow(`SELECT `+cols+`, COALESCE(nik_enc, ''), COALESCE(kk_enc, ''), custom FROM employee_profiles
		WHERE company_id = $1 AND employee_external_id = $2`, companyID, ext)
	dest := make([]interface{}, len(profileTextColumns))
	holders := make([]sql.NullString, len(profileTextColumns))
	for i := range dest {
		dest[i] = &holders[i]
	}
	var nikEnc, kkEnc string
	var custom []byte
	profile := map[string]interface{}{}
	values := map[string]interface{}{}
	if err := row.Scan(append(dest, &nikEnc, &kkEnc, &custom)...); err != nil {
		return profile, values, "", ""
	}
	for i, c := range profileTextColumns {
		if holders[i].Valid {
			v := holders[i].String
			if c == "birth_date" && len(v) >= 10 {
				v = v[:10]
			}
			profile[c] = v
		}
	}
	_ = json.Unmarshal(custom, &values)
	return profile, values, security.Reveal(nikEnc), security.Reveal(kkEnc)
}

func (s *Server) HandleGetProfile(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	ext := chi.URLParam(r, "ext")
	var exists bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL)`, claims.CompanyID, ext), &exists); err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
		return
	}
	sensitive := principalFrom(r.Context()).Has(rbac.EmployeesSensitive)
	profile, values, nik, kk := s.loadProfile(claims.CompanyID, ext)
	defs := s.loadFieldDefs(claims.CompanyID, "employee", true)

	show := func(v string) string {
		if sensitive {
			return v
		}
		return people.MaskTail(v, 4)
	}
	profile["nik"], profile["kk_number"] = show(nik), show(kk)
	for _, d := range defs {
		if d.Sensitive && !sensitive {
			if v, ok := values[d.Key]; ok && v != nil {
				values[d.Key] = people.MaskTail(strings.TrimSpace(strings.Trim(toText(v), `"`)), 2)
			}
		}
	}
	if sensitive && (nik != "" || kk != "") {
		RecordAuditLog(s.DB, claims.UserID, "VIEW_EMPLOYEE_SENSITIVE", "Employee", ext, map[string]interface{}{"fields": "profile"}, r.RemoteAddr)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"profile": profile, "custom": values, "defs": defs, "sensitive_visible": sensitive})
}

func toText(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// HandleUpdateProfile validates every provided field, then upserts the profile in one statement.
func (s *Server) HandleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	ext := chi.URLParam(r, "ext")
	pr := principalFrom(r.Context())
	var in struct {
		Profile map[string]interface{} `json:"profile"`
		Custom  map[string]interface{} `json:"custom"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	var exists bool
	if err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_snapshots WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL)`, claims.CompanyID, ext), &exists); err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
		return
	}

	existing, existingCustom, nik, kk := s.loadProfile(claims.CompanyID, ext)
	merged := map[string]string{}
	for _, c := range profileTextColumns {
		if v, ok := existing[c].(string); ok {
			merged[c] = v
		}
	}
	allowed := map[string]bool{"nik": true, "kk_number": true}
	for _, c := range profileTextColumns {
		allowed[c] = true
	}
	for k, raw := range in.Profile {
		if !allowed[k] {
			writeError(w, http.StatusBadRequest, "Field tidak dikenal: "+k)
			return
		}
		v := str2(raw)
		if len(v) > 500 {
			writeError(w, http.StatusBadRequest, "Isi field terlalu panjang: "+k)
			return
		}
		switch k {
		case "nik":
			nik = v
		case "kk_number":
			kk = v
		default:
			merged[k] = v
		}
	}
	if _, touched := in.Profile["nik"]; (touched || in.Profile["kk_number"] != nil) && !pr.Has(rbac.EmployeesSensitive) {
		writeError(w, http.StatusForbidden, "Anda tidak berwenang mengubah NIK atau nomor KK")
		return
	}

	if msg := validateProfile(merged, nik, kk); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if merged["phone"] != "" {
		merged["phone"], _ = identity.NormalizePhone(merged["phone"])
	}
	if merged["emergency_phone"] != "" {
		merged["emergency_phone"], _ = identity.NormalizePhone(merged["emergency_phone"])
	}

	defs := s.loadFieldDefs(claims.CompanyID, "employee", true)
	known := map[string]fieldDef{}
	for _, d := range defs {
		known[d.Key] = d
	}
	for k := range in.Custom {
		d, ok := known[k]
		if !ok {
			writeError(w, http.StatusBadRequest, "Field kustom tidak dikenal: "+k)
			return
		}
		if d.Sensitive && !pr.Has(rbac.EmployeesSensitive) {
			writeError(w, http.StatusForbidden, "Anda tidak berwenang mengubah field sensitif: "+d.Label)
			return
		}
	}
	custom := map[string]interface{}{}
	for _, d := range defs {
		raw, provided := in.Custom[d.Key]
		if !provided {
			raw = existingCustom[d.Key]
		}
		v, err := customfield.ValidateValue(d.Definition, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if v != nil {
			custom[d.Key] = v
		}
	}
	// Values of fields that are now inactive stay stored untouched.
	for k, v := range existingCustom {
		if _, active := known[k]; !active {
			custom[k] = v
		}
	}

	nikEnc, _ := security.Encrypt(nik)
	kkEnc, _ := security.Encrypt(kk)
	var nikHash interface{}
	if nik != "" {
		nikHash = security.Hash(nik)
	}
	customJSON, _ := json.Marshal(custom)
	nul := func(k string) interface{} {
		if merged[k] == "" {
			return nil
		}
		return merged[k]
	}
	_, err := s.DB.Exec(`
		INSERT INTO employee_profiles (company_id, employee_external_id, nickname, gender, birth_place, birth_date, religion, marital_status, nationality,
			nik_enc, nik_hash, kk_enc, personal_email, phone, address, city, province, postal_code, domicile_address,
			emergency_name, emergency_relation, emergency_phone, education_level, education_institution, education_major, custom, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6::date,$7,$8,$9,NULLIF($10,''),$11,NULLIF($12,''),$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26::jsonb,$27,CURRENT_TIMESTAMP)
		ON CONFLICT (company_id, employee_external_id) DO UPDATE SET
			nickname = EXCLUDED.nickname, gender = EXCLUDED.gender, birth_place = EXCLUDED.birth_place, birth_date = EXCLUDED.birth_date,
			religion = EXCLUDED.religion, marital_status = EXCLUDED.marital_status, nationality = EXCLUDED.nationality,
			nik_enc = EXCLUDED.nik_enc, nik_hash = EXCLUDED.nik_hash, kk_enc = EXCLUDED.kk_enc, personal_email = EXCLUDED.personal_email,
			phone = EXCLUDED.phone, address = EXCLUDED.address, city = EXCLUDED.city, province = EXCLUDED.province, postal_code = EXCLUDED.postal_code,
			domicile_address = EXCLUDED.domicile_address, emergency_name = EXCLUDED.emergency_name, emergency_relation = EXCLUDED.emergency_relation,
			emergency_phone = EXCLUDED.emergency_phone, education_level = EXCLUDED.education_level, education_institution = EXCLUDED.education_institution,
			education_major = EXCLUDED.education_major, custom = EXCLUDED.custom, updated_by = EXCLUDED.updated_by, updated_at = CURRENT_TIMESTAMP`,
		claims.CompanyID, ext, nul("nickname"), nul("gender"), nul("birth_place"), nul("birth_date"), nul("religion"), nul("marital_status"), nul("nationality"),
		nikEnc, nikHash, kkEnc, nul("personal_email"), nul("phone"), nul("address"), nul("city"), nul("province"), nul("postal_code"), nul("domicile_address"),
		nul("emergency_name"), nul("emergency_relation"), nul("emergency_phone"), nul("education_level"), nul("education_institution"), nul("education_major"),
		string(customJSON), claims.UserID)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "NIK sudah terdaftar pada karyawan lain")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan profil")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_EMPLOYEE_PROFILE", "Employee", ext, map[string]interface{}{"fields": len(in.Profile) + len(in.Custom)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Profil karyawan disimpan"})
}

func validateProfile(p map[string]string, nik, kk string) string {
	if v := p["gender"]; v != "" && !identity.ValidGender(v) {
		return "Jenis kelamin tidak valid"
	}
	if v := p["religion"]; v != "" && !identity.ValidReligion(v) {
		return "Agama tidak valid"
	}
	if v := p["marital_status"]; v != "" && !identity.ValidMarital(v) {
		return "Status pernikahan tidak valid"
	}
	if v := p["education_level"]; v != "" && !identity.ValidEducation(v) {
		return "Jenjang pendidikan tidak valid"
	}
	if v := p["postal_code"]; v != "" && !identity.ValidPostalCode(v) {
		return "Kode pos harus 5 digit"
	}
	if v := p["personal_email"]; v != "" && !emailPattern.MatchString(v) {
		return "Format email pribadi tidak valid"
	}
	for _, k := range []string{"phone", "emergency_phone"} {
		if v := p[k]; v != "" {
			if _, err := identity.NormalizePhone(v); err != nil {
				return err.Error()
			}
		}
	}
	if v := p["birth_date"]; v != "" {
		d, err := time.Parse(dateLayout, v)
		if err != nil {
			return "Tanggal lahir tidak valid"
		}
		if err := identity.ValidateBirthDate(d, today()); err != nil {
			return err.Error()
		}
	}
	if nik != "" {
		if err := identity.ValidateNIK(nik); err != nil {
			return err.Error()
		}
	}
	if kk != "" {
		if err := identity.ValidateNIK(kk); err != nil {
			return "Nomor KK harus 16 digit angka"
		}
	}
	return ""
}
