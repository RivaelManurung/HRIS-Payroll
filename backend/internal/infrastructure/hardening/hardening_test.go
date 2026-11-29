package hardening_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/dbmigrate"
	"sistem-payroll/backend/internal/infrastructure/hardening"
)

// seededDB builds a throwaway *_test database from the real migrations, so the shared payroll_test data is never touched.
func seededDB(t *testing.T) *sql.DB {
	t.Helper()
	const name = "payroll_hardening_test"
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
		t.Fatal(err)
	}
	db, err := sql.Open("postgres", strings.Replace(adminURL, "/postgres?", "/"+name+"?", 1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		admin.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`)
	})
	files, err := dbmigrate.Load("../../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbmigrate.Up(context.Background(), db, files); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSeededAccountsAreDetectedAsWeak(t *testing.T) {
	db := seededDB(t)
	weak, err := hardening.FindWeakPasswordUsers(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if len(weak) < 5 {
		t.Fatalf("expected the seeded demo users to be flagged, got %d", len(weak))
	}
}

func TestDisableDemoAccountsKeepsRealUsersAndEndsSessions(t *testing.T) {
	db := seededDB(t)
	ctx := context.Background()
	strong, _ := auth.HashPassword("Rahasia-Sungguhan-2026")
	if _, err := db.Exec(`UPDATE users SET password_hash = $1 WHERE email = 'admin@payroll.com'`, strong); err != nil {
		t.Fatal(err)
	}

	disabled, err := hardening.DisableDemoAccounts(ctx, db, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(disabled) != 5 {
		t.Fatalf("expected 5 demo accounts disabled, got %v", disabled)
	}
	var adminActive bool
	db.QueryRow(`SELECT is_active FROM users WHERE email = 'admin@payroll.com'`).Scan(&adminActive)
	if !adminActive {
		t.Error("admin with a changed password must stay active")
	}
	var stillActive, sessionsCut, audits int
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_active AND email <> 'admin@payroll.com'`).Scan(&stillActive)
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE NOT is_active AND password_changed_at IS NOT NULL`).Scan(&sessionsCut)
	db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DEMO_ACCOUNT_DISABLED'`).Scan(&audits)
	if stillActive != 0 || sessionsCut != 5 || audits != 5 {
		t.Errorf("active=%d sessionsCut=%d audits=%d", stillActive, sessionsCut, audits)
	}

	weak, _ := hardening.FindWeakPasswordUsers(ctx, db)
	if len(weak) != 0 {
		t.Errorf("no weak active users should remain: %v", weak)
	}
	again, err := hardening.DisableDemoAccounts(ctx, db, false)
	if err != nil || len(again) != 0 {
		t.Errorf("second run should be a no-op: %v %v", again, err)
	}
}

func TestDisableDemoAccountsRefusesToLockEveryoneOut(t *testing.T) {
	db := seededDB(t)
	db.Exec(`UPDATE users SET is_active = FALSE WHERE email NOT IN ('admin@payroll.com','hr@payroll.com')`)
	if _, err := hardening.DisableDemoAccounts(context.Background(), db, false); err == nil {
		t.Fatal("expected refusal when no other active user remains")
	}
	var active int
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_active`).Scan(&active)
	if active != 2 {
		t.Errorf("refusal must leave users untouched, active=%d", active)
	}
	if _, err := hardening.DisableDemoAccounts(context.Background(), db, true); err != nil {
		t.Errorf("-force should proceed: %v", err)
	}
}
