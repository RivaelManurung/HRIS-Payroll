package discipline

import (
	"testing"
	"time"
)

func d(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func TestValidUntil(t *testing.T) {
	if got := ValidUntil(d("2026-01-31"), 6); got.Format("2006-01-02") != "2026-07-31" {
		t.Errorf("got %s", got.Format("2006-01-02"))
	}
	// 31 Aug + 6 months must not spill into the next month's later days
	if got := ValidUntil(d("2026-08-31"), 6); got.Format("2006-01-02") != "2027-02-28" {
		t.Errorf("month-end clamp: got %s", got.Format("2006-01-02"))
	}
}

func TestEscalation(t *testing.T) {
	cases := []struct {
		name    string
		kind    Kind
		active  []Kind
		require bool
		ok      bool
	}{
		{"verbal needs nothing", Verbal, nil, true, true},
		{"sp1 needs nothing", SP1, nil, true, true},
		{"sp2 after an active sp1", SP2, []Kind{SP1}, true, true},
		{"sp2 without sp1", SP2, nil, true, false},
		{"sp2 without sp1 when escalation is optional", SP2, nil, false, true},
		{"sp3 after an active sp2", SP3, []Kind{SP1, SP2}, true, true},
		{"sp3 with only sp1", SP3, []Kind{SP1}, true, false},
		{"unknown kind", Kind("weird"), nil, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := CheckEscalation(c.kind, c.active, c.require); (err == nil) != c.ok {
				t.Errorf("err=%v want ok=%v", err, c.ok)
			}
		})
	}
}
