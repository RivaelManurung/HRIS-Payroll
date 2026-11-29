package kpi_test

import (
	"strings"
	"testing"

	"sistem-payroll/backend/internal/domain/kpi"
)

func TestValidateTemplate(t *testing.T) {
	item := func(name string, w float64) kpi.TemplateItem {
		return kpi.TemplateItem{Indicator: name, Unit: "%", TargetValue: 100, Weight: w, ScoringType: "higher_better"}
	}
	if err := kpi.ValidateTemplate("Staf Penjualan", []kpi.TemplateItem{item("Penjualan", 60), item("Kehadiran", 40)}); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}
	bad := map[string]struct {
		name  string
		items []kpi.TemplateItem
	}{
		"no name":         {" ", []kpi.TemplateItem{item("A", 100)}},
		"no items":        {"X", nil},
		"weights != 100":  {"X", []kpi.TemplateItem{item("A", 60), item("B", 30)}},
		"zero weight":     {"X", []kpi.TemplateItem{item("A", 100), item("B", 0)}},
		"empty indicator": {"X", []kpi.TemplateItem{item(" ", 100)}},
		"duplicate":       {"X", []kpi.TemplateItem{item("A", 50), item("a", 50)}},
		"bad scoring":     {"X", []kpi.TemplateItem{{Indicator: "A", Unit: "%", TargetValue: 1, Weight: 100, ScoringType: "random"}}},
		"no unit":         {"X", []kpi.TemplateItem{{Indicator: "A", TargetValue: 1, Weight: 100, ScoringType: "exact"}}},
		"negative target": {"X", []kpi.TemplateItem{{Indicator: "A", Unit: "%", TargetValue: -1, Weight: 100, ScoringType: "exact"}}},
		"too many": {"X", func() []kpi.TemplateItem {
			l := []kpi.TemplateItem{}
			for i := 0; i < 21; i++ {
				l = append(l, item(strings.Repeat("a", i+1), 100.0/21))
			}
			return l
		}()},
	}
	for name, c := range bad {
		if err := kpi.ValidateTemplate(c.name, c.items); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
