// Package hardening finds accounts that still use a well-known password and switches off the seeded demo accounts.
package hardening

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// WeakPasswords are matched against active users' hashes at startup (production) and by harden-production.
var WeakPasswords = []string{"password", "password123"}

// DemoEmails are the accounts created by migrations/002_seed_data.sql.
var DemoEmails = []string{
	"admin@payroll.com", "hr@payroll.com", "finance@payroll.com",
	"supervisor@payroll.com", "employee@payroll.com", "joko@payroll.com",
}

type WeakUser struct {
	ID    string
	Email string
}

// FindWeakPasswordUsers returns active users whose bcrypt hash matches a password in WeakPasswords.
func FindWeakPasswordUsers(ctx context.Context, db *sql.DB) ([]WeakUser, error) {
	rows, err := db.QueryContext(ctx, `SELECT id::text, email, password_hash FROM users WHERE is_active = TRUE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeakUser
	// Seeded users share one hash; cache the verdict so each distinct hash is checked once.
	verdict := map[string]bool{}
	for rows.Next() {
		var u WeakUser
		var hash string
		if err := rows.Scan(&u.ID, &u.Email, &hash); err != nil {
			return nil, err
		}
		weak, seen := verdict[hash]
		if !seen {
			weak = matchesWeak(hash)
			verdict[hash] = weak
		}
		if weak {
			out = append(out, u)
		}
	}
	return out, rows.Err()
}

func matchesWeak(hash string) bool {
	for _, p := range WeakPasswords {
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil {
			return true
		}
	}
	return false
}

// DisableDemoAccounts deactivates the known demo accounts that still carry a weak password and ends their
// sessions (tokens issued before password_changed_at are rejected). Unless force is set it refuses to
// leave the system without any other active user. It returns the emails it disabled.
func DisableDemoAccounts(ctx context.Context, db *sql.DB, force bool) ([]string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT id::text, email, password_hash FROM users WHERE is_active = TRUE AND lower(email) = ANY($1) FOR UPDATE`, pqStringArray(DemoEmails))
	if err != nil {
		return nil, err
	}
	type target struct{ id, email string }
	var targets []target
	for rows.Next() {
		var t target
		var hash string
		if err := rows.Scan(&t.id, &t.email, &hash); err != nil {
			rows.Close()
			return nil, err
		}
		if matchesWeak(hash) {
			targets = append(targets, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, nil
	}

	ids := make([]string, len(targets))
	for i, t := range targets {
		ids[i] = t.id
	}
	var remaining int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_active = TRUE AND id::text <> ALL($1)`, pqStringArray(ids)).Scan(&remaining); err != nil {
		return nil, err
	}
	if remaining == 0 && !force {
		return nil, errors.New("tidak ada pengguna aktif lain selain akun demo; buat akun admin sungguhan dulu (atau pakai -force)")
	}

	emails := make([]string, len(targets))
	for i, t := range targets {
		emails[i] = t.email
		if _, err := tx.ExecContext(ctx, `UPDATE users SET is_active = FALSE, password_changed_at = date_trunc('second', NOW()), updated_at = NOW() WHERE id::text = $1`, t.id); err != nil {
			return nil, err
		}
		changes, _ := json.Marshal(map[string]string{"reason": "harden-production", "email": t.email})
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (id, user_id, action, entity_type, entity_id, changes_json) VALUES (uuid_generate_v4(), $1::uuid, 'DEMO_ACCOUNT_DISABLED', 'User', $1::text, $2)`, t.id, changes); err != nil {
			return nil, fmt.Errorf("catatan audit: %w", err)
		}
	}
	return emails, tx.Commit()
}
