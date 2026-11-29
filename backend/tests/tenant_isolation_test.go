package tests

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const (
	otherCompanyID = "20000000-0000-0000-0000-0000000000f2"
	otherPeriodID  = "00000000-0000-0000-0000-0000000000f2"
	otherItemID    = "00000000-0000-0000-0000-0000000000f3"
	otherPayslipID = "00000000-0000-0000-0000-0000000000f4"
	ownPeriodID    = "00000000-0000-0000-0000-0000000000f5"
	ownItemID      = "00000000-0000-0000-0000-0000000000f6"
	ownPayslipID   = "00000000-0000-0000-0000-0000000000f7"
)

// seedTenants creates a second company with a published payslip, and an unpublished one in the first company.
func seedTenants(t *testing.T, e *env) {
	t.Helper()
	cleanup := func() {
		purgeRuns(e, otherPeriodID, ownPeriodID)
		purgeExec(e, `DELETE FROM audit_logs WHERE entity_id IN ($1, $2)`, otherPeriodID, ownPeriodID)
		for _, q := range []string{
			`DELETE FROM employee_snapshots WHERE company_id = '` + otherCompanyID + `' OR period_id = '` + ownPeriodID + `'`,
			`DELETE FROM payroll_periods WHERE id IN ('` + otherPeriodID + `','` + ownPeriodID + `')`,
			`DELETE FROM user_companies WHERE company_id = '` + otherCompanyID + `'`,
			`DELETE FROM companies WHERE id = '` + otherCompanyID + `'`,
		} {
			if _, err := e.db.Exec(q); err != nil {
				t.Fatalf("cleanup %q: %v", q, err)
			}
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	for _, q := range []string{
		`INSERT INTO companies (id, code, name) VALUES ('` + otherCompanyID + `', 'CMP-F2', 'PT Lain')`,
		`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status) VALUES
			('` + otherPeriodID + `', '` + otherCompanyID + `', 'Periode Lain', 2090, 1, '2090-01-01', '2090-01-31', 'approved'),
			('` + ownPeriodID + `', '` + companyID + `', 'Periode Sendiri', 2090, 2, '2090-02-01', '2090-02-28', 'calculated')`,
		`INSERT INTO payroll_runs (period_id) VALUES ('` + otherPeriodID + `'), ('` + ownPeriodID + `')`,
		`INSERT INTO employee_snapshots (company_id, period_id, employee_external_id, name, job_title, department, join_date, employment_status, ptkp_status, bank_name, bank_account_no, bank_account_holder) VALUES
			('` + otherCompanyID + `', '` + otherPeriodID + `', 'EMP-001', 'Orang Lain', 'Staf', 'Ops', '2020-01-01', 'permanent', 'TK/0', 'BCA', '999888777', 'Orang Lain'),
			('` + companyID + `', '` + ownPeriodID + `', 'EMP-001', 'Dewi', 'Staf', 'Ops', '2020-01-01', 'permanent', 'TK/0', 'BCA', '111222333', 'Dewi')`,
		`INSERT INTO payroll_items (id, run_id, employee_snapshot_id, base_salary, gross_income, bpjs_employee, net_income, result_snapshot)
			SELECT '` + otherItemID + `', pr.id, es.id, 5000000, 5000000, 100000, 4900000, '{}'::jsonb
			FROM payroll_runs pr, employee_snapshots es WHERE pr.period_id = '` + otherPeriodID + `' AND es.period_id = '` + otherPeriodID + `'`,
		`INSERT INTO payroll_items (id, run_id, employee_snapshot_id, base_salary, gross_income, bpjs_employee, net_income, result_snapshot)
			SELECT '` + ownItemID + `', pr.id, es.id, 5000000, 5000000, 100000, 4900000, '{}'::jsonb
			FROM payroll_runs pr, employee_snapshots es WHERE pr.period_id = '` + ownPeriodID + `' AND es.period_id = '` + ownPeriodID + `'`,
		`INSERT INTO payslips (id, payroll_item_id, published_at) VALUES
			('` + otherPayslipID + `', '` + otherItemID + `', CURRENT_TIMESTAMP),
			('` + ownPayslipID + `', '` + ownItemID + `', NULL)`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
}

func TestCrossCompanyPeriodRoutesReturn404(t *testing.T) {
	e := newEnv(t)
	seedTenants(t, e)
	base := "/api/admin/payroll/periods/" + otherPeriodID

	cases := []struct {
		who          actor
		method, path string
	}{
		{hr, "GET", base + "/items"},
		{hr, "GET", base + "/items/" + otherItemID},
		{hr, "GET", base + "/changes"},
		{hr, "GET", base + "/adjustments"},
		{hr, "GET", base + "/inputs"},
		{hr, "POST", base + "/calculate"},
		{hr, "POST", base + "/review"},
		{finance, "POST", base + "/approve"},
		{finance, "POST", base + "/paid"},
		{finance, "GET", base + "/export-bank?bank=BCA"},
		{finance, "GET", base + "/export-journal"},
		{admin, "GET", base + "/export-bank?bank=BCA"},
		{admin, "GET", base + "/export-journal"},
		{admin, "GET", base + "/items"},
	}
	for _, c := range cases {
		t.Run(c.who.role+" "+c.method+" "+strings.TrimPrefix(c.path, "/api/admin/payroll/periods/"), func(t *testing.T) {
			code, out := e.call(c.who, c.method, c.path, map[string]interface{}{})
			if code != http.StatusNotFound {
				t.Errorf("want 404, got %d %v", code, out)
			}
		})
	}
}

func TestMalformedPeriodIDDoesNotLeakDriverErrors(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/items", "/export-bank", "/export-journal", "/items/not-a-uuid"} {
		code, out := e.call(finance, "GET", "/api/admin/payroll/periods/not-a-uuid"+p, nil)
		body, _ := json.Marshal(out)
		if code >= 500 || strings.Contains(string(body), "pq:") || strings.Contains(string(body), "uuid") {
			t.Errorf("%s: %d %s", p, code, body)
		}
	}
}

func TestMoneyExportsAreStateGatedAndAudited(t *testing.T) {
	e := newEnv(t)
	seedTenants(t, e)
	base := "/api/admin/payroll/periods/" + ownPeriodID

	for _, p := range []string{"/export-bank?bank=BCA", "/export-journal"} {
		if code, _ := e.call(finance, "GET", base+p, nil); code != http.StatusConflict {
			t.Errorf("calculated period %s: want 409, got %d", p, code)
		}
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE entity_id = $1 AND action LIKE 'EXPORT_%'`, ownPeriodID).Scan(&n)
	if n != 0 {
		t.Errorf("refused exports must not be logged as exports, got %d", n)
	}

	e.db.Exec(`UPDATE payroll_periods SET status = 'approved' WHERE id = $1`, ownPeriodID)
	for _, p := range []string{"/export-bank?bank=BCA", "/export-journal"} {
		if code, _ := e.call(finance, "GET", base+p, nil); code != http.StatusOK {
			t.Errorf("approved period %s: want 200, got %d", p, code)
		}
	}
	for _, action := range []string{"EXPORT_BANK_CSV", "EXPORT_JOURNAL_CSV"} {
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE entity_id = $1 AND action = $2`, ownPeriodID, action).Scan(&n)
		if n != 1 {
			t.Errorf("%s audit rows: want 1, got %d", action, n)
		}
	}
}

func TestPayslipPDFChecksCompanyAndPublication(t *testing.T) {
	e := newEnv(t)
	seedTenants(t, e)

	// EMP-001 in company A owns an unpublished payslip: not visible to the employee.
	if code, _ := e.call(employee, "GET", "/api/portal/payslips/"+ownPayslipID+"/pdf", nil); code != http.StatusNotFound {
		t.Errorf("unpublished own payslip: want 404, got %d", code)
	}
	// Same employee id in another company, published: wrong company.
	if code, _ := e.call(employee, "GET", "/api/portal/payslips/"+otherPayslipID+"/pdf", nil); code != http.StatusNotFound {
		t.Errorf("other company payslip as employee: want 404, got %d", code)
	}
	if code, _ := e.call(finance, "GET", "/api/portal/payslips/"+otherPayslipID+"/pdf", nil); code != http.StatusNotFound {
		t.Errorf("other company payslip as admin: want 404, got %d", code)
	}
	// HR/finance with payroll.export may still preview an unpublished payslip of their own company.
	if code, _ := e.call(finance, "GET", "/api/portal/payslips/"+ownPayslipID+"/pdf", nil); code != http.StatusOK {
		t.Errorf("admin own-company unpublished: want 200, got %d", code)
	}
}

func TestCompanySwitchRequiresMembership(t *testing.T) {
	e := newEnv(t)
	seedTenants(t, e)
	sw := map[string]interface{}{"company_id": otherCompanyID}

	if code, _ := e.call(hr, "POST", "/api/admin/companies/switch", sw); code != http.StatusForbidden {
		t.Errorf("non-member switch: want 403, got %d", code)
	}
	if _, out := e.call(hr, "GET", "/api/admin/companies", nil); out != nil {
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), otherCompanyID) {
			t.Errorf("non-member must not see other companies: %s", raw)
		}
	}
	if code, _ := e.call(admin, "POST", "/api/admin/companies/switch", sw); code != http.StatusOK {
		t.Errorf("Super Admin switch: want 200, got %d", code)
	}

	e.db.Exec(`INSERT INTO user_companies (user_id, company_id) VALUES ($1, $2)`, hr.userID, otherCompanyID)
	if code, _ := e.call(hr, "POST", "/api/admin/companies/switch", sw); code != http.StatusOK {
		t.Errorf("member switch: want 200, got %d", code)
	}

	// A token for a company the user does not belong to is refused outright.
	tok, _ := auth.GenerateToken(finance.userID, otherCompanyID, finance.ext, finance.email, finance.role, finance.role)
	req, _ := http.NewRequest("GET", "/api/admin/payroll/periods", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Errorf("token for a foreign company: want 401/403, got %d", w.Code)
	}
}

