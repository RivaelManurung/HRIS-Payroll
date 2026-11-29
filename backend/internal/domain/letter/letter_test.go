package letter

import (
	"testing"
	"time"
)

func TestTerbilang(t *testing.T) {
	cases := map[int64]string{
		0:            "nol",
		1:            "satu",
		11:           "sebelas",
		15:           "lima belas",
		21:           "dua puluh satu",
		100:          "seratus",
		101:          "seratus satu",
		250:          "dua ratus lima puluh",
		1000:         "seribu",
		2500:         "dua ribu lima ratus",
		16500000:     "enam belas juta lima ratus ribu",
		1000000:      "satu juta",
		2000000000:   "dua miliar",
		12345678:     "dua belas juta tiga ratus empat puluh lima ribu enam ratus tujuh puluh delapan",
		999999999999: "sembilan ratus sembilan puluh sembilan miliar sembilan ratus sembilan puluh sembilan juta sembilan ratus sembilan puluh sembilan ribu sembilan ratus sembilan puluh sembilan",
	}
	for n, want := range cases {
		if got := Terbilang(n); got != want {
			t.Errorf("%d: got %q want %q", n, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	out, err := Render("Yth. {{nama}}, posisi {{posisi}}.", map[string]string{"nama": "Sari", "posisi": "Engineer"})
	if err != nil || out != "Yth. Sari, posisi Engineer." {
		t.Errorf("got %q %v", out, err)
	}
	if _, err := Render("Halo {{tidak_ada}}", map[string]string{"nama": "x"}); err == nil {
		t.Error("an unknown placeholder must be reported, not silently left in the letter")
	}
	if out, _ := Render("tanpa placeholder", nil); out != "tanpa placeholder" {
		t.Errorf("got %q", out)
	}
}

func TestLongDateAndRupiah(t *testing.T) {
	if got := LongDate(time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)); got != "27 November 2026" {
		t.Errorf("got %q", got)
	}
	if got := Rupiah(16500000); got != "Rp 16.500.000" {
		t.Errorf("got %q", got)
	}
}

func TestKindsAreSelfConsistent(t *testing.T) {
	if len(Kinds) < 3 {
		t.Fatalf("expected offer, warning and certificate kinds, got %d", len(Kinds))
	}
	for key, k := range Kinds {
		vars := map[string]string{}
		for _, f := range k.Fields {
			vars[f] = "x"
		}
		if _, err := Render(k.DefaultBody, vars); err != nil {
			t.Errorf("%s: the default body uses a field that is not declared: %v", key, err)
		}
		if k.Label == "" || k.Permission == "" {
			t.Errorf("%s: label and permission are required", key)
		}
	}
}

func TestValidateBody(t *testing.T) {
	if err := ValidateBody("offer_letter", "Yth {{nama}}"); err != nil {
		t.Errorf("valid body refused: %v", err)
	}
	if ValidateBody("offer_letter", "Yth {{nik}}") == nil {
		t.Error("a field the kind does not provide must be refused")
	}
	if ValidateBody("nope", "x") == nil {
		t.Error("unknown kind must be refused")
	}
	if ValidateBody("offer_letter", "   ") == nil {
		t.Error("empty body must be refused")
	}
}

func TestSamplesCoverEveryField(t *testing.T) {
	for key, k := range Kinds {
		vars := Samples(key)
		for _, f := range k.Fields {
			if vars[f] == "" {
				t.Errorf("%s: no sample value for %s", key, f)
			}
		}
		if _, err := Render(k.DefaultBody, vars); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
}
