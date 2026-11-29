package kpi

import (
	"errors"
	"math"
	"sort"
	"strings"
)

// Penalty is what one active disciplinary action costs in a KPI cycle.
type Penalty struct {
	Kind        string  `json:"kind"`
	Points      float64 `json:"points"`
	BlocksBonus bool    `json:"blocks_bonus"`
}

// ApplyPenalties subtracts the penalties from the score (never below zero) and reports the points taken and whether the bonus is blocked.
func ApplyPenalties(score float64, penalties []Penalty) (final, points float64, blocked bool) {
	var total float64
	for _, p := range penalties {
		total += p.Points
		blocked = blocked || p.BlocksBonus
	}
	final = math.Max(0, score-total)
	points = score - final
	return round2(final), round2(points), blocked
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// scoreStep is the smallest gap two neighbouring grade bands may leave (scores carry two decimals).
const scoreStep = 0.0101

// ValidateGradeScales requires bands that cover 0 to 100 without overlap or holes, each with a distinct grade and a non-negative multiplier.
func ValidateGradeScales(scales []GradeScale) error {
	if len(scales) == 0 {
		return errors.New("skala penilaian tidak boleh kosong")
	}
	sorted := append([]GradeScale(nil), scales...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ScoreMin < sorted[j].ScoreMin })
	seen := map[string]bool{}
	for i, s := range sorted {
		grade := strings.TrimSpace(s.Grade)
		if grade == "" || len(grade) > 10 {
			return errors.New("huruf nilai wajib diisi (maksimal 10 karakter)")
		}
		if seen[strings.ToUpper(grade)] {
			return errors.New("huruf nilai " + grade + " dipakai dua kali")
		}
		seen[strings.ToUpper(grade)] = true
		if s.BonusMultiplier < 0 {
			return errors.New("pengali bonus tidak boleh negatif")
		}
		if s.ScoreMin > s.ScoreMax {
			return errors.New("nilai awal harus lebih kecil dari nilai akhir")
		}
		if i == 0 && s.ScoreMin != 0 {
			return errors.New("skala harus dimulai dari 0")
		}
		if i > 0 {
			gap := s.ScoreMin - sorted[i-1].ScoreMax
			if gap <= 0 {
				return errors.New("rentang nilai saling tumpang tindih")
			}
			if gap > scoreStep {
				return errors.New("ada nilai yang tidak tercakup di antara dua rentang")
			}
		}
	}
	if sorted[len(sorted)-1].ScoreMax != 100 {
		return errors.New("skala harus berakhir di 100")
	}
	return nil
}
