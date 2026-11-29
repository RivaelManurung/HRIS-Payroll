package evidencepurge_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/infrastructure/dbmigrate"
	"sistem-payroll/backend/internal/infrastructure/evidencepurge"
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

type fixture struct {
	db      *sql.DB
	company string
	dir     string
	now     time.Time
}

func setup(t *testing.T) *fixture {
	db := scratchDB(t, "payroll_purge_test")
	files, err := dbmigrate.Load(migrationsDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbmigrate.Up(context.Background(), db, files); err != nil {
		t.Fatal(err)
	}
	f := &fixture{db: db, dir: t.TempDir(), now: time.Date(2031, 6, 1, 12, 0, 0, 0, time.UTC)}
	if err := db.QueryRow(`SELECT id::text FROM companies LIMIT 1`).Scan(&f.company); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) selfie(t *testing.T, name string, created time.Time, used bool) string {
	t.Helper()
	rel := filepath.Join(f.company, name+".jpg")
	abs := filepath.Join(f.dir, rel)
	os.MkdirAll(filepath.Dir(abs), 0o700)
	if err := os.WriteFile(abs, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	var usedAt interface{}
	if used {
		usedAt = created
	}
	var id string
	if err := f.db.QueryRow(`INSERT INTO attendance_selfies (company_id, employee_external_id, storage_path, content_type, size_bytes, created_at, used_at)
		VALUES ($1, 'EMP-1', $2, 'image/jpeg', 4, $3, $4) RETURNING id::text`, f.company, rel, created, usedAt).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) event(t *testing.T, age time.Duration, selfie string) string {
	t.Helper()
	var ref interface{}
	if selfie != "" {
		ref = selfie
	}
	var id string
	if err := f.db.QueryRow(`INSERT INTO attendance_events (company_id, employee_external_id, work_date, kind, result_code, server_time, latitude, longitude, accuracy_m,
			geofence_status, device_status, ip, user_agent, selfie_ref, flags)
		VALUES ($1, 'EMP-1', '2031-01-01', 'clock_in', 'OK', $2, -6.2, 106.8, 10, 'inside', 'off', '10.0.0.1', 'Firefox', $3::uuid, '{outside_geofence}') RETURNING id::text`,
		f.company, f.now.Add(-age), ref).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

const day = 24 * time.Hour

func (f *fixture) run(t *testing.T, apply bool) evidencepurge.Result {
	t.Helper()
	res, err := evidencepurge.Run(context.Background(), f.db, evidencepurge.Options{Apply: apply, StorageDir: f.dir, Now: f.now})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.CompanyID == f.company {
			return r
		}
	}
	t.Fatal("company missing from the report")
	return evidencepurge.Result{}
}

func (f *fixture) personal(t *testing.T, id string) (lat sql.NullFloat64, ip, ua sql.NullString, purged bool, flags string, result string) {
	t.Helper()
	var purgedAt sql.NullTime
	if err := f.db.QueryRow(`SELECT latitude, ip, user_agent, purged_at, array_to_string(flags, ','), result_code FROM attendance_events WHERE id = $1::uuid`, id).Scan(&lat, &ip, &ua, &purgedAt, &flags, &result); err != nil {
		t.Fatal(err)
	}
	return lat, ip, ua, purgedAt.Valid, flags, result
}

func TestDryRunReportsButChangesNothing(t *testing.T) {
	f := setup(t)
	s := f.selfie(t, "old", f.now.Add(-100*day), true)
	ev := f.event(t, 100*day, s)

	res := f.run(t, false)
	if res.RetentionDays != 90 || res.Events != 1 || res.Selfies != 1 || res.FilesRemoved != 0 {
		t.Errorf("report %+v", res)
	}
	if _, err := os.Stat(filepath.Join(f.dir, f.company, "old.jpg")); err != nil {
		t.Error("dry run must not delete files")
	}
	if lat, _, _, purged, _, _ := f.personal(t, ev); !lat.Valid || purged {
		t.Error("dry run must not touch rows")
	}
}

func TestApplyClearsOldEvidenceKeepsTheTrailAndIsIdempotent(t *testing.T) {
	f := setup(t)
	oldSelfie := f.selfie(t, "old", f.now.Add(-100*day), true)
	newSelfie := f.selfie(t, "new", f.now.Add(-10*day), true)
	orphan := f.selfie(t, "orphan", f.now.Add(-2*day), false)
	freshOrphan := f.selfie(t, "fresh-orphan", f.now.Add(-time.Hour), false)
	oldEv := f.event(t, 100*day, oldSelfie)
	newEv := f.event(t, 10*day, newSelfie)

	res := f.run(t, true)
	if res.Events != 1 || res.Selfies != 2 || res.FilesRemoved != 2 {
		t.Errorf("report %+v", res)
	}
	lat, ip, ua, purged, flags, result := f.personal(t, oldEv)
	if lat.Valid || ip.Valid || ua.Valid || !purged || flags != "outside_geofence" || result != "OK" {
		t.Errorf("the personal columns must be cleared and the outcome kept: %v %v %v %v %q %q", lat, ip, ua, purged, flags, result)
	}
	if lat, _, _, purged, _, _ := f.personal(t, newEv); !lat.Valid || purged {
		t.Error("evidence inside the retention window must stay")
	}
	for name, wantGone := range map[string]bool{"old.jpg": true, "orphan.jpg": true, "new.jpg": false, "fresh-orphan.jpg": false} {
		_, err := os.Stat(filepath.Join(f.dir, f.company, name))
		if gone := os.IsNotExist(err); gone != wantGone {
			t.Errorf("%s gone=%v want %v", name, gone, wantGone)
		}
	}
	var purgedRows int
	f.db.QueryRow(`SELECT COUNT(*) FROM attendance_selfies WHERE purged_at IS NOT NULL AND storage_path IS NULL AND id IN ($1::uuid, $2::uuid)`, oldSelfie, orphan).Scan(&purgedRows)
	if purgedRows != 2 {
		t.Errorf("purged selfie rows: %d", purgedRows)
	}
	_ = freshOrphan

	again := f.run(t, true)
	if again.Events != 0 || again.Selfies != 0 || again.FilesRemoved != 0 {
		t.Errorf("a second run must find nothing: %+v", again)
	}
	if _, err := f.db.Exec(`UPDATE attendance_events SET result_code = 'X'`); err == nil {
		t.Error("the append-only guard must be back after the purge")
	}
	if _, err := f.db.Exec(`TRUNCATE attendance_events`); err == nil {
		t.Error("truncate must stay blocked")
	}
}

func TestRetentionFollowsTheCompanySetting(t *testing.T) {
	f := setup(t)
	ev := f.event(t, 40*day, "")
	if res := f.run(t, true); res.Events != 0 {
		t.Fatalf("40 days is inside the default 90: %+v", res)
	}
	if _, err := f.db.Exec(`INSERT INTO company_settings (company_id, key, value) VALUES ($1, 'attendance.evidence_retention_days', '30')`, f.company); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, true)
	if res.RetentionDays != 30 || res.Events != 1 {
		t.Fatalf("%+v", res)
	}
	if lat, _, _, purged, _, _ := f.personal(t, ev); lat.Valid || !purged {
		t.Error("the row must be purged under the shorter retention")
	}
}

func TestMissingFileIsNotAnError(t *testing.T) {
	f := setup(t)
	s := f.selfie(t, "gone", f.now.Add(-100*day), true)
	f.event(t, 100*day, s)
	os.Remove(filepath.Join(f.dir, f.company, "gone.jpg"))
	if res := f.run(t, true); res.FilesRemoved != 0 || res.Selfies != 1 {
		t.Errorf("%+v", res)
	}
}

func TestPathsOutsideTheStorageFolderAreRefused(t *testing.T) {
	f := setup(t)
	s := f.selfie(t, "x", f.now.Add(-100*day), true)
	f.db.Exec(`UPDATE attendance_selfies SET storage_path = '../../etc/passwd' WHERE id = $1::uuid`, s)
	f.event(t, 100*day, s)
	if _, err := evidencepurge.Run(context.Background(), f.db, evidencepurge.Options{Apply: true, StorageDir: f.dir, Now: f.now}); err == nil {
		t.Fatal("must refuse")
	}
	var purged int
	f.db.QueryRow(`SELECT COUNT(*) FROM attendance_events WHERE purged_at IS NOT NULL`).Scan(&purged)
	if purged != 0 {
		t.Error("a failed run rolls everything back")
	}
	if _, err := f.db.Exec(`UPDATE attendance_events SET result_code = 'X'`); err == nil {
		t.Error("a failed run must leave the guard in place")
	}
}
