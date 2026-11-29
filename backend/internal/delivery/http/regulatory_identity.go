package http

import (
	"sistem-payroll/backend/internal/infrastructure/security"
)

// personIdentity holds the profile fields regulatory files need; empty means the profile does not have it.
type personIdentity struct {
	NIK       string
	BirthDate string // ISO date
}

// loadIdentities reads NIK (decrypted) and birth date for every profile of the company, keyed by employee id.
func loadIdentities(q execer, companyID string) (map[string]personIdentity, error) {
	rows, err := q.Query(`SELECT employee_external_id, COALESCE(nik_enc, ''), COALESCE(birth_date::text, '') FROM employee_profiles WHERE company_id = $1`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]personIdentity{}
	for rows.Next() {
		var ext, nikEnc, birth string
		if err := rows.Scan(&ext, &nikEnc, &birth); err != nil {
			return nil, err
		}
		out[ext] = personIdentity{NIK: security.Reveal(nikEnc), BirthDate: birth}
	}
	return out, rows.Err()
}
