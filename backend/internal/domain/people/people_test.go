package people

import "testing"

func TestMaskTail(t *testing.T) {
	cases := []struct {
		in   string
		keep int
		want string
	}{
		{"1234567890", 4, "••••••7890"},
		{"12", 4, "••"},
		{"", 4, ""},
		{"00.000.000.0-000.000", 3, "•••••••••••••••••000"},
	}
	for _, c := range cases {
		if got := MaskTail(c.in, c.keep); got != c.want {
			t.Errorf("MaskTail(%q,%d)=%q want %q", c.in, c.keep, got, c.want)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike(`50%_a\b`); got != `50\%\_a\\b` {
		t.Errorf("got %q", got)
	}
}
