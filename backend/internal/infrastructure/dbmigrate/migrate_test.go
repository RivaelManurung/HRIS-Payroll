package dbmigrate_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/infrastructure/dbmigrate"
)

const migrationsDir = "../../../migrations"

// scratchDB creates an empty throwaway database and drops it afterwards. Only names ending in _test are ever created or dropped.
func scratchDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("scratch database name must end in _test")
	}
	adminURL := os.Getenv("TEST_ADMIN_DATABASE_URL")
	if adminURL == "" {
		adminURL = "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	}
	admin, err := sql.Open("postgres", adminURL)
	if err != nil || admin.Ping() != nil {
		t.Skip("admin database unavailable")
	}
	t.Cleanup(func() { admin.Close() })
	admin.Exec(`DROP DATABASE IF EXISTS ` + name)
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatalf("create scratch db: %v", err)
	}
	db, err := sql.Open("postgres", strings.Replace(adminURL, "/postgres?", "/"+name+"?", 1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		admin.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`)
	})
	return db
}

func TestCleanInstallRunsEveryMigrationAndIsIdempotent(t *testing.T) {
	db := scratchDB(t, "payroll_runner_test")
	ctx := context.Background()
	files, err := dbmigrate.Load(migrationsDir)
	if err != nil || len(files) < 51 {
		t.Fatalf("load: %v (%d files)", err, len(files))
	}

	ran, err := dbmigrate.Up(ctx, db, files)
	if err != nil {
		t.Fatalf("clean install failed: %v", err)
	}
	if len(ran) != len(files) {
		t.Fatalf("applied %d of %d", len(ran), len(files))
	}

	again, err := dbmigrate.Up(ctx, db, files)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run should be a no-op, got %v, %v", again, err)
	}

	for _, table := range []string{"users", "payroll_periods", "loans", "user_companies", "schema_migrations"} {
		var ok bool
		db.QueryRow(`SELECT to_regclass('public.' || $1) IS NOT NULL`, table).Scan(&ok)
		if !ok {
			t.Errorf("table %s missing after clean install", table)
		}
	}
	var users int
	db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	if users == 0 {
		t.Error("seed users missing")
	}
}

func TestChangedAppliedMigrationFailsHard(t *testing.T) {
	db := scratchDB(t, "payroll_runner2_test")
	ctx := context.Background()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("001_a.sql", `CREATE TABLE a (id int);`)
	write("002_b.sql", `CREATE TABLE b (id int);`)
	files, _ := dbmigrate.Load(dir)
	if _, err := dbmigrate.Up(ctx, db, files); err != nil {
		t.Fatal(err)
	}

	write("001_a.sql", `CREATE TABLE a (id int, extra int);`)
	write("003_c.sql", `CREATE TABLE c (id int);`)
	files, _ = dbmigrate.Load(dir)
	if _, err := dbmigrate.Up(ctx, db, files); err == nil || !strings.Contains(err.Error(), "001_a") {
		t.Fatalf("expected checksum failure naming 001_a, got %v", err)
	}
	var exists bool
	db.QueryRow(`SELECT to_regclass('public.c') IS NOT NULL`).Scan(&exists)
	if exists {
		t.Error("pending migration must not run when an applied file changed")
	}
	st, _ := dbmigrate.Statuses(ctx, db, files)
	if st[0].State != "changed" || st[2].State != "pending" {
		t.Errorf("unexpected status %+v", st)
	}
}

func TestFailedMigrationRollsBackItsOwnChanges(t *testing.T) {
	db := scratchDB(t, "payroll_runner3_test")
	ctx := context.Background()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "001_ok.sql"), []byte(`CREATE TABLE ok (id int);`), 0o600)
	os.WriteFile(filepath.Join(dir, "002_bad.sql"), []byte(`CREATE TABLE half (id int); SELECT 1/0;`), 0o600)
	files, _ := dbmigrate.Load(dir)
	ran, err := dbmigrate.Up(ctx, db, files)
	if err == nil || len(ran) != 1 {
		t.Fatalf("expected failure after 001, got %v %v", ran, err)
	}
	var half bool
	db.QueryRow(`SELECT to_regclass('public.half') IS NOT NULL`).Scan(&half)
	if half {
		t.Error("failed migration left partial changes")
	}
}

func TestBaselineRecordsWithoutRunning(t *testing.T) {
	db := scratchDB(t, "payroll_runner4_test")
	ctx := context.Background()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "001_x.sql"), []byte(`CREATE TABLE should_not_exist (id int);`), 0o600)
	files, _ := dbmigrate.Load(dir)
	marked, err := dbmigrate.Baseline(ctx, db, files)
	if err != nil || len(marked) != 1 {
		t.Fatalf("baseline: %v %v", marked, err)
	}
	var exists bool
	db.QueryRow(`SELECT to_regclass('public.should_not_exist') IS NOT NULL`).Scan(&exists)
	if exists {
		t.Error("baseline must not execute the file")
	}
	if ran, err := dbmigrate.Up(ctx, db, files); err != nil || len(ran) != 0 {
		t.Errorf("up after baseline should do nothing: %v %v", ran, err)
	}
}
