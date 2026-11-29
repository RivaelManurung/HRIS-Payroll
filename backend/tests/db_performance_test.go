package tests

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/lib/pq"
	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
)

// countingDriver counts every statement sent through it, whether it goes through Query, Exec or Prepare.
type countingDriver struct{ n *int64 }

func (d countingDriver) Open(name string) (driver.Conn, error) {
	c, err := (&pq.Driver{}).Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: c, n: d.n}, nil
}

type countingConn struct {
	driver.Conn
	n *int64
}

func (c *countingConn) Prepare(q string) (driver.Stmt, error) {
	atomic.AddInt64(c.n, 1)
	return c.Conn.Prepare(q)
}

func (c *countingConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	atomic.AddInt64(c.n, 1)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

func (c *countingConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	atomic.AddInt64(c.n, 1)
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
}

func (c *countingConn) Begin() (driver.Tx, error) { return c.Conn.Begin() }

// TestCalculationQueryCountDoesNotGrowWithHeadcount calculates the same period with few and many employees and
// requires the number of statements to stay flat.
func TestCalculationQueryCountDoesNotGrowWithHeadcount(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	var queries int64
	driverName := "pq-counting-" + t.Name()
	sql.Register(driverName, countingDriver{n: &queries})
	counted, err := sql.Open(driverName, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { counted.Close() })
	e.router = deliveryHttp.NewServer(counted).SetupRouter()

	addEmployees := func(from, to int) {
		for i := from; i < to; i++ {
			ext := "I-C" + strconv.Itoa(1000+i)
			e.db.Exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
				VALUES ($1, $2, $2, '2020-01-01', 'PERMANENT', 'TK/0', TRUE)`, companyID, ext)
			e.db.Exec(`INSERT INTO salary_structures (company_id, employee_external_id, base_salary, effective_start_date) VALUES ($1, $2, 9000000, '2020-01-01')`, companyID, ext)
		}
	}
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM salary_structures WHERE employee_external_id LIKE 'I-C%'`)
		purgeRuns(e, inputPeriod)
		purgeExec(e, `DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'I-C%'`)
	})

	measure := func() (int64, int) {
		queries = 0
		code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil)
		if code != http.StatusOK {
			t.Fatalf("calculate: %d %v", code, out)
		}
		return queries, int(out["count"].(float64))
	}
	addEmployees(0, 5)
	small, nSmall := measure()
	addEmployees(5, 70)
	large, nLarge := measure()
	t.Logf("employees %d -> %d statements, employees %d -> %d statements", nSmall, small, nLarge, large)
	if nLarge-nSmall < 60 {
		t.Fatalf("fixture did not add employees: %d -> %d", nSmall, nLarge)
	}
	if large != small {
		t.Errorf("statement count grew with headcount: %d for %d employees, %d for %d", small, nSmall, large, nLarge)
	}
	if large > 40 {
		t.Errorf("a calculation should need a fixed handful of statements, used %d", large)
	}
}

func TestMalformedIdsAreNotFoundNotErrors(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/api/admin/loans/not-a-uuid", "/api/admin/kpi/cycles/not-a-uuid", "/api/admin/kpi/assignments/x"} {
		if code, _ := e.call(admin, "GET", path, nil); code != http.StatusNotFound {
			t.Errorf("%s: want 404 got %d", path, code)
		}
	}
	if code, _ := e.call(admin, "GET", "/api/admin/loans?product_id=zzz", nil); code != http.StatusBadRequest {
		t.Errorf("bad product filter: want 400 got %d", code)
	}
}
