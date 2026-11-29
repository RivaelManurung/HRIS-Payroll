package kpi

import (
	"errors"
	"math"
	"strings"
)

const MaxTemplateItems = 20

// TemplateItem is one indicator of a KPI template.
type TemplateItem struct {
	Indicator   string  `json:"indicator"`
	Unit        string  `json:"unit"`
	TargetValue float64 `json:"target_value"`
	Weight      float64 `json:"weight"`
	ScoringType string  `json:"scoring_type"`
}

var scoringTypes = map[string]bool{"higher_better": true, "lower_better": true, "exact": true}

// ValidateTemplate requires a named template whose indicators are distinct, positively weighted and add up to 100.
func ValidateTemplate(name string, items []TemplateItem) error {
	if n := len(strings.TrimSpace(name)); n < 2 || n > 150 {
		return errors.New("nama templat harus 2 sampai 150 karakter")
	}
	if len(items) == 0 || len(items) > MaxTemplateItems {
		return errors.New("templat harus memiliki 1 sampai 20 indikator")
	}
	seen := map[string]bool{}
	var total float64
	for _, it := range items {
		key := strings.ToLower(strings.TrimSpace(it.Indicator))
		switch {
		case key == "" || len(key) > 255:
			return errors.New("nama indikator wajib diisi")
		case seen[key]:
			return errors.New("indikator " + strings.TrimSpace(it.Indicator) + " dipakai dua kali")
		case strings.TrimSpace(it.Unit) == "":
			return errors.New("satuan indikator " + strings.TrimSpace(it.Indicator) + " wajib diisi")
		case it.TargetValue < 0:
			return errors.New("target tidak boleh negatif")
		case it.Weight <= 0 || it.Weight > 100:
			return errors.New("bobot tiap indikator harus lebih dari 0 dan paling banyak 100")
		case !scoringTypes[it.ScoringType]:
			return errors.New("jenis penilaian tidak dikenal")
		}
		seen[key] = true
		total += it.Weight
	}
	if math.Abs(total-100) > 0.01 {
		return errors.New("total bobot indikator harus 100%")
	}
	return nil
}