func TestSwitchedCompanyUsesMembershipRole(t *testing.T) {
	e := newEnv(t)
	seedTenants(t, e)
	e.db.Exec(`INSERT INTO user_companies (user_id, company_id, role_id) SELECT $1, $2, id FROM roles WHERE name = 'Auditor'`, hr.userID, otherCompanyID)

	tok, _ := auth.GenerateToken(hr.userID, otherCompanyID, hr.ext, hr.email, hr.role, hr.role)
	get := func(path string) int {
		req, _ := http.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		return w.Code
	}
	if code := get("/api/admin/payroll/periods"); code != http.StatusOK {
		t.Errorf("auditor role has payroll.view: want 200, got %d", code)
	}
	if code := get("/api/admin/users"); code != http.StatusForbidden {
		t.Errorf("home-company HR role must not leak into the other company: want 403, got %d", code)
	}
}

func rawLogin(e *env, email, password, remote, xff string) (int, http.Header) {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, _ := http.NewRequest("POST", "/api/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w.Code, w.Header()
}

func TestLoginIsThrottledPerIdentityAndIP(t *testing.T) {
	e := newEnv(t)
	hash, _ := auth.HashPassword("Benar-12345")
	dropThrottleUser := func() {
		purgeExec(e, `DELETE FROM audit_logs WHERE user_id IN (SELECT id FROM users WHERE email = 'throttle@payroll.test')`)
		e.db.Exec(`DELETE FROM users WHERE email = 'throttle@payroll.test'`)
	}
	dropThrottleUser()
	if _, err := e.db.Exec(`INSERT INTO users (company_id, email, password_hash, role_id, name) SELECT $1, 'throttle@payroll.test', $2, id, 'Throttle' FROM roles WHERE name = 'Employee'`, companyID, hash); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(dropThrottleUser)

	for i := 0; i < 5; i++ {
		// A spoofed X-Forwarded-For must not buy a fresh budget.
		if code, _ := rawLogin(e, "Throttle@Payroll.test", "salah", "203.0.113.9:4000", "10.0.0."+string(rune('1'+i))); code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: want 401, got %d", i+1, code)
		}
	}
	code, hdr := rawLogin(e, "throttle@payroll.test", "salah", "203.0.113.9:4001", "10.9.9.9")
	if code != http.StatusTooManyRequests || hdr.Get("Retry-After") == "" {
		t.Errorf("sixth attempt: want 429 with Retry-After, got %d %q", code, hdr.Get("Retry-After"))
	}
	if code, _ := rawLogin(e, "throttle@payroll.test", "Benar-12345", "203.0.113.9:4002", ""); code != http.StatusTooManyRequests {
		t.Errorf("correct password during lockout: want 429, got %d", code)
	}
	if code, _ := rawLogin(e, "throttle@payroll.test", "Benar-12345", "198.51.100.7:4003", ""); code != http.StatusOK {
		t.Errorf("another client IP is unaffected: want 200, got %d", code)
	}
}

