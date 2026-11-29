package http

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"sistem-payroll/backend/internal/domain/kpi"
)

var disciplineLabel = map[string]string{"verbal": "Teguran lisan", "sp1": "SP 1", "sp2": "SP 2", "sp3": "SP 3"}

// loadGradeScales returns the scales in force today, highest band first (the order kpi.DetermineGrade expects).
func (s *Server) loadGradeScales(q execer, companyID string) ([]kpi.GradeScale, error) {
	rows, err := q.Query(`SELECT score_min, score_max, grade, bonus_multiplier FROM kpi_grade_scales
		WHERE company_id = $1 AND effective_start <= CURRENT_DATE AND (effective_end IS NULL OR effective_end >= CURRENT_DATE) ORDER BY score_min DESC`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []kpi.GradeScale
	for rows.Next() {
		var g kpi.GradeScale
		if err := rows.Scan(&g.ScoreMin, &g.ScoreMax, &g.Grade, &g.BonusMultiplier); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// HandleFinalizeKpiCycle freezes every result of a cycle: weighted score, optional calibration, SP penalties, then grade and bonus multiplier.
// Disciplinary actions count when they overlap the cycle's year and have not been revoked.
func (s *Server) HandleFinalizeKpiCycle(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var status string
	var year int
	if err := tx.QueryRow(`SELECT status, year FROM kpi_cycles WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, id, c.CompanyID).Scan(&status, &year); err != nil {
		writeError(w, http.StatusNotFound, "Siklus tidak ditemukan")
		return
	}
	if status != "calibration" {
		writeError(w, http.StatusConflict, "Siklus hanya dapat difinalkan dari tahap kalibrasi")
		return
	}
	scales, err := s.loadGradeScales(tx, c.CompanyID)
	if err != nil || kpi.ValidateGradeScales(scales) != nil {
		writeError(w, http.StatusConflict, "Skala nilai KPI belum valid. Perbaiki di Pengaturan KPI.")
		return
	}
	rules := map[string]kpi.Penalty{}
	rr, err := tx.Query(`SELECT kind, points, blocks_bonus FROM kpi_penalty_rules WHERE company_id = $1`, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat aturan hukuman")
		return
	}
	for rr.Next() {
		var p kpi.Penalty
		if rr.Scan(&p.Kind, &p.Points, &p.BlocksBonus) == nil {
			rules[p.Kind] = p
		}
	}
	rr.Close()

	type target struct {
		id, ext string
		cal     *float64
	}
	var targets []target
	ar, err := tx.Query(`SELECT id::text, employee_external_id, status, calibrated_score FROM kpi_assignments WHERE cycle_id = $1::uuid ORDER BY employee_external_id`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat penugasan")
		return
	}
	pending := 0
	for ar.Next() {
		var t target
		var st string
		if ar.Scan(&t.id, &t.ext, &st, &t.cal) == nil {
			if st != "reviewed" {
				pending++
			}
			targets = append(targets, t)
		}
	}
	ar.Close()
	if pending > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("%d penugasan belum selesai dinilai atasan", pending))
		return
	}

	for _, t := range targets {
		sr, err := tx.Query(`SELECT indicator, weight, supervisor_score FROM kpi_scores WHERE assignment_id = $1::uuid`, t.id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat nilai")
			return
		}
		var items []kpi.ItemScore
		for sr.Next() {
			var it kpi.ItemScore
			if sr.Scan(&it.Indicator, &it.Weight, &it.SupervisorScore) == nil {
				items = append(items, it)
			}
		}
		sr.Close()
		raw, err := kpi.CalculateWeightedScore(items)
		if err != nil {
			writeError(w, http.StatusConflict, "Penilaian "+t.ext+": "+err.Error())
			return
		}
		base := raw
		if t.cal != nil {
			base = *t.cal
		}
		var penalties []kpi.Penalty
		var parts []string
		dr, err := tx.Query(`SELECT kind FROM disciplinary_cases WHERE company_id = $1 AND employee_external_id = $2 AND revoked_at IS NULL
			AND issued_date <= make_date($3, 12, 31) AND valid_until >= make_date($3, 1, 1) ORDER BY issued_date`, c.CompanyID, t.ext, year)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat tindakan disiplin")
			return
		}
		for dr.Next() {
			var kind string
			if dr.Scan(&kind) == nil {
				if p, ok := rules[kind]; ok {
					penalties = append(penalties, p)
					parts = append(parts, fmt.Sprintf("%s (-%g)", disciplineLabel[kind], p.Points))
				}
			}
		}
		dr.Close()
		final, points, blocked := kpi.ApplyPenalties(base, penalties)
		grade, err := kpi.DetermineGrade(final, scales)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		multiplier := grade.BonusMultiplier
		if blocked {
			multiplier = 0
		}
		if _, err := tx.Exec(`INSERT INTO kpi_results (assignment_id, raw_weighted_score, calibrated_score, final_score, penalty_points, penalty_detail, grade, bonus_multiplier, bonus_blocked, calibration_notes, finalized_by, finalized_at)
			VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, (SELECT calibration_reason FROM kpi_assignments WHERE id = $1::uuid), $10, NOW())`,
			t.id, raw, base, final, points, strings.Join(parts, "; "), grade.Grade, multiplier, blocked, c.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan hasil KPI")
			return
		}
		if _, err := tx.Exec(`UPDATE kpi_assignments SET status = 'finalized', updated_at = NOW() WHERE id = $1::uuid`, t.id); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menutup penugasan")
			return
		}
	}
	if _, err := tx.Exec(`UPDATE kpi_cycles SET status = 'finalized', updated_at = NOW() WHERE id = $1::uuid`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memfinalkan siklus")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memfinalkan siklus")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "FINALIZE_KPI_CYCLE", "KpiCycle", id, map[string]interface{}{"results": len(targets)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "Siklus difinalkan", "results": len(targets)})
}

func (s *Server) HandleKpiSettings(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	scales, err := s.loadGradeScales(s.DB, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat skala nilai")
		return
	}
	sort.Slice(scales, func(i, j int) bool { return scales[i].ScoreMin < scales[j].ScoreMin })
	rows, err := s.DB.Query(`SELECT kind, points, blocks_bonus FROM kpi_penalty_rules WHERE company_id = $1 ORDER BY points`, c.CompanyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat aturan hukuman")
		return
	}
	defer rows.Close()
	penalties := []kpi.Penalty{}
	for rows.Next() {
		var p kpi.Penalty
		if rows.Scan(&p.Kind, &p.Points, &p.BlocksBonus) == nil {
			penalties = append(penalties, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"scales": scales, "penalties": penalties})
}

func (s *Server) HandleSetKpiScales(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Scales []kpi.GradeScale `json:"scales"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := kpi.ValidateGradeScales(in.Scales); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var open int
	_ = tx.QueryRow(`SELECT COUNT(*) FROM kpi_cycles WHERE company_id = $1 AND status = 'calibration' FOR SHARE`, c.CompanyID).Scan(&open)
	if open > 0 {
		writeError(w, http.StatusConflict, "Skala tidak dapat diubah selagi ada siklus pada tahap kalibrasi")
		return
	}
	if _, err := tx.Exec(`DELETE FROM kpi_grade_scales WHERE company_id = $1`, c.CompanyID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan skala")
		return
	}
	for _, g := range in.Scales {
		if _, err := tx.Exec(`INSERT INTO kpi_grade_scales (company_id, score_min, score_max, grade, bonus_multiplier, effective_start) VALUES ($1, $2, $3, $4, $5, CURRENT_DATE)`,
			c.CompanyID, g.ScoreMin, g.ScoreMax, strings.TrimSpace(g.Grade), g.BonusMultiplier); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan skala")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan skala")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPDATE_KPI_SCALES", "KpiSettings", c.CompanyID, map[string]interface{}{"bands": len(in.Scales)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Skala nilai disimpan"})
}

func (s *Server) HandleSetKpiPenalties(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Penalties []kpi.Penalty `json:"penalties"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	seen := map[string]bool{}
	for _, p := range in.Penalties {
		if _, ok := disciplineLabel[p.Kind]; !ok || seen[p.Kind] || p.Points < 0 || p.Points > 100 {
			writeError(w, http.StatusBadRequest, "Aturan hukuman tidak valid: jenis harus dikenal, tidak ganda, dan poin 0 sampai 100")
			return
		}
		seen[p.Kind] = true
	}
	if len(seen) != len(disciplineLabel) {
		writeError(w, http.StatusBadRequest, "Isi aturan untuk semua jenis tindakan disiplin")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	for _, p := range in.Penalties {
		if _, err := tx.Exec(`INSERT INTO kpi_penalty_rules (company_id, kind, points, blocks_bonus) VALUES ($1, $2, $3, $4)
			ON CONFLICT (company_id, kind) DO UPDATE SET points = EXCLUDED.points, blocks_bonus = EXCLUDED.blocks_bonus`, c.CompanyID, p.Kind, p.Points, p.BlocksBonus); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan aturan")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan aturan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPDATE_KPI_PENALTIES", "KpiSettings", c.CompanyID, nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Aturan hukuman disimpan"})
}
