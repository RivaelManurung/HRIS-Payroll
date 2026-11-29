package org

import "strings"

// WouldCreateCycle reports whether making newParent the parent of id would loop the hierarchy.
func WouldCreateCycle(parents map[string]string, id, newParent string) bool {
	for cur, hops := newParent, 0; cur != ""; hops++ {
		if cur == id {
			return true
		}
		if hops > len(parents) {
			return true
		}
		cur = parents[cur]
	}
	return false
}

func NormalizeCode(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}
