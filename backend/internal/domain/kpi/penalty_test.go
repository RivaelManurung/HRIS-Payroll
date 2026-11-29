package kpi_test

import (
	"testing"

	"sistem-payroll/backend/internal/domain/kpi"
)

func TestApplyPenalties(t *testing.T) {
	cases := []struct {
		name        string
		score       float64
		penalties   []kpi.Penalty
		wantFinal   float64
		wantPoints  float64
		wantBlocked bool
	}{
		{"no active action leaves the score alone", 88, nil, 88, 0, false},
		{"one warning subtracts its points", 88, []kpi.Penalty{{Kind: "sp1", Points: 5}}, 83, 5, false},
		{"several actions add up", 88, []kpi.Penalty{{Kind: "sp1", Points: 5}, {Kind: "verbal", Points: 2}}, 81, 7, false},
		{"the score never goes below zero", 4, []kpi.Penalty{{Kind: "sp3", Points: 20}}, 0, 4, false},
		{"a blocking action keeps the bonus from being paid", 95, []kpi.Penalty{{Kind: "sp3", Points: 10, BlocksBonus: true}}, 85, 10, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			final, points, blocked := kpi.ApplyPenalties(c.score, c.penalties)
			if final != c.wantFinal || points != c.wantPoints || blocked != c.wantBlocked {
				t.Errorf("got (%v, %v, %v) want (%v, %v, %v)", final, points, blocked, c.wantFinal, c.wantPoints, c.wantBlocked)
			}
		})
	}
}

func TestValidateGradeScales(t *testing.T) {
	ok := []kpi.GradeScale{{ScoreMin: 80, ScoreMax: 100, Grade: "A", BonusMultiplier: 1.5}, {ScoreMin: 0, ScoreMax: 79.99, Grade: "B", BonusMultiplier: 0.5}}
	if err := kpi.ValidateGradeScales(ok); err != nil {
		t.Fatalf("valid scales rejected: %v", err)
	}
	bad := map[string][]kpi.GradeScale{
		"empty":      {},
		"gap":        {{ScoreMin: 90, ScoreMax: 100, Grade: "A"}, {ScoreMin: 0, ScoreMax: 70, Grade: "B"}},
		"overlap":    {{ScoreMin: 70, ScoreMax: 100, Grade: "A"}, {ScoreMin: 0, ScoreMax: 80, Grade: "B"}},
		"not from 0": {{ScoreMin: 10, ScoreMax: 100, Grade: "A"}},
		"not to 100": {{ScoreMin: 0, ScoreMax: 90, Grade: "A"}},
		"no grade":   {{ScoreMin: 0, ScoreMax: 100, Grade: " "}},
		"negative":   {{ScoreMin: 0, ScoreMax: 100, Grade: "A", BonusMultiplier: -1}},
		"inverted":   {{ScoreMin: 100, ScoreMax: 0, Grade: "A"}},
		"dup grade":  {{ScoreMin: 50, ScoreMax: 100, Grade: "A"}, {ScoreMin: 0, ScoreMax: 49.99, Grade: "A"}},
	}
	for name, s := range bad {
		if err := kpi.ValidateGradeScales(s); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
