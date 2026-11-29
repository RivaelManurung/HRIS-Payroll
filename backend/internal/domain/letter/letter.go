package letter

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var placeholder = regexp.MustCompile(`\{\{\s*([a-z_]+)\s*\}\}`)

// Render fills {{name}} placeholders and refuses unknown ones, so a typo in a template never reaches a candidate.
func Render(template string, vars map[string]string) (string, error) {
	var unknown []string
	out := placeholder.ReplaceAllStringFunc(template, func(m string) string {
		key := placeholder.FindStringSubmatch(m)[1]
		v, ok := vars[key]
		if !ok {
			unknown = append(unknown, key)
			return m
		}
		return v
	})
	if len(unknown) > 0 {
		return "", fmt.Errorf("Placeholder tidak dikenal: %s", strings.Join(unknown, ", "))
	}
	return out, nil
}

var months = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func LongDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

func Rupiah(n int64) string {
	s := fmt.Sprintf("%d", n)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return "Rp " + strings.Join(parts, ".")
}

var ones = []string{"", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan", "sepuluh", "sebelas"}

func below1000(n int64) string {
	switch {
	case n < 12:
		return ones[n]
	case n < 20:
		return ones[n-10] + " belas"
	case n < 100:
		return strings.TrimSpace(ones[n/10] + " puluh " + ones[n%10])
	case n < 200:
		return strings.TrimSpace("seratus " + below1000(n-100))
	}
	return strings.TrimSpace(ones[n/100] + " ratus " + below1000(n%100))
}

// Terbilang spells a whole number in Indonesian, as an amount in words is customary in offer letters.
func Terbilang(n int64) string {
	if n == 0 {
		return "nol"
	}
	units := []struct {
		size int64
		name string
	}{{1_000_000_000, "miliar"}, {1_000_000, "juta"}, {1_000, "ribu"}}
	var parts []string
	for _, u := range units {
		q := n / u.size
		n %= u.size
		if q == 0 {
			continue
		}
		if u.name == "ribu" && q == 1 {
			parts = append(parts, "seribu")
		} else {
			parts = append(parts, below1000(q)+" "+u.name)
		}
	}
	if n > 0 {
		parts = append(parts, below1000(n))
	}
	return strings.Join(parts, " ")
}
