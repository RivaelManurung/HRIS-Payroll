package org

import "testing"

func TestWouldCreateCycle(t *testing.T) {
	// A <- B <- C (C's parent is B, B's parent is A)
	parents := map[string]string{"B": "A", "C": "B", "A": ""}
	cases := []struct {
		name      string
		id, newPa string
		want      bool
	}{
		{"no parent", "C", "", false},
		{"valid move", "C", "A", false},
		{"self parent", "A", "A", true},
		{"child as parent", "A", "C", true},
		{"direct child as parent", "A", "B", true},
		{"unrelated parent", "B", "X", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := WouldCreateCycle(parents, c.id, c.newPa); got != c.want {
				t.Errorf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestNormalizeCode(t *testing.T) {
	if got := NormalizeCode("  eng-01 "); got != "ENG-01" {
		t.Errorf("got %q", got)
	}
}