func TestOversizedJSONBodyIsRejected(t *testing.T) {
	e := newEnv(t)
	tok, _ := auth.GenerateToken(hr.userID, companyID, hr.ext, hr.email, hr.role, hr.role)
	big := `{"name":"` + strings.Repeat("a", 2<<20) + `"}`
	req, _ := http.NewRequest("POST", "/api/admin/departments", strings.NewReader(big))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("want 413, got %d", w.Code)
	}
}

func TestCORSOriginsComeFromConfiguration(t *testing.T) {
	e := newEnv(t)
	preflight := func(origin string) string {
		req, _ := http.NewRequest("OPTIONS", "/health", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "GET")
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		return w.Header().Get("Access-Control-Allow-Origin")
	}
	if got := preflight("https://evil.example"); got != "" {
		t.Errorf("unknown origin must not be allowed, got %q", got)
	}
}

func TestForwardedForIsTrustedOnlyFromConfiguredProxy(t *testing.T) {
	e := newEnv(t)
	srv := deliveryHttp.NewServer(e.db)
	srv.TrustedProxies = []*net.IPNet{{IP: net.ParseIP("10.1.1.1").To4(), Mask: net.CIDRMask(32, 32)}}
	e.router = srv.SetupRouter()
	var before int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'LOGIN_FAILED' AND ip_address = '198.51.100.77'`).Scan(&before)

	// From the proxy, the forwarded client is believed; from anyone else it is ignored.
	rawLogin(e, "admin@payroll.com", "salah", "10.1.1.1:5000", "198.51.100.77")
	rawLogin(e, "admin@payroll.com", "salah", "192.0.2.5:5000", "198.51.100.77")
	var after int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'LOGIN_FAILED' AND ip_address = '198.51.100.77'`).Scan(&after)
	if after-before != 1 {
		t.Errorf("only the proxied request may be attributed to the forwarded IP, got %d rows", after-before)
	}
	purgeExec(e, `DELETE FROM audit_logs WHERE action = 'LOGIN_FAILED' AND ip_address IN ('198.51.100.77', '192.0.2.5')`)
}
