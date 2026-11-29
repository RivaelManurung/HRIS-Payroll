package http

import (
	"net/http/httptest"
	"testing"
)

func TestPageOfClampsAndKeepsLegacyDefault(t *testing.T) {
	cases := []struct {
		query         string
		fallback      int
		limit, offset int
		explicit      bool
	}{
		{"", 300, 300, 0, false},
		{"limit=25", 300, 25, 0, true},
		{"limit=5000", 300, 200, 0, true},
		{"limit=10&page=3", 300, 10, 20, true},
		{"page=2", 200, 200, 200, true},
		{"limit=-4&page=0", 50, 50, 0, false},
		{"limit=abc&page=x", 50, 50, 0, false},
	}
	for _, c := range cases {
		got := pageOf(httptest.NewRequest("GET", "/x?"+c.query, nil), c.fallback)
		if got.Limit != c.limit || got.Offset != c.offset || got.explicit != c.explicit {
			t.Errorf("%q: got %+v, want limit %d offset %d explicit %v", c.query, got, c.limit, c.offset, c.explicit)
		}
	}
}

func TestWindowRows(t *testing.T) {
	rows := [][]string{{"a"}, {"b"}, {"c"}}
	if got := windowRows(rows, pageWindow{Limit: 2, Offset: 0}); len(got) != 2 || got[1][0] != "b" {
		t.Errorf("first page = %v", got)
	}
	if got := windowRows(rows, pageWindow{Limit: 2, Offset: 2}); len(got) != 1 || got[0][0] != "c" {
		t.Errorf("second page = %v", got)
	}
	if got := windowRows(rows, pageWindow{Limit: 2, Offset: 9}); len(got) != 0 {
		t.Errorf("past the end = %v", got)
	}
}
