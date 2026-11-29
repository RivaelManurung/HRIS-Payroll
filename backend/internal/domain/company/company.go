package company

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"sistem-payroll/backend/internal/domain/identity"
)

// Profile is how the company presents itself on letters and documents.
type Profile struct {
	Name      string
	LegalName string
	Address   string
	City      string
	Phone     string
	Email     string
	NPWP      string
	Website   string
}

var nonDigits = regexp.MustCompile(`\D`)

func (p *Profile) Normalise() error {
	for _, f := range []*string{&p.Name, &p.LegalName, &p.Address, &p.City, &p.Phone, &p.Email, &p.NPWP, &p.Website} {
		*f = strings.TrimSpace(*f)
	}
	if p.Name == "" || len(p.Name) > 150 {
		return errors.New("Nama perusahaan wajib diisi (maksimal 150 karakter)")
	}
	if len(p.LegalName) > 200 || len(p.Address) > 500 || len(p.City) > 100 {
		return errors.New("Ada isian yang terlalu panjang")
	}
	p.Email = strings.ToLower(p.Email)
	if p.Email != "" && (!strings.Contains(p.Email, "@") || strings.ContainsAny(p.Email, " ") || len(p.Email) > 255) {
		return errors.New("Email perusahaan tidak valid")
	}
	if p.Phone != "" {
		n, err := identity.NormalizePhone(p.Phone)
		if err != nil {
			return err
		}
		p.Phone = n
	}
	if p.NPWP != "" {
		d := nonDigits.ReplaceAllString(p.NPWP, "")
		if len(d) != 15 && len(d) != 16 {
			return errors.New("NPWP harus 15 atau 16 digit")
		}
		p.NPWP = d
	}
	if p.Website != "" {
		u, err := url.Parse(p.Website)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("Situs web harus diawali http:// atau https://")
		}
	}
	return nil
}
