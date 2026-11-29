// Package dbmigrate applies the SQL files in backend/migrations in order and records each one in
// schema_migrations together with a checksum, so an applied file that is edited later is detected.
package dbmigrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// advisoryLockKey serialises concurrent runners (two deploys starting at once).
const advisoryLockKey = 7261990042

const ensureTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    text PRIMARY KEY,
	checksum   text NOT NULL,
	applied_at timestamptz NOT NULL DEFAULT now()
)`

type File struct {
	Version  string
	Path     string
	Checksum string
	sql      string
}

type Status struct {
	Version   string
	State     string // "applied", "pending", "changed", "missing"
	AppliedAt time.Time
}

// Load reads *.sql files from dir, sorted by name.
func Load(dir string) ([]File, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	files := make([]File, 0, len(paths))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(raw)
		files = append(files, File{
			Version:  strings.TrimSuffix(filepath.Base(p), ".sql"),
			Path:     p,
			Checksum: hex.EncodeToString(sum[:]),
			sql:      string(raw),
		})
	}
	return files, nil
}

type applied struct {
	checksum string
	at       time.Time
}

func loadApplied(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]applied, error) {
	rows, err := q.QueryContext(ctx, `SELECT version, checksum, applied_at FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]applied{}
	for rows.Next() {
		var v string
		var a applied
		if err := rows.Scan(&v, &a.checksum, &a.at); err != nil {
			return nil, err
		}
		out[v] = a
	}
	return out, rows.Err()
}

// withLock runs fn on a dedicated connection holding the advisory lock.
func withLock(ctx context.Context, db *sql.DB, fn func(*sql.Conn) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, advisoryLockKey); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, advisoryLockKey)
	if _, err := conn.ExecContext(ctx, ensureTable); err != nil {
		return err
	}
	return fn(conn)
}

// Statuses compares files on disk with the ledger.
func Statuses(ctx context.Context, db *sql.DB, files []File) ([]Status, error) {
	var out []Status
	err := withLock(ctx, db, func(c *sql.Conn) error {
		done, err := loadApplied(ctx, c)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, f := range files {
			seen[f.Version] = true
			a, ok := done[f.Version]
			switch {
			case !ok:
				out = append(out, Status{Version: f.Version, State: "pending"})
			case a.checksum != f.Checksum:
				out = append(out, Status{Version: f.Version, State: "changed", AppliedAt: a.at})
			default:
				out = append(out, Status{Version: f.Version, State: "applied", AppliedAt: a.at})
			}
		}
		for v, a := range done {
			if !seen[v] {
				out = append(out, Status{Version: v, State: "missing", AppliedAt: a.at})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
		return nil
	})
	return out, err
}

// Up applies every pending file, each in its own transaction. It fails before running anything when
// an already applied file no longer matches its recorded checksum. It returns the versions applied.
func Up(ctx context.Context, db *sql.DB, files []File) ([]string, error) {
	var ran []string
	err := withLock(ctx, db, func(c *sql.Conn) error {
		done, err := loadApplied(ctx, c)
		if err != nil {
			return err
		}
		for _, f := range files {
			if a, ok := done[f.Version]; ok && a.checksum != f.Checksum {
				return fmt.Errorf("migrasi %s sudah diterapkan tetapi isi berkasnya berubah (checksum tercatat %.12s, sekarang %.12s); jangan ubah migrasi yang sudah diterapkan, buat migrasi baru", f.Version, a.checksum, f.Checksum)
			}
		}
		for _, f := range files {
			if _, ok := done[f.Version]; ok {
				continue
			}
			if err := applyOne(ctx, c, f); err != nil {
				return fmt.Errorf("migrasi %s gagal dan dibatalkan: %w", f.Version, err)
			}
			ran = append(ran, f.Version)
		}
		return nil
	})
	return ran, err
}

func applyOne(ctx context.Context, c *sql.Conn, f File) error {
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, f.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`, f.Version, f.Checksum); err != nil {
		return err
	}
	return tx.Commit()
}

// Baseline records every file as applied without running it, for a database that was built by hand.
// Files already recorded are left untouched. It returns the versions it recorded.
func Baseline(ctx context.Context, db *sql.DB, files []File) ([]string, error) {
	var marked []string
	err := withLock(ctx, db, func(c *sql.Conn) error {
		done, err := loadApplied(ctx, c)
		if err != nil {
			return err
		}
		for _, f := range files {
			if _, ok := done[f.Version]; ok {
				continue
			}
			if _, err := c.ExecContext(ctx, `INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`, f.Version, f.Checksum); err != nil {
				return err
			}
			marked = append(marked, f.Version)
		}
		return nil
	})
	return marked, err
}
