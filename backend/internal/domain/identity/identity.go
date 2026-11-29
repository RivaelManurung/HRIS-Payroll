package identity

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	nikPattern    = regexp.MustCompile(`^\d{16}$`)
	postalPattern = regexp.MustCompile(`^\d{5}$`)
	phoneDigits   = regexp.MustCompile(`\D`)
)

const minWorkingAge = 15

func ValidateNIK(nik string) error {
	if !nikPattern.MatchString(nik) || strings.Trim(nik, "0") == "" {
		return errors.New("NIK harus 16 digit angka")
	}
	return nil
}

// NormalizePhone converts 08.., +62.. and 62.. into the canonical 62.. form.
func NormalizePhone(raw string) (string, error) {
	digits := phoneDigits.ReplaceAllString(raw, "")
	switch {
	case strings.HasPrefix(digits, "62"):
	case strings.HasPrefix(digits, "0"):
		digits = "62" + digits[1:]
	default:
		return "", errors.New("Nomor telepon harus diawali 0, 62, atau +62")
	}
	if len(digits) < 10 || len(digits) > 15 {
		return "", errors.New("Panjang nomor telepon tidak valid")
	}
	return digits, nil
}

func in(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

var (
	Genders    = []string{"male", "female"}
	Religions  = []string{"islam", "kristen", "katolik", "hindu", "buddha", "konghucu", "lainnya"}
	Maritals   = []string{"single", "married", "divorced", "widowed"}
	Educations = []string{"sd", "smp", "sma", "d3", "s1", "s2", "s3"}
)

func ValidGender(v string) bool     { return in(Genders, v) }
func ValidReligion(v string) bool   { return in(Religions, v) }
func ValidMarital(v string) bool    { return in(Maritals, v) }
func ValidEducation(v string) bool  { return in(Educations, v) }
func ValidPostalCode(v string) bool { return postalPattern.MatchString(v) }

func ValidateBirthDate(birth, now time.Time) error {
	if birth.After(now) {
		return errors.New("Tanggal lahir tidak boleh di masa depan")
	}
	if birth.After(now.AddDate(-minWorkingAge, 0, 0)) {
		return errors.New("Usia karyawan minimal 15 tahun")
	}
	if birth.Before(now.AddDate(-100, 0, 0)) {
		return errors.New("Tanggal lahir tidak masuk akal")
	}
	return nil
}
