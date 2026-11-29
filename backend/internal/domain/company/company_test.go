package company

import "testing"

func valid() Profile {
	return Profile{Name: "PT Nusantara Digital", LegalName: "PT Nusantara Digital Indonesia", Address: "Jl. Merdeka 1", City: "Bandung",
		Phone: "022-1234567", Email: "Info@Nusantara.co.id", NPWP: "01.234.567.8-901.000", Website: "https://nusantara.co.id"}
}

func TestNormalise(t *testing.T) {
	p := valid()
	if err := p.Normalise(); err != nil {
		t.Fatalf("valid profile refused: %v", err)
	}
	if p.Email != "info@nusantara.co.id" {
		t.Errorf("email lower-cased: %q", p.Email)
	}
	if p.NPWP != "012345678901000" {
		t.Errorf("NPWP stored as digits only: %q", p.NPWP)
	}
	if p.Phone != "622212345" && p.Phone != "62221234567" {
		t.Errorf("phone canonical form: %q", p.Phone)
	}
}

func TestRejections(t *testing.T) {
	for name, mutate := range map[string]func(*Profile){
		"empty name":       func(p *Profile) { p.Name = " " },
		"long name":        func(p *Profile) { p.Name = string(make([]byte, 151)) },
		"bad email":        func(p *Profile) { p.Email = "info" },
		"short NPWP":       func(p *Profile) { p.NPWP = "123" },
		"bad phone":        func(p *Profile) { p.Phone = "12" },
		"javascript site":  func(p *Profile) { p.Website = "javascript:alert(1)" },
		"too long address": func(p *Profile) { p.Address = string(make([]byte, 501)) },
	} {
		p := valid()
		mutate(&p)
		if p.Normalise() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	p := Profile{Name: "PT Minimal"}
	if err := p.Normalise(); err != nil {
		t.Errorf("only the name is required: %v", err)
	}
}
