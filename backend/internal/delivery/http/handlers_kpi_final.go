package http

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"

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

// cycleResults collects one row per assignment so the results go in with a single statement.
type cycleResults struct {
	ids, grade, detail             []string
	raw, base, final, points, mult []float64
	blocked                        []bool
}

func (r *cycleResults) add(id string, raw, base, final, points float64, detail, grade string, mult float64, blocked bool) {
	r.ids, r.raw, r.base, r.final, r.points = append(r.ids, id), append(r.raw, raw), append(r.base, base), append(r.final, final), append(r.points, points)
	r.detail, r.grade, r.mult, r.blocked = append(r.detail, detail), append(r.grade, grade), append(r.mult, mult), append(r.blocked, blocked)
}

type assignmentItems struct {
	items        []kpi.ItemScore
	missingScore bool
}

func loadPenaltyRules(q execer, companyID string) (map[string]kpi.Penalty, error) {
	rows, err := q.Query(`SELECT kind, points, blocks_bonus FROM kpi_penalty_rules WHERE company_id = $1`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := map[string]kpi.Penalty{}
	for rows.Next() {
		var p kpi.Penalty
		if err := rows.Scan(&p.Kind, &p.Points, &p.BlocksBonus); err != nil {
			return nil, err
		}
		rules[p.Kind] = p
	}
	return rules, rows.Err()
}

// loadCycleItemScores reads every supervisor score of the cycle in one statement, keyed by assignment.
func loadCycleItemScores(q execer, cycleID string) (map[string]assignmentItems, error) {
	rows, err := q.Query(`SELECT assignment_id::text, indicator, weight, supervisor_score FROM kpi_scores
		WHERE assignment_id IN (SELECT id FROM kpi_assignments WHERE cycle_id = $1::uuid)`, cycleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]assignmentItems{}
	for rows.Next() {
		var aid string
		var it kpi.ItemScore
		var score sql.NullFloat64
		if err := rows.Scan(&aid, &it.Indicator, &it.Weight, &score); err != nil {
			return nil, err
		}
		cur := out[aid]
		if !score.Valid {
			cur.missingScore = true
		}
		it.SupervisorScore = score.Float64
		cur.items = append(cur.items, it)
		out[aid] = cur
	}
	return out, rows.Err()
}

// loadCycleDisciplineKinds returns, per employee of the cycle, the active disciplinary kinds overlapping the cycle year.
func loadCycleDisciplineKinds(q execer, companyID, cycleID string, year int) (map[string][]string, error) {
	rows, err := q.Query(`SELECT employee_external_id, kind FROM disciplinary_cases
		WHERE company_id = $1 AND revoked_at IS NULL AND issued_date <= make_date($3, 12, 31) AND valid_until >= make_date($3, 1, 1)
		  AND employee_external_id IN (SELECT employee_external_id FROM kpi_assignments WHERE cycle_id = $2::uuid)
		ORDER BY issued_date`, companyID, cycleID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var ext, kind string
		if err := rows.Scan(&ext, &kind); err != nil {
			return nil, err
		}
		out[ext] = append(out[ext], kind)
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
	rules, err := loadPenaltyRules(tx, c.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	type target struct {
		id, ext string
		cal     *float64
	}
	var targets []target
	ar, err := tx.Query(`SELECT id::text, employee_external_id, status, calibrated_score FROM kpi_assignments WHERE cycle_id = $1::uuid ORDER BY employee_external_id`, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	pending := 0
	for ar.Next() {
		var t target
		var st string
		if err := ar.Scan(&t.id, &t.ext, &st, &t.cal); err != nil {
			ar.Close()
			internalError(w, r, err)
			return
		}
		if st != "reviewed" {
			pending++
		}
		targets = append(targets, t)
	}
	ar.Close()
	if err := ar.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	if pending > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("%d penugasan belum selesai dinilai atasan", pending))
		return
	}

	itemsByAssignment, err := loadCycleItemScores(tx, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	kindsByEmployee, err := loadCycleDisciplineKinds(tx, c.CompanyID, id, year)
	if err != nil {
		internalError(w, r, err)
		return
	}

	var res cycleResults
	for _, t := range targets {
		items, complete := itemsByAssignment[t.id].items, !itemsByAssignment[t.id].missingScore
		if !complete {
			writeError(w, http.StatusConflict, "Penilaian "+t.ext+": nilai atasan belum lengkap")
			return
		}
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
		for _, kind := range kindsByEmployee[t.ext] {
			if p, ok := rules[kind]; ok {
				penalties = append(penalties, p)
				parts = append(parts, fmt.Sprintf("%s (-%g)", disciplineLabel[kind], p.Points))
			}
		}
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
		res.add(t.id, raw, base, final, points, strings.Join(parts, "; "), grade.Grade, multiplier, blocked)
	}
	if len(targets) > 0 {
		if _, err := tx.Exec(`INSERT INTO kpi_results (assignment_id, raw_weighted_score, calibrated_score, final_score, penalty_points, penalty_detail, grade, bonus_multiplier, bonus_blocked, calibration_notes, finalized_by, finalized_at)
			SELECT v.id, v.raw, v.base, v.final, v.points, NULLIF(v.detail, ''), v.grade, v.mult, v.blocked, a.calibration_reason, $10::uuid, NOW()
			FROM unnest($1::uuid[], $2::float8[], $3::float8[], $4::float8[], $5::float8[], $6::text[], $7::text[], $8::float8[], $9::boolean[]) AS v(id, raw, base, final, points, detail, grade, mult, blocked)
			JOIN kpi_assignments a ON a.id = v.id`,
			pq.Array(res.ids), pq.Array(res.raw), pq.Array(res.base), pq.Array(res.final), pq.Array(res.points), pq.Array(res.detail),
			pq.Array(res.grade), pq.Array(res.mult), pq.Array(res.blocked), c.UserID); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if _, err := tx.Exec(`UPDATE kpi_assignments SET status = 'finalized', updated_at = NOW() WHERE cycle_id = $1::uuid`, id); err != nil {
		internalError(w, r, err)
		return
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
	if err := scanOptional(tx.QueryRow(`SELECT COUNT(*) FROM (SELECT 1 FROM kpi_cycles WHERE company_id = $1 AND status = 'calibration' FOR SHARE) locked`, c.CompanyID), &open); err != nil {
		internalError(w, r, err)
		return
	}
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
