package kpi_test

import (
	"testing"

	"sistem-payroll/backend/internal/domain/kpi"
)

func TestKPIEngine(t *testing.T) {
	scales := []kpi.GradeScale{
		{ScoreMin: 90.0, ScoreMax: 100.0, Grade: "A", BonusMultiplier: 1.50},
		{ScoreMin: 80.0, ScoreMax: 89.99, Grade: "B", BonusMultiplier: 1.20},
		{ScoreMin: 70.0, ScoreMax: 79.99, Grade: "C", BonusMultiplier: 1.00},
		{ScoreMin: 60.0, ScoreMax: 69.99, Grade: "D", BonusMultiplier: 0.50},
		{ScoreMin: 0.0, ScoreMax: 59.99, Grade: "E", BonusMultiplier: 0.00},
	}

	t.Run("1. Calculate weighted score correctly", func(t *testing.T) {
		items := []kpi.ItemScore{
			{Indicator: "On-time Delivery", Weight: 40.0, SupervisorScore: 90.0},
			{Indicator: "Code Quality", Weight: 30.0, SupervisorScore: 80.0},
			{Indicator: "Team Leadership", Weight: 30.0, SupervisorScore: 85.0},
		}
		// 90*0.4 + 80*0.3 + 85*0.3 = 36 + 24 + 25.5 = 85.5
		score, err := kpi.CalculateWeightedScore(items)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if score != 85.50 {
			t.Errorf("Expected score 85.50, got %.2f", score)
		}

		grade, err := kpi.DetermineGrade(score, scales)
		if err != nil {
			t.Fatalf("Unexpected error determining grade: %v", err)
		}
		if grade.Grade != "B" || grade.BonusMultiplier != 1.20 {
			t.Errorf("Expected Grade B (1.2x), got Grade %s (%.2fx)", grade.Grade, grade.BonusMultiplier)
		}

		bonus := kpi.CalculateBonusAmount(10000000, grade.BonusMultiplier)
		// 10,000,000 * 1.2 = 12,000,000
		if bonus != 12000000 {
			t.Errorf("Expected bonus 12,000,000, got %d", bonus)
		}
	})

	t.Run("2. Reject invalid weights not summing to 100%", func(t *testing.T) {
		items := []kpi.ItemScore{
			{Indicator: "Indicator 1", Weight: 50.0, SupervisorScore: 80.0},
			{Indicator: "Indicator 2", Weight: 40.0, SupervisorScore: 80.0},
		}
		_, err := kpi.CalculateWeightedScore(items)
		if err == nil {
			t.Errorf("Expected error when total weights != 100%%")
		}
	})

	t.Run("3. Top tier Grade A boundary check", func(t *testing.T) {
		grade, err := kpi.DetermineGrade(95.0, scales)
		if err != nil || grade.Grade != "A" || grade.BonusMultiplier != 1.50 {
			t.Errorf("Expected Grade A, got %+v", grade)
		}
	})
}
