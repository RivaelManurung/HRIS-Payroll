package people

import "strings"

// MaskTail hides everything except the last keep runes.
func MaskTail(s string, keep int) string {
	r := []rune(s)
	if len(r) <= keep {
		return strings.Repeat("•", len(r))
	}
	return strings.Repeat("•", len(r)-keep) + string(r[len(r)-keep:])
}

// EscapeLike neutralises LIKE wildcards in user search terms.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
