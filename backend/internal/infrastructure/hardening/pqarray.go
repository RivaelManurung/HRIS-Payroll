package hardening

import "github.com/lib/pq"

func pqStringArray(s []string) any { return pq.Array(s) }
