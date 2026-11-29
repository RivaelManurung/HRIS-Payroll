package http

import (
	"encoding/json"
	"net/http"

	"sistem-payroll/backend/internal/domain/bpjs"
	"sistem-payroll/backend/internal/domain/overtime"
	"sistem-payroll/backend/internal/domain/settings"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func (s *Server) loadSettings(companyID string) map[string]interface{} {
	cfg, _ := loadSettingsOn(s.DB, companyID)
	return cfg
}

// loadSettingsOn reads on the caller's connection or transaction. On error it still returns the defaults, so callers
// that cannot act on the failure keep working; money paths must check the error.
func loadSettingsOn(q execer, companyID string) (map[string]interface{}, error) {
	stored, err := storedSettingsOn(q, companyID)
	return settings.Resolve(stored), err
}

func storedSettingsOn(q execer, companyID string) (map[string]interface{}, error) {
	stored := map[string]interface{}{}
	rows, err := q.Query(`SELECT key, value FROM company_settings WHERE company_id = $1`, companyID)
	if err != nil {
		return stored, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return stored, err
		}
		var v interface{}
		if json.Unmarshal(raw, &v) == nil {
			stored[key] = v
		}
	}
	return stored, rows.Err()
}

func (s *Server) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	stored, _ := storedSettingsOn(s.DB, claims.CompanyID)
	warnings := settings.Warnings(stored)
	if warnings == nil {
		warnings = []settings.Warning{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"definitions": settings.Definitions,
		"values":      settings.Resolve(stored),
		"warnings":    warnings,
	})
}

func (s *Server) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	var req struct {
		Values map[string]interface{} `json:"values"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Values) == 0 {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	clean := make(map[string]interface{}, len(req.Values))
	for key, raw := range req.Values {
		v, err := settings.Validate(key, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		clean[key] = v
	}

	before := s.loadSettings(claims.CompanyID)
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	changes := map[string]interface{}{}
	for key, v := range clean {
		if before[key] == v {
			continue
		}
		encoded, _ := json.Marshal(v)
		if _, err := tx.Exec(`INSERT INTO company_settings (company_id, key, value, updated_by) VALUES ($1, $2, $3::jsonb, $4)
			ON CONFLICT (company_id, key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = CURRENT_TIMESTAMP`,
			claims.CompanyID, key, string(encoded), claims.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan parameter")
			return
		}
		changes[key] = map[string]interface{}{"from": before[key], "to": v}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan parameter")
		return
	}
	if len(changes) > 0 {
		RecordAuditLog(s.DB, claims.UserID, "UPDATE_SETTINGS", "CompanySettings", claims.CompanyID, changes, r.RemoteAddr)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Parameter disimpan", "values": s.loadSettings(claims.CompanyID)})
}

func num(values map[string]interface{}, key string) float64 {
	switch v := values[key].(type) {
	case int:
		return float64(v)
	case float64:
		return v
	}
	return 0
}

func overtimeConfigFrom(v map[string]interface{}) overtime.Config {
	return overtime.Config{
		HourlyDivisor:    num(v, "payroll.overtime_hourly_divisor"),
		WorkdayFirstHour: num(v, "overtime.workday_first_hour"),
		WorkdayNextHours: num(v, "overtime.workday_next_hours"),
		RestFirst8Hours:  num(v, "overtime.rest_first_8_hours"),
		Rest9thHour:      num(v, "overtime.rest_9th_hour"),
		Rest10thPlus:     num(v, "overtime.rest_10th_plus"),
	}
}

// bpjsRuleFrom converts percent settings (2 for 2%) into the engine's fractional rates.
func bpjsRuleFrom(v map[string]interface{}) bpjs.Rule {
	pct := func(key string) float64 { return num(v, key) / 100 }
	return bpjs.Rule{
		JHTEmployeeRate:       pct("bpjs.jht_employee_rate"),
		JHTEmployerRate:       pct("bpjs.jht_employer_rate"),
		JPEmployeeRate:        pct("bpjs.jp_employee_rate"),
		JPEmployerRate:        pct("bpjs.jp_employer_rate"),
		JPWageCeiling:         int64(num(v, "bpjs.jp_wage_ceiling")),
		JKMEmployerRate:       pct("bpjs.jkm_employer_rate"),
		JKKRiskClassRate:      pct("bpjs.jkk_employer_rate"),
		KesehatanEmployeeRate: pct("bpjs.kesehatan_employee_rate"),
		KesehatanEmployerRate: pct("bpjs.kesehatan_employer_rate"),
		KesehatanWageCeiling:  int64(num(v, "bpjs.kesehatan_wage_ceiling")),
	}
}
