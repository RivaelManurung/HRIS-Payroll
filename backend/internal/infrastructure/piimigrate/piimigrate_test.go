package piimigrate_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/infrastructure/dbmigrate"
	"sistem-payroll/backend/internal/infrastructure/piimigrate"
	"sistem-payroll/backend/internal/infrastructure/security"
)

const migrationsDir = "../../../migrations"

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

func seeded(t *testing.T) (*sql.DB, string) {
	db := scratchDB(t, "payroll_pii_test")
	files, err := dbmigrate.Load(migrationsDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbmigrate.Up(context.Background(), db, files); err != nil {
		t.Fatal(err)
	}
	var company string
	if err := db.QueryRow(`SELECT id::text FROM companies LIMIT 1`).Scan(&company); err != nil {
		t.Fatal(err)
	}
	return db, company
}

func insertSnapshot(t *testing.T, db *sql.DB, company, ext string, npwp, bank interface{}) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO employee_snapshots (id, company_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active, npwp, bank_account_no)
		VALUES (uuid_generate_v4(), $1, $2, 'X', '2021-01-01', 'permanent', 'TK/0', TRUE, $3, $4)`, company, ext, npwp, bank); err != nil {
		t.Fatal(err)
	}
}

func value(t *testing.T, db *sql.DB, ext, col string) sql.NullString {
	t.Helper()
	var v sql.NullString
	if err := db.QueryRow(`SELECT `+col+` FROM employee_snapshots WHERE employee_external_id = $1`, ext).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func find(rs []piimigrate.Result, table, col string) piimigrate.Result {
	for _, r := range rs {
		if r.Table == table && r.Column == col {
			return r
		}
	}
	return piimigrate.Result{}
}

func TestDryRunCountsAndWritesNothing(t *testing.T) {
	db, company := seeded(t)
	already, _ := security.Encrypt("1234567890")
	insertSnapshot(t, db, company, "PII-1", "09.123.456.7-012.000", "1234567890")
	insertSnapshot(t, db, company, "PII-2", nil, already)
	insertSnapshot(t, db, company, "PII-3", "", "")

	rs, err := piimigrate.Run(context.Background(), db, piimigrate.Options{})
	if err != nil {
		t.Fatal(err)
	}
	bank := find(rs, "employee_snapshots", "bank_account_no")
	if bank.Plaintext != 1 || bank.Encrypted != 1 {
		t.Errorf("bank: want 1 plaintext, 1 encrypted; got %+v", bank)
	}
	if v := value(t, db, "PII-1", "bank_account_no"); v.String != "1234567890" {
		t.Errorf("dry-run must not write, bank is now %q", v.String)
	}
}

func TestApplyEncryptsOnceAndIsIdempotent(t *testing.T) {
	db, company := seeded(t)
	already, _ := security.Encrypt("1234567890")
	insertSnapshot(t, db, company, "PII-1", "09.123.456.7-012.000", "1234567890")
	insertSnapshot(t, db, company, "PII-2", nil, already)

	if _, err := piimigrate.Run(context.Background(), db, piimigrate.Options{Apply: true}); err != nil {
		t.Fatal(err)
	}
	bank := value(t, db, "PII-1", "bank_account_no").String
	if plain, err := security.Decrypt(bank); err != nil || plain != "1234567890" {
		t.Errorf("bank not encrypted correctly: %q (%v)", plain, err)
	}
	if plain, _ := security.Decrypt(value(t, db, "PII-1", "npwp").String); plain != "09.123.456.7-012.000" {
		t.Errorf("npwp round trip: %q", plain)
	}
	if got := value(t, db, "PII-2", "bank_account_no").String; got != already {
		t.Error("an already-encrypted value must be left byte-for-byte untouched")
	}
	if v := value(t, db, "PII-2", "npwp"); v.Valid {
		t.Error("NULL must stay NULL")
	}

	rs, err := piimigrate.Run(context.Background(), db, piimigrate.Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if again := value(t, db, "PII-1", "bank_account_no").String; again != bank {
		t.Error("a second run must not re-encrypt")
	}
	if find(rs, "employee_snapshots", "bank_account_no").Plaintext != 0 {
		t.Error("second run should find nothing left to encrypt")
	}
}

func TestApplyIsOneTransaction(t *testing.T) {
	db, company := seeded(t)
	insertSnapshot(t, db, company, "PII-1", "09.123.456.7-012.000", "1234567890")
	// Force a failure on the second column group by making the profile table unwritable.
	if _, err := db.Exec(`INSERT INTO employee_profiles (company_id, employee_external_id, nik_enc) VALUES ($1, 'PII-1', '3171000000000001')`, company); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE OR REPLACE FUNCTION pii_block() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'blocked'; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER pii_block BEFORE UPDATE ON employee_profiles FOR EACH ROW EXECUTE FUNCTION pii_block()`); err != nil {
		t.Fatal(err)
	}
	if _, err := piimigrate.Run(context.Background(), db, piimigrate.Options{Apply: true}); err == nil {
		t.Fatal("expected the run to fail")
	}
	if v := value(t, db, "PII-1", "bank_account_no"); v.String != "1234567890" {
		t.Errorf("a failed run must roll everything back, bank is %q", v.String)
	}
}

func TestApplyRefusesTheFallbackKeyInProduction(t *testing.T) {
	db, company := seeded(t)
	insertSnapshot(t, db, company, "PII-1", nil, "1234567890")
	_, err := piimigrate.Run(context.Background(), db, piimigrate.Options{Apply: true, Production: true})
	if err == nil {
		t.Fatal("must refuse the dev fallback key in production")
	}
	if v := value(t, db, "PII-1", "bank_account_no"); v.String != "1234567890" {
		t.Error("nothing may be written when refused")
	}
}

func TestLooksEncrypted(t *testing.T) {
	enc, _ := security.Encrypt("1")
	for in, want := range map[string]bool{enc: true, "1234567890": false, "": false, "09.123.456.7-012.000": false, strings.Repeat("ab", 10): false} {
		if got := security.LooksEncrypted(in); got != want {
			t.Errorf("LooksEncrypted(%q) = %v, want %v", in, got, want)
		}
	}
}
