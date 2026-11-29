// Package evidencepurge enforces the retention period of attendance evidence: selfie files are deleted and position, IP
// address and browser columns are cleared on old attendance_events. The event rows and their outcomes stay as the trail.
package evidencepurge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/settings"
)

const (
	retentionKey = "attendance.evidence_retention_days"
	// unusedSelfieGrace is how long an uploaded selfie that no clock ever claimed is kept; it is useless after minutes.
	unusedSelfieGrace = 24 * time.Hour
)

type Options struct {
	// Apply writes the changes; the default only reports them.
	Apply bool
	// StorageDir is the root the selfie paths are relative to.
	StorageDir string
	// Now is the reference time; zero means time.Now.
	Now time.Time
}

type Result struct {
	CompanyID     string
	RetentionDays int
	Events        int
	Selfies       int
	FilesRemoved  int
}

// Run purges every company in one transaction, so a failure leaves all of them untouched, and is safe to repeat.
func Run(ctx context.Context, db *sql.DB, opts Options) ([]Result, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	companies, err := companyRetention(ctx, tx)
	if err != nil {
		return nil, err
	}
	if opts.Apply {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE attendance_events DISABLE TRIGGER attendance_events_guard`); err != nil {
			return nil, fmt.Errorf("lift append-only guard: %w", err)
		}
	}
	var results []Result
	for _, c := range companies {
		res, err := purgeCompany(ctx, tx, c, now, opts)
		if err != nil {
			return nil, fmt.Errorf("company %s: %w", c.id, err)
		}
		results = append(results, res)
	}
	if opts.Apply {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE attendance_events ENABLE TRIGGER attendance_events_guard`); err != nil {
			return nil, err
		}
		return results, tx.Commit()
	}
	return results, nil
}

type company struct {
	id   string
	days int
}

func companyRetention(ctx context.Context, tx *sql.Tx) ([]company, error) {
	rows, err := tx.QueryContext(ctx, `SELECT c.id::text, s.value FROM companies c
		LEFT JOIN company_settings s ON s.company_id = c.id AND s.key = $1 ORDER BY c.id`, retentionKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []company
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		stored := map[string]any{}
		if len(raw) > 0 {
			stored[retentionKey] = jsonValue(raw)
		}
		days, _ := settings.Resolve(stored)[retentionKey].(int)
		out = append(out, company{id: id, days: days})
	}
	return out, rows.Err()
}

func purgeCompany(ctx context.Context, tx *sql.Tx, c company, now time.Time, opts Options) (Result, error) {
	res := Result{CompanyID: c.id, RetentionDays: c.days}
	cutoff := now.AddDate(0, 0, -c.days)

	rows, err := tx.QueryContext(ctx, `SELECT id::text, storage_path FROM attendance_selfies
		WHERE company_id = $1 AND purged_at IS NULL
		  AND (id IN (SELECT selfie_ref FROM attendance_events WHERE company_id = $1 AND server_time < $2 AND selfie_ref IS NOT NULL)
		       OR (used_at IS NULL AND created_at < $3))`, c.id, cutoff, now.Add(-unusedSelfieGrace))
	if err != nil {
		return res, err
	}
	type selfie struct{ id, path string }
	var selfies []selfie
	for rows.Next() {
		var s selfie
		var path sql.NullString
		if err := rows.Scan(&s.id, &path); err != nil {
			rows.Close()
			return res, err
		}
		s.path = path.String
		selfies = append(selfies, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	res.Selfies = len(selfies)

	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance_events WHERE company_id = $1 AND purged_at IS NULL AND server_time < $2`, c.id, cutoff).Scan(&res.Events); err != nil {
		return res, err
	}
	if !opts.Apply {
		return res, nil
	}
	for _, s := range selfies {
		removed, err := removeFile(opts.StorageDir, s.path)
		if err != nil {
			return res, err
		}
		if removed {
			res.FilesRemoved++
		}
		if _, err := tx.ExecContext(ctx, `UPDATE attendance_selfies SET storage_path = NULL, purged_at = $2 WHERE id = $1::uuid`, s.id, now); err != nil {
			return res, err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE attendance_events SET latitude = NULL, longitude = NULL, accuracy_m = NULL, ip = NULL, user_agent = NULL, purged_at = $3
		WHERE company_id = $1 AND purged_at IS NULL AND server_time < $2`, c.id, cutoff, now)
	return res, err
}

// removeFile deletes one selfie and treats a missing file as already done, which keeps a repeated run idempotent.
func removeFile(root, rel string) (bool, error) {
	if rel == "" {
		return false, nil
	}
	abs := filepath.Join(root, rel)
	if !strings.HasPrefix(filepath.Clean(abs), filepath.Clean(root)+string(os.PathSeparator)) {
		return false, fmt.Errorf("refusing to delete outside the storage folder: %q", rel)
	}
	if err := os.Remove(abs); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
