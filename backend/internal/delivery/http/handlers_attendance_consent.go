package http

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

type consentView struct {
	Required   bool       `json:"required"`
	Notice     string     `json:"notice"`
	Version    string     `json:"version"`
	Accepted   bool       `json:"accepted"`
	AcceptedAt *time.Time `json:"accepted_at"`
}

func (s *Server) consentViewFor(companyID, ext string) (consentView, error) {
	cfg, _, err := s.loadEvidencePolicy(companyID, ext)
	if err != nil {
		return consentView{}, err
	}
	v := consentView{Required: cfg.active(), Notice: cfg.notice, Version: cfg.noticeVersion()}
	var at time.Time
	err = s.DB.QueryRow(`SELECT accepted_at FROM employee_consents WHERE company_id = $1 AND employee_external_id = $2 AND kind = $3 AND notice_version = $4`,
		companyID, ext, consentKind, v.Version).Scan(&at)
	switch {
	case err == nil:
		v.Accepted, v.AcceptedAt = true, &at
	case !errors.Is(err, sql.ErrNoRows):
		return v, err
	}
	return v, nil
}

func (s *Server) HandlePortalGetConsent(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	v, err := s.consentViewFor(claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// HandlePortalAcceptConsent records agreement to the notice version the employee actually saw; if the text changed
// since, the request is refused so the employee reads the new one.
func (s *Server) HandlePortalAcceptConsent(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	var in struct {
		NoticeVersion string `json:"notice_version"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	current, err := s.consentViewFor(claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if in.NoticeVersion != current.Version {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Teks pemberitahuan telah berubah. Muat ulang halaman lalu baca versi terbaru.", "code": "NOTICE_CHANGED"})
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO employee_consents (company_id, employee_external_id, kind, notice_version, accepted_at, ip) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (company_id, employee_external_id, kind, notice_version) DO NOTHING`,
		claims.CompanyID, claims.EmployeeExternalID, consentKind, current.Version, s.now(), r.RemoteAddr)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if err := RecordAuditLogTx(tx, claims.UserID, "CONSENT_ACCEPTED", "Employee", claims.EmployeeExternalID,
			map[string]interface{}{"kind": consentKind, "notice_version": current.Version}, r.RemoteAddr); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Persetujuan tercatat", "version": current.Version})
}

// evidencePolicyView tells the clock screen what to collect: policies, the locations this employee may use, and consent state.
func (s *Server) evidencePolicyView(companyID, ext string) (map[string]interface{}, error) {
	cfg, locs, err := s.loadEvidencePolicy(companyID, ext)
	if err != nil {
		return nil, err
	}
	consent, err := s.consentViewFor(companyID, ext)
	if err != nil {
		return nil, err
	}
	places := []map[string]interface{}{}
	for _, l := range locs {
		places = append(places, map[string]interface{}{"id": l.ID, "name": l.Name, "latitude": l.Lat, "longitude": l.Lng, "radius_m": l.RadiusM})
	}
	return map[string]interface{}{
		"active":             cfg.active(),
		"geofence_policy":    string(cfg.geo),
		"max_gps_accuracy_m": cfg.maxAccuracy,
		"selfie_policy":      cfg.selfie,
		"device_policy":      string(cfg.device),
		"locations":          places,
		"consent":            consent,
	}, nil
}
