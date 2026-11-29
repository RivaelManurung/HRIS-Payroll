package identity

import (
	"testing"
	"time"
)

func TestNIK(t *testing.T) {
	good := []string{"3174051234560001", "1101010101900001"}
	bad := []string{"", "123", "31740512345600011", "31740512345600ab", "0000000000000000", "3174051234 560001"}
	for _, n := range good {
		if err := ValidateNIK(n); err != nil {
			t.Errorf("%q should be valid: %v", n, err)
		}
	}
	for _, n := range bad {
		if err := ValidateNIK(n); err == nil {
			t.Errorf("%q should be rejected", n)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"0812-3456-7890":    "6281234567890",
		"+62 812 3456 7890": "6281234567890",
		"6281234567890":     "6281234567890",
		"081234567890":      "6281234567890",
	}
	for in, want := range cases {
		got, err := NormalizePhone(in)
		if err != nil || got != want {
			t.Errorf("%q -> %q (%v) want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"12345", "08", "abc", "0212345678901234567"} {
		if _, err := NormalizePhone(in); err == nil {
			t.Errorf("%q should be rejected", in)
		}
	}
}

func TestEnums(t *testing.T) {
	for _, g := range []string{"male", "female"} {
		if !ValidGender(g) {
			t.Errorf("gender %s", g)
		}
	}
	if ValidGender("x") || ValidReligion("x") || ValidMarital("x") || ValidEducation("x") {
		t.Error("unknown enum values must be rejected")
	}
	for _, r := range []string{"islam", "kristen", "katolik", "hindu", "buddha", "konghucu", "lainnya"} {
		if !ValidReligion(r) {
			t.Errorf("religion %s", r)
		}
	}
}

func TestBirthDate(t *testing.T) {
	now := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	d := func(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }
	if err := ValidateBirthDate(d("1990-05-01"), now); err != nil {
		t.Errorf("adult: %v", err)
	}
	if err := ValidateBirthDate(d("2027-01-01"), now); err == nil {
		t.Error("future birth date must be rejected")
	}
	if err := ValidateBirthDate(d("2015-01-01"), now); err == nil {
		t.Error("under the minimum working age must be rejected")
	}
	if err := ValidateBirthDate(d("1900-01-01"), now); err == nil {
		t.Error("implausibly old must be rejected")
	}
}

func TestPostalCode(t *testing.T) {
	if !ValidPostalCode("40115") || ValidPostalCode("4011") || ValidPostalCode("abcde") {
		t.Error("postal code must be 5 digits")
	}
}
