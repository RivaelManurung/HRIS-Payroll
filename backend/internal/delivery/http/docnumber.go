package http

import (
	"database/sql"
)

const docKindA1 = "1721_A1"

// issueDocumentNumber returns the sequence number for subject, issuing the next one the first time. It must run
// inside the caller's transaction: the counter row is locked until commit, so numbers are unique and gap-free per
// company, kind and year, and asking again for the same subject returns the number already issued.
func issueDocumentNumber(tx execer, companyID, kind string, year int, subject, userID string) (int, error) {
	if _, err := tx.Exec(`INSERT INTO document_sequences (company_id, kind, year) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, companyID, kind, year); err != nil {
		return 0, err
	}
	var last int
	if err := tx.QueryRow(`SELECT last_value FROM document_sequences WHERE company_id = $1 AND kind = $2 AND year = $3 FOR UPDATE`, companyID, kind, year).Scan(&last); err != nil {
		return 0, err
	}
	var seq int
	err := tx.QueryRow(`SELECT seq FROM document_numbers WHERE company_id = $1 AND kind = $2 AND year = $3 AND subject = $4`, companyID, kind, year, subject).Scan(&seq)
	if err == nil {
		return seq, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	seq = last + 1
	if _, err := tx.Exec(`UPDATE document_sequences SET last_value = $4 WHERE company_id = $1 AND kind = $2 AND year = $3`, companyID, kind, year, seq); err != nil {
		return 0, err
	}
	var issuer interface{}
	if userID != "" {
		issuer = userID
	}
	_, err = tx.Exec(`INSERT INTO document_numbers (company_id, kind, year, subject, seq, issued_by) VALUES ($1, $2, $3, $4, $5, $6)`,
		companyID, kind, year, subject, seq, issuer)
	return seq, err
}
