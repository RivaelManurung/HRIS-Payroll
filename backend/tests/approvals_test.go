package tests

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const companyID = "20000000-0000-0000-0000-000000000001"

type actor struct{ userID, ext, email, role string }

var (
	employee   = actor{"30000000-0000-0000-0000-000000000005", "EMP-001", "employee@payroll.com", "Employee"}
	otherEmp   = actor{"30000000-0000-0000-0000-000000000006", "EMP-002", "joko@payroll.com", "Employee"}
	supervisor = actor{"30000000-0000-0000-0000-000000000004", "EMP-SUP-01", "supervisor@payroll.com", "Supervisor"}
	hr         = actor{"30000000-0000-0000-0000-000000000002", "EMP-HR-01", "hr@payroll.com", "HR Payroll"}
	finance    = actor{"30000000-0000-0000-0000-000000000003", "EMP-FIN-01", "finance@payroll.com", "Finance"}
	admin      = actor{"30000000-0000-0000-0000-000000000001", "EMP-ADM-01", "admin@payroll.com", "Super Admin"}
	approver   = actor{"30000000-0000-0000-0000-000000000007", "EMP-APR-01", "approver@payroll.com", "Approver"}
	auditor    = actor{"30000000-0000-0000-0000-000000000008", "EMP-AUD-01", "auditor@payroll.com", "Auditor"}
)

type env struct {
	t      *testing.T
	db     *sql.DB
	router http.Handler
	srv    *deliveryHttp.Server
}

