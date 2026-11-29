package dbconn

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

func TestWithBusinessTimeZoneAddsOnlyWhenMissing(t *testing.T) {
	if got := WithBusinessTimeZone("postgres://u:p@h:5432/d?sslmode=disable"); !strings.Contains(got, "timezone=Asia%2FJakarta") {
		t.Errorf("url form: %s", got)
	}
	if got := WithBusinessTimeZone("postgres://u:p@h/d?timezone=UTC"); strings.Contains(got, "Jakarta") {
		t.Errorf("explicit timezone must win: %s", got)
	}
	if got := WithBusinessTimeZone("host=h dbname=d"); !strings.HasSuffix(got, "timezone=Asia/Jakarta") {
		t.Errorf("keyword form: %s", got)
	}
}

func TestPooledConnectionRunsInJakarta(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", WithBusinessTimeZone(url))
	if err != nil || db.Ping() != nil {
		t.Skip("database unavailable")
	}
	defer db.Close()
	var tz string
	if err := db.QueryRow(`SHOW timezone`).Scan(&tz); err != nil || tz != "Asia/Jakarta" {
		t.Errorf("timezone = %q, %v", tz, err)
	}
}
