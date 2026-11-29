package candidate

import (
	"bytes"
	"errors"
	"net/url"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/identity"
)

const (
	MaxDocumentBytes = 5 << 20
	MaxSalary        = 999_999_999_999
)

// Input holds what a recruiter records about a candidate. Only name and email are required.
type Input struct {
	Name            string
	Email           string
	Phone           string
	Gender          string
	BirthDate       string
	City            string
	EducationLevel  string
	Institution     string
	Major           string
	CurrentCompany  string
	CurrentTitle    string
	YearsExperience int
	ExpectedSalary  int64
	NoticeDays      int
	Skills          string
	LinkedIn        string
	Portfolio       string
	Source          string
	Notes           string
}

func trim(s *string) { *s = strings.TrimSpace(*s) }

func httpURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Normalise trims text, lower-cases the email, puts the phone in canonical form and rejects out-of-range values.
func (in *Input) Normalise() error {
	for _, f := range []*string{&in.Name, &in.Email, &in.Phone, &in.Gender, &in.BirthDate, &in.City, &in.EducationLevel, &in.Institution, &in.Major,
		&in.CurrentCompany, &in.CurrentTitle, &in.Skills, &in.LinkedIn, &in.Portfolio, &in.Source, &in.Notes} {
		trim(f)
	}
	if in.Name == "" || len(in.Name) > 255 {
		return errors.New("Nama kandidat wajib diisi (maksimal 255 karakter)")
	}
	in.Email = strings.ToLower(in.Email)
	if !strings.Contains(in.Email, "@") || strings.ContainsAny(in.Email, " ") || len(in.Email) > 255 {
		return errors.New("Email kandidat tidak valid")
	}
	if in.Phone != "" {
		p, err := identity.NormalizePhone(in.Phone)
		if err != nil {
			return err
		}
		in.Phone = p
	}
	if in.Gender != "" && !identity.ValidGender(in.Gender) {
		return errors.New("Jenis kelamin tidak valid")
	}
	if in.EducationLevel != "" && !identity.ValidEducation(in.EducationLevel) {
		return errors.New("Jenjang pendidikan tidak valid")
	}
	if in.BirthDate != "" {
		d, err := time.Parse("2006-01-02", in.BirthDate)
		if err != nil {
			return errors.New("Tanggal lahir tidak valid")
		}
		if err := identity.ValidateBirthDate(d, time.Now()); err != nil {
			return err
		}
	}
	if in.YearsExperience < 0 || in.YearsExperience > 60 {
		return errors.New("Pengalaman kerja harus 0 sampai 60 tahun")
	}
	if in.ExpectedSalary < 0 || in.ExpectedSalary > MaxSalary {
		return errors.New("Ekspektasi gaji tidak valid")
	}
	if in.NoticeDays < 0 || in.NoticeDays > 365 {
		return errors.New("Masa pemberitahuan harus 0 sampai 365 hari")
	}
	for _, link := range []string{in.LinkedIn, in.Portfolio} {
		if link != "" && (!httpURL(link) || len(link) > 300) {
			return errors.New("Tautan harus diawali http:// atau https://")
		}
	}
	for _, long := range []struct {
		v string
		n int
	}{{in.City, 100}, {in.Institution, 150}, {in.Major, 150}, {in.CurrentCompany, 150}, {in.CurrentTitle, 150}, {in.Source, 100}, {in.Skills, 1000}, {in.Notes, 4000}} {
		if len(long.v) > long.n {
			return errors.New("Ada isian yang terlalu panjang")
		}
	}
	return nil
}

var documentKinds = map[string]bool{"cv": true, "portfolio": true, "other": true}

var magic = map[string][][]byte{
	"application/pdf": {[]byte("%PDF")},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": {[]byte("PK")},
	"application/msword": {{0xD0, 0xCF, 0x11, 0xE0}},
	"image/png":          {{0x89, 'P', 'N', 'G'}},
	"image/jpeg":         {{0xFF, 0xD8, 0xFF}},
}

// ValidateDocument allows PDF, Word and image files whose content matches the declared type, up to MaxDocumentBytes.
func ValidateDocument(kind, contentType, filename string, data []byte) error {
	if !documentKinds[kind] {
		return errors.New("Jenis berkas tidak dikenal")
	}
	if strings.TrimSpace(filename) == "" || len(filename) > 200 {
		return errors.New("Nama berkas wajib diisi")
	}
	if len(data) == 0 || len(data) > MaxDocumentBytes {
		return errors.New("Ukuran berkas maksimal 5 MB")
	}
	prefixes, ok := magic[contentType]
	if !ok {
		return errors.New("Berkas harus berupa PDF, Word, PNG, atau JPG")
	}
	for _, p := range prefixes {
		if bytes.HasPrefix(data, p) {
			return nil
		}
	}
	return errors.New("Isi berkas tidak sesuai dengan jenisnya")
}
