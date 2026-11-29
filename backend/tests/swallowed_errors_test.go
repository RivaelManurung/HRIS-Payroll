package tests

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/lib/pq"
	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
)

// failingDriver rejects every statement containing the armed fragment, the way a lost connection or a
// lock timeout would, so a handler that swallows the error shows up as a success response.
type failingDriver struct{ fragment *string }

func (d failingDriver) Open(name string) (driver.Conn, error) {
	c, err := (&pq.Driver{}).Open(name)
	if err != nil {
		return nil, err
	}
	return &failingConn{Conn: c, fragment: d.fragment}, nil
}

type failingConn struct {
	driver.Conn
	fragment *string
}

func (c *failingConn) armed(q string) bool {
	return *c.fragment != "" && strings.Contains(q, *c.fragment)
}

func (c *failingConn) Prepare(q string) (driver.Stmt, error) {
	if c.armed(q) {
		return nil, errors.New("injected failure")
	}
	return c.Conn.Prepare(q)
}

func (c *failingConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if c.armed(q) {
		return nil, errors.New("injected failure")
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

func (c *failingConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if c.armed(q) {
		return nil, errors.New("injected failure")
	}
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
}

func (c *failingConn) Begin() (driver.Tx, error) { return c.Conn.Begin() }

// failOn points the env's router at a connection pool that fails statements containing the returned fragment.
func failOn(t *testing.T, e *env) *string {
	t.Helper()
	fragment := new(string)
	name := "pq-failing-" + t.Name()
	sql.Register(name, failingDriver{fragment: fragment})
	db, err := sql.Open(name, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e.router = deliveryHttp.NewServer(db).SetupRouter()
	return fragment
}

func TestDashboardFailsInsteadOfShowingZeros(t *testing.T) {
	e := newEnv(t)
	fragment := failOn(t, e)
	if code, _ := e.call(hr, "GET", "/api/admin/dashboard/metrics", nil); code != http.StatusOK {
		t.Fatalf("baseline: want 200 got %d", code)
	}
	for _, f := range []string{"FROM job_postings", "FROM employment_contracts", "FROM attendance_records\n\t\tWHERE company_id = $1 AND work_date = CURRENT_DATE"} {
		*fragment = f
		if code, _ := e.call(hr, "GET", "/api/admin/dashboard/metrics", nil); code != http.StatusInternalServerError {
			t.Errorf("a failing read of %q must fail the dashboard, got %d", f, code)
		}
	}
}

func TestPasswordAttemptLimiterFailsClosed(t *testing.T) {
	e := newEnv(t)
	fragment := failOn(t, e)
	*fragment = "action = 'PASSWORD_CHANGE_FAILED'"
	code, _ := e.rawCall(e.tokenFor(otherEmp), "POST", "/api/account/password", map[string]string{"current_password": "Salah12345", "new_password": "Baru2026Aman"})
	if code != http.StatusInternalServerError {
		t.Errorf("when the attempt counter cannot be read the guess must not be evaluated: want 500 got %d", code)
	}
}

func TestLeaveOverlapCheckFailureBlocksTheRequest(t *testing.T) {
	e := newEnv(t)
	var typeID string
	e.db.QueryRow(`SELECT id::text FROM leave_types WHERE company_id = $1 AND is_active AND COALESCE(gender_specific, 'all') = 'all'
		AND NOT COALESCE(requires_attachment, FALSE) AND COALESCE(half_day_allowed, FALSE) ORDER BY created_at LIMIT 1`, companyID).Scan(&typeID)
	if typeID == "" {
		t.Skip("no plain leave type")
	}
	e.db.Exec(`UPDATE leave_types SET max_consecutive_days = 14 WHERE id = $1::uuid`, typeID)
	e.db.Exec(`DELETE FROM leave_requests WHERE employee_external_id = 'EMP-001' AND start_date = '2033-03-08'`)
	e.db.Exec(`INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes)
		VALUES (uuid_generate_v4(), $1, 'EMP-001', $2::uuid, 'accrual', 10, 'Saldo uji galat')`, companyID, typeID)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE notes = 'Saldo uji galat'`)
		e.db.Exec(`DELETE FROM leave_requests WHERE employee_external_id = 'EMP-001' AND start_date = '2033-03-08'`)
	})
	fragment := failOn(t, e)
	*fragment = "status IN ('pending', 'approved')"
	code, _ := e.call(employee, "POST", "/api/portal/leave/requests", map[string]interface{}{"leave_type_id": typeID, "start_date": "2033-03-08", "end_date": "2033-03-08", "reason": "Uji galat tertelan"})
	if code != http.StatusInternalServerError {
		t.Errorf("an unreadable overlap check must not let the request through: got %d", code)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM leave_requests WHERE employee_external_id = 'EMP-001' AND start_date = '2033-03-08'`).Scan(&n)
	if n != 0 {
		t.Errorf("a request was stored without an overlap check: %d rows", n)
	}
}