// Runs against TEST_DATABASE_URL only, and only when the name ends in _test.
func newEnv(t *testing.T) *env {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	if !strings.Contains(url, "_test") {
		t.Fatal("TEST_DATABASE_URL must point at a *_test database")
	}
	db, err := sql.Open("postgres", url)
	if err != nil || db.Ping() != nil {
		t.Skip("test database unavailable")
	}
	for _, q := range []string{
		`INSERT INTO users (id, company_id, employee_external_id, email, password_hash, role_id, name)
		 SELECT v.id::uuid, '` + companyID + `', v.ext, v.email, 'x', r.id, v.role
		 FROM (VALUES ('30000000-0000-0000-0000-000000000007','EMP-APR-01','approver@payroll.com','Approver'),
		              ('30000000-0000-0000-0000-000000000008','EMP-AUD-01','auditor@payroll.com','Auditor')) AS v(id, ext, email, role)
		 JOIN roles r ON r.name = v.role
		 ON CONFLICT DO NOTHING`,
		// A portal request needs an active employee behind the token (DB-21), so the fixture users who submit get one too.
		`INSERT INTO employee_snapshots (id, company_id, period_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
		 SELECT uuid_generate_v4(), '` + companyID + `', NULL, v.ext, v.name, '2021-05-11', 'permanent', 'TK/0', TRUE
		 FROM (VALUES ('EMP-002', 'Joko Karyawan'), ('EMP-HR-01', 'Hana HR'), ('EMP-FIN-01', 'Fina Finance')) AS v(ext, name)
		 WHERE NOT EXISTS (SELECT 1 FROM employee_snapshots x WHERE x.company_id = '` + companyID + `' AND x.employee_external_id = v.ext AND x.period_id IS NULL)`,
		// A calculation refuses active employees without a salary, so every fixture employee gets one.
		`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
		 SELECT uuid_generate_v4(), s.company_id, s.employee_external_id, 8000000, '2000-01-01'
		 FROM employee_snapshots s WHERE s.company_id = '` + companyID + `' AND s.period_id IS NULL AND s.is_active
		   AND NOT EXISTS (SELECT 1 FROM salary_structures x WHERE x.company_id = s.company_id AND x.employee_external_id = s.employee_external_id)`,
		`DELETE FROM notifications`,
		`DELETE FROM employee_requests`,
		`DELETE FROM leave_balance_ledgers`,
		`DELETE FROM leave_requests`,
		`DELETE FROM supervisor_mappings`,
		`INSERT INTO supervisor_mappings (id, company_id, employee_external_id, supervisor_external_id)
		 VALUES (uuid_generate_v4(), '` + companyID + `', 'EMP-001', 'EMP-SUP-01')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	resetRBAC(t, db)
	t.Cleanup(func() { db.Close() })
	srv := deliveryHttp.NewServer(db)
	return &env{t: t, db: db, router: srv.SetupRouter(), srv: srv}
}

func (e *env) call(a actor, method, path string, body interface{}) (int, map[string]interface{}) {
	e.t.Helper()
	tok, err := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	if err != nil {
		e.t.Fatal(err)
	}
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, path, &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) list(a actor) []map[string]interface{} {
	e.t.Helper()
	tok, _ := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	req, _ := http.NewRequest("GET", "/api/approvals/?status=pending", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out []map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (e *env) submit(a actor, body map[string]interface{}) string {
	e.t.Helper()
	code, out := e.call(a, "POST", "/api/portal/requests", body)
	if code != http.StatusCreated {
		e.t.Fatalf("submit: %d %v", code, out)
	}
	return out["id"].(string)
}

func TestApprovalFlow(t *testing.T) {
	e := newEnv(t)
	overtime := map[string]interface{}{"type": "overtime", "hours": 3, "request_date": "2024-11-20", "reason": "Perbaikan bug", "idempotency_key": "k-1"}

	id := e.submit(employee, overtime)

	t.Run("double submit with same key creates one request", func(t *testing.T) {
		if again := e.submit(employee, overtime); again != id {
			t.Errorf("expected same id, got %s vs %s", again, id)
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM employee_requests`).Scan(&n)
		if n != 1 {
			t.Errorf("want 1 row, got %d", n)
		}
	})

	t.Run("visibility is scoped by role", func(t *testing.T) {
		if len(e.list(supervisor)) != 1 || len(e.list(hr)) != 1 {
			t.Error("supervisor and HR should see the team overtime request")
		}
		if len(e.list(finance)) != 0 {
			t.Error("finance must not see overtime")
		}
	})

	t.Run("forbidden deciders", func(t *testing.T) {
		path := "/api/approvals/overtime/" + id + "/approve"
		if code, _ := e.call(finance, "POST", path, nil); code != http.StatusForbidden {
			t.Errorf("finance on overtime: want 403 got %d", code)
		}
		if code, _ := e.call(employee, "POST", path, nil); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
	})

	t.Run("reject needs a note", func(t *testing.T) {
		if code, _ := e.call(supervisor, "POST", "/api/approvals/overtime/"+id+"/reject", nil); code != http.StatusBadRequest {
			t.Errorf("want 400 got %d", code)
		}
		if code, _ := e.call(supervisor, "POST", "/api/approvals/overtime/"+id+"/reject", map[string]interface{}{"note": "tidak"}); code != http.StatusBadRequest {
			t.Errorf("a reason shorter than 10 characters: want 400 got %d", code)
		}
		long := make([]byte, 501)
		for i := range long {
			long[i] = 'a'
		}
		if code, _ := e.call(supervisor, "POST", "/api/approvals/overtime/"+id+"/approve", map[string]interface{}{"note": string(long)}); code != http.StatusBadRequest {
			t.Errorf("a note over 500 characters: want 400 got %d", code)
		}
	})

	t.Run("supervisor approves once", func(t *testing.T) {
		path := "/api/approvals/overtime/" + id + "/approve"
		if code, _ := e.call(supervisor, "POST", path, nil); code != http.StatusOK {
			t.Fatalf("want 200 got %d", code)
		}
		if code, _ := e.call(supervisor, "POST", path, nil); code != http.StatusConflict {
			t.Errorf("second decision: want 409 got %d", code)
		}
	})

	t.Run("supervisor cannot decide outside team", func(t *testing.T) {
		other := e.submit(otherEmp, map[string]interface{}{"type": "overtime", "hours": 2, "request_date": "2024-11-21", "reason": "x"})
		if code, _ := e.call(supervisor, "POST", "/api/approvals/overtime/"+other+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
	})

	t.Run("nobody approves their own request", func(t *testing.T) {
		own := e.submit(hr, map[string]interface{}{"type": "reimbursement", "amount": 100000, "request_date": "2024-11-21", "reason": "Taksi"})
		if code, _ := e.call(hr, "POST", "/api/approvals/reimbursement/"+own+"/approve", nil); code != http.StatusForbidden {
			t.Errorf("want 403 got %d", code)
		}
		if code, _ := e.call(finance, "POST", "/api/approvals/reimbursement/"+own+"/approve", nil); code != http.StatusOK {
			t.Errorf("finance on reimbursement: want 200 got %d", code)
		}
	})

	t.Run("input validation", func(t *testing.T) {
		bad := []map[string]interface{}{
			{"type": "overtime", "hours": 30, "request_date": "2024-11-20", "reason": "x"},
			{"type": "reimbursement", "amount": 0, "request_date": "2024-11-20", "reason": "x"},
			{"type": "reimbursement", "amount": 1000000000000, "request_date": "2024-11-20", "reason": "x"},
			{"type": "overtime", "hours": 1, "request_date": "20-11-2024", "reason": "x"},
			{"type": "overtime", "hours": 1, "request_date": "2024-11-20", "reason": "  "},
			{"type": "salary", "amount": 5, "request_date": "2024-11-20", "reason": "x"},
		}
		for _, b := range bad {
			if code, _ := e.call(employee, "POST", "/api/portal/requests", b); code != http.StatusBadRequest {
				t.Errorf("%v: want 400 got %d", b, code)
			}
		}
	})
}

