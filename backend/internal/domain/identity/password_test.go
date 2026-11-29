package identity_test

import (
	"strings"
	"testing"

	"sistem-payroll/backend/internal/domain/identity"
)

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name, pw, email string
		min             int
		ok              bool
	}{
		{"meets the policy", "Gajian2026", "a@b.com", 8, true},
		{"too short for the company minimum", "Abc12345", "a@b.com", 12, false},
		{"long enough with a higher minimum", "Abcdefgh1234", "a@b.com", 12, true},
		{"letters only", "abcdefghij", "a@b.com", 8, false},
		{"digits only", "1234567890", "a@b.com", 8, false},
		{"longer than bcrypt reads", strings.Repeat("a1", 40), "a@b.com", 8, false},
		{"contains the email name", "budi12345", "budi@payroll.com", 8, false},
		{"the demo password is refused", "password123", "a@b.com", 8, false},
		{"surrounding spaces are not trimmed away silently", " Gajian2026 ", "a@b.com", 8, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := identity.ValidatePassword(c.pw, c.email, c.min)
			if (err == nil) != c.ok {
				t.Errorf("ValidatePassword(%q, min %d) = %v, want ok=%v", c.pw, c.min, err, c.ok)
			}
		})
	}
}

func TestGeneratePassword(t *testing.T) {
	a, b := identity.GeneratePassword(), identity.GeneratePassword()
	if a == b {
		t.Error("two generated passwords must differ")
	}
	if err := identity.ValidatePassword(a, "x@y.com", 12); err != nil {
		t.Errorf("a generated password must satisfy the policy: %v", err)
	}
}
