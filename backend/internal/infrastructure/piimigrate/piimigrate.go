// Package piimigrate encrypts PII rows that predate encrypted writes (SEC-16). It is a one-off operator tool,
// run through `cmd/migrate encrypt-legacy-pii`.
package piimigrate

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"sistem-payroll/backend/internal/infrastructure/security"
)

// Column is a text column whose write path already goes through security.Encrypt.
type Column struct{ Table, Column string }

// Columns lists every PII column covered; identifiers are constants because they are interpolated into SQL.
var Columns = []Column{
	{"employee_snapshots", "bank_account_no"},
	{"employee_snapshots", "npwp"},
	{"employee_profiles", "nik_enc"},
	{"employee_profiles", "kk_enc"},
}

type Options struct {
	// Apply writes the changes; the default is a read-only report.
	Apply bool
	// Production makes Apply refuse the built-in development key.
	Production bool
}

type Result struct {
	Table, Column string
	// Plaintext rows were (or, in a dry run, would be) encrypted.
	Plaintext int
	// Encrypted rows already have the ciphertext format and are skipped.
	Encrypted int
	// Undecryptable is the subset of Encrypted that the current key cannot open; they are never touched.
	Undecryptable int
}

var ErrFallbackKey = errors.New("DATA_ENCRYPTION_KEY belum diatur: kunci cadangan pengembangan tidak boleh dipakai di production")

// Run reports per column, and with Options.Apply encrypts every plaintext value in one transaction.
func Run(ctx context.Context, db *sql.DB, opts Options) ([]Result, error) {
	if opts.Apply && opts.Production && bytes.Equal(security.EncryptionKey, []byte(security.DevFallbackKey)) {
		return nil, ErrFallbackKey
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	results := make([]Result, 0, len(Columns))
	for _, c := range Columns {
		r, err := processColumn(ctx, tx, c, opts.Apply)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", c.Table, c.Column, err)
		}
		results = append(results, r)
	}
	if !opts.Apply {
		return results, nil
	}
	return results, tx.Commit()
}

type stored struct{ ctid, value string }

func processColumn(ctx context.Context, tx *sql.Tx, c Column, apply bool) (Result, error) {
	res := Result{Table: c.Table, Column: c.Column}
	query := fmt.Sprintf(`SELECT ctid::text, %[2]s FROM %[1]s WHERE %[2]s IS NOT NULL AND %[2]s <> ''`, c.Table, c.Column)
	if apply {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return res, err
	}
	var plain []stored
	for rows.Next() {
		var s stored
		if err := rows.Scan(&s.ctid, &s.value); err != nil {
			rows.Close()
			return res, err
		}
		if security.LooksEncrypted(s.value) {
			res.Encrypted++
			if _, err := security.Decrypt(s.value); err != nil {
				res.Undecryptable++
			}
			continue
		}
		plain = append(plain, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	res.Plaintext = len(plain)
	if !apply {
		return res, nil
	}

	update := fmt.Sprintf(`UPDATE %[1]s SET %[2]s = $1 WHERE ctid = $2::tid AND %[2]s = $3`, c.Table, c.Column)
	for _, s := range plain {
		enc, err := security.Encrypt(s.value)
		if err != nil {
			return res, err
		}
		out, err := tx.ExecContext(ctx, update, enc, s.ctid, s.value)
		if err != nil {
			return res, err
		}
		if n, _ := out.RowsAffected(); n != 1 {
			return res, fmt.Errorf("baris %s berubah selama proses; ulangi", s.ctid)
		}
	}
	return res, nil
}
