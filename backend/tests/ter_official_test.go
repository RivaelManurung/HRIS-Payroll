package tests

import "testing"

// Official TER tables of PP 58/2023 (as applied by PMK 168/2023): category A has 44 tiers, B 40, C 41.
func TestTERTablesMatchTheOfficialTierCounts(t *testing.T) {
	e := newEnv(t)
	want := map[string]int{"A": 44, "B": 40, "C": 41}
	for cat, n := range want {
		var got int
		e.db.QueryRow(`SELECT COUNT(*) FROM ter_rates WHERE category = $1 AND effective_start = DATE '2024-01-01'`, cat).Scan(&got)
		if got != n {
			t.Errorf("category %s has %d tiers, want %d", cat, got, n)
		}
	}
}

func TestTERSpotChecksAgainstTheOfficialTables(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		cat       string
		gross     int64
		wantRate  float64 // fraction, as stored
		wantLabel string
	}{
		{"B", 6200000, 0, "B: up to 6.2M is 0%"},
		{"B", 6200001, 0.0025, "B: first taxed tier"},
		{"B", 9200000, 0.01, "B: 1% up to 9.2M"},
		{"B", 9200001, 0.015, "B: 1.5% above 9.2M"},
		{"B", 20000000, 0.08, "B: 8% tier"},
		{"B", 1405000000, 0.33, "B: last bounded tier"},
		{"B", 1405000001, 0.34, "B: top tier"},
		{"C", 6600000, 0, "C: up to 6.6M is 0%"},
		{"C", 30000000, 0.11, "C: mid tier"},
		{"C", 1419000001, 0.34, "C: top tier"},
	}
	for _, c := range cases {
		var got float64
		err := e.db.QueryRow(`SELECT rate_percentage::float8 FROM ter_rates WHERE category = $1 AND effective_start = DATE '2024-01-01'
			AND min_gross <= $2 AND (max_gross = -1 OR max_gross >= $2)`, c.cat, c.gross).Scan(&got)
		if err != nil || got < c.wantRate-0.00001 || got > c.wantRate+0.00001 {
			t.Errorf("%s: gross %d got rate %v (err %v) want %v", c.wantLabel, c.gross, got, err, c.wantRate)
		}
	}
}
