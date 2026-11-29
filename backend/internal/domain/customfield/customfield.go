package customfield

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Type string

const (
	Text    Type = "text"
	Number  Type = "number"
	Date    Type = "date"
	Select  Type = "select"
	Boolean Type = "boolean"
)

type Definition struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Type      Type     `json:"field_type"`
	Options   []string `json:"options"`
	Required  bool     `json:"is_required"`
	Sensitive bool     `json:"is_sensitive"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,39}$`)

// Reserved keys belong to the standard profile and cannot be redefined as custom fields.
var reserved = map[string]bool{
	"nik": true, "kk_number": true, "gender": true, "birth_date": true, "birth_place": true, "phone": true, "address": true,
	"religion": true, "marital_status": true, "npwp": true, "name": true, "email": true,
}

const maxText = 500

func ValidateDefinition(d Definition) error {
	if !keyPattern.MatchString(d.Key) {
		return errors.New("Kunci field harus huruf kecil, angka, atau garis bawah (2-40 karakter, diawali huruf)")
	}
	if reserved[d.Key] {
		return errors.New("Kunci field sudah dipakai oleh data standar")
	}
	if strings.TrimSpace(d.Label) == "" || len(d.Label) > 100 {
		return errors.New("Label field wajib diisi (maksimal 100 karakter)")
	}
	switch d.Type {
	case Text, Number, Date, Boolean:
	case Select:
		if len(d.Options) == 0 {
			return errors.New("Field pilihan wajib memiliki opsi")
		}
		seen := map[string]bool{}
		for _, o := range d.Options {
			o = strings.TrimSpace(o)
			if o == "" || seen[o] {
				return errors.New("Opsi tidak boleh kosong atau ganda")
			}
			seen[o] = true
		}
	default:
		return errors.New("Jenis field tidak dikenal")
	}
	return nil
}

// ValidateValue returns the canonical value, or nil for an empty optional value.
func ValidateValue(d Definition, raw interface{}) (interface{}, error) {
	empty := raw == nil
	if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
		empty = true
	}
	if empty {
		if d.Required {
			return nil, fmt.Errorf("%s wajib diisi", d.Label)
		}
		return nil, nil
	}
	switch d.Type {
	case Text:
		s, ok := raw.(string)
		if !ok || len(s) > maxText {
			return nil, fmt.Errorf("%s harus teks maksimal %d karakter", d.Label, maxText)
		}
		return strings.TrimSpace(s), nil
	case Number:
		n, ok := raw.(float64)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa angka", d.Label)
		}
		return n, nil
	case Date:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa tanggal", d.Label)
		}
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return nil, fmt.Errorf("%s harus berformat tahun-bulan-tanggal", d.Label)
		}
		return s, nil
	case Select:
		s, ok := raw.(string)
		if ok {
			for _, o := range d.Options {
				if o == s {
					return s, nil
				}
			}
		}
		return nil, fmt.Errorf("%s harus salah satu opsi yang tersedia", d.Label)
	case Boolean:
		b, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("%s harus ya atau tidak", d.Label)
		}
		return b, nil
	}
	return nil, errors.New("jenis field tidak dikenal")
}
