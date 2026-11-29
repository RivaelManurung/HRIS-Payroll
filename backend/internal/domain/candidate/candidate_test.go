package candidate

import "testing"

func valid() Input {
	return Input{Name: "Sari Wulandari", Email: "Sari@Example.com", Phone: "0812-3456-7890", Gender: "female", City: "Bandung",
		EducationLevel: "s1", YearsExperience: 4, ExpectedSalary: 15000000, NoticeDays: 30, LinkedIn: "https://www.linkedin.com/in/sari"}
}

func TestNormalise(t *testing.T) {
	in := valid()
	if err := in.Normalise(); err != nil {
		t.Fatalf("valid input refused: %v", err)
	}
	if in.Email != "sari@example.com" {
		t.Errorf("email is stored lower-case: %q", in.Email)
	}
	if in.Phone != "6281234567890" {
		t.Errorf("phone is stored in the canonical 62 form: %q", in.Phone)
	}
}

func TestRejections(t *testing.T) {
	cases := map[string]func(*Input){
		"empty name":           func(i *Input) { i.Name = " " },
		"long name":            func(i *Input) { i.Name = string(make([]byte, 256)) },
		"email without at":     func(i *Input) { i.Email = "sari.example.com" },
		"bad phone":            func(i *Input) { i.Phone = "123" },
		"unknown gender":       func(i *Input) { i.Gender = "x" },
		"unknown education":    func(i *Input) { i.EducationLevel = "phd" },
		"negative experience":  func(i *Input) { i.YearsExperience = -1 },
		"absurd experience":    func(i *Input) { i.YearsExperience = 61 },
		"negative salary":      func(i *Input) { i.ExpectedSalary = -1 },
		"salary over ceiling":  func(i *Input) { i.ExpectedSalary = 1_000_000_000_000 },
		"notice over a year":   func(i *Input) { i.NoticeDays = 400 },
		"javascript url":       func(i *Input) { i.LinkedIn = "javascript:alert(1)" },
		"portfolio not http":   func(i *Input) { i.Portfolio = "ftp://x.com/a" },
		"birth date in future": func(i *Input) { i.BirthDate = "2999-01-01" },
		"birth date garbage":   func(i *Input) { i.BirthDate = "31/12/1990" },
	}
	for name, mutate := range cases {
		in := valid()
		mutate(&in)
		if in.Normalise() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestOptionalFieldsMayBeEmpty(t *testing.T) {
	in := Input{Name: "A", Email: "a@b.co"}
	if err := in.Normalise(); err != nil {
		t.Errorf("only name and email are required: %v", err)
	}
}

func TestDocumentRules(t *testing.T) {
	if err := ValidateDocument("cv", "application/pdf", "cv.pdf", []byte("%PDF-1.4 x")); err != nil {
		t.Errorf("a PDF CV must pass: %v", err)
	}
	if ValidateDocument("cv", "application/pdf", "cv.pdf", []byte("not a pdf")) == nil {
		t.Error("content that is not a PDF must be refused even with a pdf type")
	}
	if ValidateDocument("cv", "application/x-msdownload", "a.exe", []byte("MZ")) == nil {
		t.Error("executables are refused")
	}
	if ValidateDocument("other", "application/pdf", "x.pdf", []byte("%PDF")) != nil {
		t.Error("kind other is allowed")
	}
	if ValidateDocument("resume", "application/pdf", "x.pdf", []byte("%PDF")) == nil {
		t.Error("unknown kind is refused")
	}
	if ValidateDocument("cv", "application/pdf", "", []byte("%PDF")) == nil {
		t.Error("a file name is required")
	}
	big := append([]byte("%PDF"), make([]byte, MaxDocumentBytes)...)
	if ValidateDocument("cv", "application/pdf", "big.pdf", big) == nil {
		t.Error("files over the size limit are refused")
	}
}
