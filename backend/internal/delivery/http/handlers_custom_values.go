package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/customfield"
	"sistem-payroll/backend/internal/domain/rbac"
)

// customEntity describes a page that tenants may extend with their own fields.
type customEntity struct {
	Label  string
	View   string
	Manage string
	Table  string // table holding the records; empty for employees, whose values live in employee_profiles
}

var customEntities = map[string]customEntity{
	"employee":    {"Karyawan", rbac.EmployeesView, rbac.EmployeesManage, ""},
	"candidate":   {"Kandidat", rbac.RecruitmentView, rbac.RecruitmentManage, "candidates"},
	"requisition": {"Requisition", rbac.RecruitmentView, rbac.RecruitmentManage, "requisitions"},
	"posting":     {"Lowongan", rbac.RecruitmentView, rbac.RecruitmentManage, "job_postings"},
	"contract":    {"Kontrak", rbac.ContractsView, rbac.ContractsManage, "employment_contracts"},
	"loan":        {"Pinjaman", rbac.LoansView, rbac.LoansManage, "loans"},
	"discipline":  {"Hubungan Industrial", rbac.IRView, rbac.IRManage, "disciplinary_cases"},
	"offboarding": {"Offboarding", rbac.OffboardingView, rbac.OffboardingManage, "offboardings"},
}

// HandleCustomEntities lists the pages that support custom fields, for the settings screen.
func (s *Server) HandleCustomEntities(w http.ResponseWriter, r *http.Request) {
	order := []string{"employee", "candidate", "requisition", "posting", "contract", "loan", "discipline", "offboarding"}
	out := make([]map[string]string, 0, len(order))
	for _, k := range order {
		out = append(out, map[string]string{"key": k, "label": customEntities[k].Label})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) loadCustomValues(companyID, entity, recordID string) map[string]interface{} {
	out := map[string]interface{}{}
	var raw []byte
	if err := s.DB.QueryRow(`SELECT values FROM custom_field_values WHERE company_id = $1 AND entity = $2 AND record_id = $3::uuid`, companyID, entity, recordID).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (s *Server) recordExists(companyID string, e customEntity, recordID string) (bool, error) {
	var ok bool
	// e.Table comes from the constant registry above, never from the request.
	err := scanOptional(s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+e.Table+` WHERE id = $1::uuid AND company_id = $2)`, recordID, companyID), &ok)
	return ok, err
}

func (s *Server) HandleGetCustomValues(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	pr := principalFrom(r.Context())
	e, ok := customEntities[chi.URLParam(r, "entity")]
	if !ok || e.Table == "" {
		writeError(w, http.StatusNotFound, "Halaman tidak mendukung field tambahan")
		return
	}
	if !pr.Has(e.View) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak melihat data ini")
		return
	}
	id := chi.URLParam(r, "id")
	exists, err := s.recordExists(claims.CompanyID, e, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Data tidak ditemukan")
		return
	}
	values := s.loadCustomValues(claims.CompanyID, chi.URLParam(r, "entity"), id)
	canSeeSensitive := pr.Has(e.Manage)
	for _, d := range s.loadFieldDefs(claims.CompanyID, chi.URLParam(r, "entity"), false) {
		if d.Sensitive && !canSeeSensitive {
			delete(values, d.Key)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"values": values})
}

func (s *Server) HandlePutCustomValues(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	entityKey := chi.URLParam(r, "entity")
	e, ok := customEntities[entityKey]
	if !ok || e.Table == "" {
		writeError(w, http.StatusNotFound, "Halaman tidak mendukung field tambahan")
		return
	}
	if !principalFrom(r.Context()).Has(e.Manage) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak mengubah data ini")
		return
	}
	id := chi.URLParam(r, "id")
	exists, err := s.recordExists(claims.CompanyID, e, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "Data tidak ditemukan")
		return
	}
	var in struct {
		Values map[string]interface{} `json:"values"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	existing := s.loadCustomValues(claims.CompanyID, entityKey, id)
	defs := s.loadFieldDefs(claims.CompanyID, entityKey, true)
	known := map[string]bool{}
	merged := map[string]interface{}{}
	for _, d := range defs {
		known[d.Key] = true
		raw, provided := in.Values[d.Key]
		if !provided {
			raw = existing[d.Key]
		}
		v, err := customfield.ValidateValue(d.Definition, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if v != nil {
			merged[d.Key] = v
		}
	}
	// Values of fields that are now inactive stay stored untouched.
	for k, v := range existing {
		if !known[k] {
			merged[k] = v
		}
	}
	blob, _ := json.Marshal(merged)
	if _, err := s.DB.Exec(`INSERT INTO custom_field_values (company_id, entity, record_id, values, updated_by) VALUES ($1, $2, $3::uuid, $4::jsonb, $5)
		ON CONFLICT (company_id, entity, record_id) DO UPDATE SET values = EXCLUDED.values, updated_by = EXCLUDED.updated_by, updated_at = CURRENT_TIMESTAMP`,
		claims.CompanyID, entityKey, id, string(blob), claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan field tambahan")
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "UPDATE_CUSTOM_VALUES", entityKey, id, nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Field tambahan disimpan"})
}