func TestLeaveApprovalWritesLedgerOnce(t *testing.T) {
	e := newEnv(t)
	var leaveID string
	err := e.db.QueryRow(`
		INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
		SELECT uuid_generate_v4(), $1, 'EMP-001', id, '2024-12-02', '2024-12-03', 2, 'Libur', 'pending'
		FROM leave_types WHERE code = 'ANNUAL' RETURNING id`, companyID).Scan(&leaveID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/approvals/leave/" + leaveID + "/approve"
	e.db.Exec(`INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes)
		SELECT uuid_generate_v4(), $1, 'EMP-001', id, 'accrual', 12, 'jatah uji' FROM leave_types WHERE code = 'ANNUAL' AND company_id = $1`, companyID)

	if code, _ := e.call(supervisor, "POST", path, nil); code != http.StatusOK {
		t.Fatalf("want 200 got %d", code)
	}
	if code, _ := e.call(hr, "POST", path, nil); code != http.StatusConflict {
		t.Errorf("repeat approval: want 409 got %d", code)
	}
	var n int
	var amount float64
	e.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount),0) FROM leave_balance_ledgers WHERE reference_id = $1 AND transaction_type = 'usage'`, leaveID).Scan(&n, &amount)
	if n != 1 || amount != -2 {
		t.Errorf("ledger: want 1 row of -2, got %d rows of %v", n, amount)
	}
	var notified int
	e.db.QueryRow(`SELECT COUNT(*) FROM notifications`).Scan(&notified)
	if notified != 1 {
		t.Errorf("want 1 notification, got %d", notified)
	}
	if code, _ := e.call(finance, "POST", "/api/approvals/leave/"+leaveID+"/approve", nil); code != http.StatusForbidden {
		t.Errorf("finance on leave: want 403 got %d", code)
	}
}

func TestCancelOnlyOwnPending(t *testing.T) {
	e := newEnv(t)
	id := e.submit(employee, map[string]interface{}{"type": "overtime", "hours": 1, "request_date": "2024-11-20", "reason": "x"})
	path := "/api/portal/requests/overtime/" + id + "/cancel"
	why := map[string]interface{}{"reason": "Salah memilih tanggal pengajuan"}
	if code, _ := e.call(employee, "POST", path, map[string]interface{}{"reason": "pendek"}); code != http.StatusBadRequest {
		t.Errorf("a reason shorter than 10 characters: want 400 got %d", code)
	}
	if code, _ := e.call(otherEmp, "POST", path, why); code != http.StatusConflict {
		t.Errorf("another employee: want 409 got %d", code)
	}
	if code, _ := e.call(employee, "POST", path, why); code != http.StatusOK {
		t.Errorf("owner: want 200 got %d", code)
	}
	if code, _ := e.call(employee, "POST", path, why); code != http.StatusConflict {
		t.Errorf("already cancelled: want 409 got %d", code)
	}
}

// resetRBAC puts permissions and seeded accounts back to their defaults so tests stay independent.
func resetRBAC(t *testing.T, db *sql.DB) {
	t.Helper()
	stmts := []string{
		`DELETE FROM users WHERE id::text IN ('30000000-0000-0000-0000-000000000009')`,
		`UPDATE users SET is_active = TRUE`,
		`UPDATE users u SET role_id = r.id FROM roles r WHERE r.name = CASE u.email
			WHEN 'admin@payroll.com' THEN 'Super Admin' WHEN 'hr@payroll.com' THEN 'HR Payroll'
			WHEN 'finance@payroll.com' THEN 'Finance' WHEN 'supervisor@payroll.com' THEN 'Supervisor'
			WHEN 'approver@payroll.com' THEN 'Approver' WHEN 'auditor@payroll.com' THEN 'Auditor' ELSE 'Employee' END`,
		`DELETE FROM role_permissions`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("reset: %v", err)
		}
	}
	for role, perms := range rbac.DefaultRolePermissions {
		for _, p := range perms {
			if _, err := db.Exec(`INSERT INTO role_permissions (role_id, permission) SELECT id, $2 FROM roles WHERE name = $1`, role, p); err != nil {
				t.Fatalf("reset perms: %v", err)
			}
		}
	}
}

func TestApprovalListFiltersAndPaging(t *testing.T) {
	e := newEnv(t)
	for i, amount := range []int{100000, 250000, 900000} {
		e.submit(employee, map[string]interface{}{"type": "reimbursement", "amount": amount, "request_date": "2024-11-21", "reason": "Transport klien nomor " + string(rune('A'+i)), "idempotency_key": "page-" + string(rune('a'+i))})
	}
	e.submit(otherEmp, map[string]interface{}{"type": "overtime", "hours": 2, "request_date": "2024-11-22", "reason": "Rilis malam", "idempotency_key": "page-ot"})

	get := func(query string) map[string]interface{} {
		code, out := e.call(admin, "GET", "/api/approvals?page=1&"+query, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d", query, code)
		}
		return out
	}
	total := func(m map[string]interface{}) int { return int(m["total"].(float64)) }

	if total(get("kind=reimbursement&status=pending")) < 3 {
		t.Error("reimbursements are found by kind")
	}
	if n := total(get("kind=reimbursement&min_amount=200000&max_amount=300000&status=pending")); n != 1 {
		t.Errorf("amount range should leave one claim, got %d", n)
	}
	if n := total(get("q=nomor+B&status=pending")); n != 1 {
		t.Errorf("free text search on the reason: got %d", n)
	}
	if n := total(get("q=%25&status=pending")); n != 0 {
		t.Errorf("a literal percent sign must not match everything, got %d", n)
	}
	page := get("kind=reimbursement&status=pending&page_size=2&sort=amount_desc")
	items := page["items"].([]interface{})
	if len(items) != 2 || items[0].(map[string]interface{})["amount"].(float64) < items[1].(map[string]interface{})["amount"].(float64) {
		t.Errorf("page size and sort order: %v", items)
	}
	if page["total_amount"].(float64) < 1250000 {
		t.Errorf("the total amount covers every match, not only the page: %v", page["total_amount"])
	}
	// the plain list still works for older callers
	if code, out := e.callList(admin, "/api/approvals?status=pending"); code != http.StatusOK || len(out) == 0 {
		t.Errorf("legacy list: %d", code)
	}
}
