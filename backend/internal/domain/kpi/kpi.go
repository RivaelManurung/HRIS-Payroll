package kpi

import (
	"errors"
	"math"
)

// ItemScore represents the evaluation of one KPI template indicator
type ItemScore struct {
	Indicator       string  `json:"indicator"`
	Weight          float64 `json:"weight"` // Percentage, e.g. 25.0
	ActualValue     float64 `json:"actual_value"`
	TargetValue     float64 `json:"target_value"`
	SelfScore       float64 `json:"self_score"`
	SupervisorScore float64 `json:"supervisor_score"`
}

// GradeScale maps a range of scores to an enterprise grade and bonus multiplier
type GradeScale struct {
	ScoreMin        float64 `json:"score_min"`
	ScoreMax        float64 `json:"score_max"`
	Grade           string  `json:"grade"`            // e.g. "A", "B", "C", "D", "E"
	BonusMultiplier float64 `json:"bonus_multiplier"` // e.g. 1.5, 1.2, 1.0, 0.5, 0.0
}

// CalculateWeightedScore calculates the aggregate score from item supervisor scores and weights
func CalculateWeightedScore(items []ItemScore) (float64, error) {
	if len(items) == 0 {
		return 0, errors.New("tidak ada item KPI untuk dihitung")
	}

	var totalScore float64
	var totalWeight float64

	for _, item := range items {
		totalScore += item.SupervisorScore * (item.Weight / 100.0)
		totalWeight += item.Weight
	}

	// Validate weight adds up approximately to 100%
	if math.Abs(totalWeight-100.0) > 0.01 {
		return totalScore, errors.New("total bobot KPI harus berjumlah 100%")
	}

	return math.Round(totalScore*100) / 100, nil
}

// DetermineGrade looks up the grade and bonus multiplier for a given final score
func DetermineGrade(score float64, scales []GradeScale) (GradeScale, error) {
	for _, s := range scales {
		if score >= s.ScoreMin && score <= s.ScoreMax {
			return s, nil
		}
	}
	// Fallback to lowest tier if below min
	if len(scales) > 0 && score < scales[len(scales)-1].ScoreMin {
		return scales[len(scales)-1], nil
	}
	return GradeScale{}, errors.New("skala penilaian KPI tidak ditemukan untuk nilai ini")
}

// CalculateBonusAmount calculates the actual KPI performance bonus payable in payroll
func CalculateBonusAmount(baseAmount int64, bonusMultiplier float64) int64 {
	if baseAmount <= 0 || bonusMultiplier <= 0 {
		return 0
	}
	return int64(math.Round(float64(baseAmount) * bonusMultiplier))
}
