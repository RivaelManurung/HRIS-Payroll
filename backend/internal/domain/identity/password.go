package identity

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"unicode"
)

const (
	MinPasswordFloor = 8
	// bcrypt ignores everything after 72 bytes, so a longer password would silently weaken.
	maxPasswordBytes = 72
)

var commonPasswords = map[string]bool{"password": true, "password123": true, "12345678": true, "qwerty123": true, "admin123": true}

// ValidatePassword enforces the company policy: a minimum length, at least one letter and one digit, and nothing guessable from the account's email.
func ValidatePassword(password, email string, minLength int) error {
	if minLength < MinPasswordFloor {
		minLength = MinPasswordFloor
	}
	switch {
	case len(password) > maxPasswordBytes:
		return errors.New("kata sandi maksimal 72 karakter")
	case len([]rune(password)) < minLength:
		return errors.New("kata sandi minimal " + itoa(minLength) + " karakter")
	case password != strings.TrimSpace(password):
		return errors.New("kata sandi tidak boleh diawali atau diakhiri spasi")
	case commonPasswords[strings.ToLower(password)]:
		return errors.New("kata sandi terlalu mudah ditebak")
	}
	var letter, digit bool
	for _, r := range password {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter || !digit {
		return errors.New("kata sandi harus memuat huruf dan angka")
	}
	if local := strings.ToLower(strings.SplitN(email, "@", 2)[0]); len(local) >= 4 && strings.Contains(strings.ToLower(password), local) {
		return errors.New("kata sandi tidak boleh memuat nama email")
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

const passwordAlphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GeneratePassword returns a random 14-character temporary password that always satisfies the policy.
func GeneratePassword() string {
	pick := func(set string) byte {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		return set[n.Int64()]
	}
	out := make([]byte, 14)
	for i := range out {
		out[i] = pick(passwordAlphabet)
	}
	out[0], out[1] = pick("abcdefghjkmnpqrstuvwxyz"), pick("23456789")
	return string(out)
}
