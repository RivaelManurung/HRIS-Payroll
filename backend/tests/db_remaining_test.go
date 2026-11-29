package tests

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
)

var poolSeq int64

// useCountingPool routes the env's router through a pool that counts statements and returns the counter.
func useCountingPool(t *testing.T, e *env) *int64 {
	t.Helper()
	var queries int64
	name := fmt.Sprintf("pq-counting-%s-%d", t.Name(), atomic.AddInt64(&poolSeq, 1))
	sql.Register(name, countingDriver{n: &queries})
	counted, err := sql.Open(name, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { counted.Close() })
	e.router = deliveryHttp.NewServer(counted).SetupRouter()
	return &queries
}

func TestKpiFinalizeStatementCountIsFlatAndResultsMatch(t *testing.T) {
	e := newEnv(t)
	kpiCleanup(e)
	cleanup := func() {
		kpiCleanup(e)
		e.db.Exec(`DELETE FROM disciplinary_cases WHERE employee_external_id LIKE 'I-K%'`)
		e.db.Exec(`DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'I-K%'`)
	}
	cleanup()
	t.Cleanup(cleanup)
	e.db.Exec(`UPDATE kpi_penalty_rules SET points = CASE kind WHEN 'verbal' THEN 2 WHEN 'sp1' THEN 5 WHEN 'sp2' THEN 10 ELSE 20 END, blocks_bonus = kind IN ('sp2','sp3')`)

	items := []map[string]interface{}{
		{"indicator": "Penjualan", "unit": "Rp", "target_value": 100, "weight": 60, "scoring_type": "higher_better"},
		{"indicator": "Kehadiran", "unit": "%", "target_value": 95, "weight": 40, "scoring_type": "higher_better"},
	}
	_, tpl := e.call(hr, "POST", "/api/admin/kpi/templates", map[string]interface{}{"name": "Staf uji", "items": items})

	finalize := func(count int, tag string) (queries int64, results map[string][2]float64) {
		ids := make([]string, count)
		for i := range ids {
			ids[i] = fmt.Sprintf("I-K%s%03d", tag, i)
			e.db.Exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
				VALUES ($1, $2, $2, '2020-01-01', 'PERMANENT', 'TK/0', TRUE)`, companyID, ids[i])
		}
		_, cyc := e.call(hr, "POST", "/api/admin/kpi/cycles", map[string]interface{}{"name": "KPI " + tag, "period_type": "annual", "year": 2026})
		cycle := cyc["id"].(string)
		if code, body := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/assign", map[string]interface{}{"template_id": tpl["id"], "employee_ids": ids}); code != http.StatusOK {
			t.Fatalf("assign: %d %v", code, body)
		}
		if code, body := e.call(hr, "POST", "/api/admin/discipline", map[string]interface{}{"employee_external_id": ids[0], "kind": "sp1", "issued_date": "2026-02-01", "violation": "Terlambat berulang"}); code != http.StatusCreated {
			t.Fatalf("sp1: %d %v", code, body)
		}
		e.db.Exec(`UPDATE kpi_scores SET supervisor_score = 80, self_score = 80, actual_value = 80 WHERE assignment_id IN (SELECT id FROM kpi_assignments WHERE cycle_id = $1::uuid)`, cycle)
		e.db.Exec(`UPDATE kpi_assignments SET status = 'reviewed' WHERE cycle_id = $1::uuid`, cycle)
		e.db.Exec(`UPDATE kpi_cycles SET status = 'calibration' WHERE id = $1::uuid`, cycle)

		counter := useCountingPool(t, e)
		*counter = 0
		if code, body := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/finalize", nil); code != http.StatusOK {
			t.Fatalf("finalize: %d %v", code, body)
		}
		queries = *counter
		results = map[string][2]float64{}
		rows, err := e.db.Query(`SELECT a.employee_external_id, r.final_score, r.penalty_points FROM kpi_results r JOIN kpi_assignments a ON a.id = r.assignment_id WHERE a.cycle_id = $1::uuid`, cycle)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var ext string
			var final, pts float64
			rows.Scan(&ext, &final, &pts)
			results[ext] = [2]float64{final, pts}
		}
		return
	}

	smallQ, small := finalize(3, "A")
	largeQ, large := finalize(30, "B")
	t.Logf("3 assignments -> %d statements, 30 assignments -> %d statements", smallQ, largeQ)
	if len(small) != 3 || len(large) != 30 {
		t.Fatalf("results: %d and %d rows", len(small), len(large))
	}
	if got := small["I-KA000"]; got != [2]float64{75, 5} {
		t.Errorf("penalised employee = %v, want final 75 with 5 points", got)
	}
	if got := small["I-KA001"]; got != [2]float64{80, 0} {
		t.Errorf("plain employee = %v, want final 80 with 0 points", got)
	}
	if got := large["I-KB000"]; got != [2]float64{75, 5} {
		t.Errorf("penalised employee (large cycle) = %v", got)
	}
	if got := large["I-KB029"]; got != [2]float64{80, 0} {
		t.Errorf("plain employee (large cycle) = %v", got)
	}
	if largeQ != smallQ {
		t.Errorf("finalize statement count grew with assignments: %d for 3, %d for 30", smallQ, largeQ)
	}
}

func TestGradeScalesLockedDuringCalibration(t *testing.T) {
	e := newEnv(t)
	kpiCleanup(e)
	t.Cleanup(func() { kpiCleanup(e) })
	_, cyc := e.call(hr, "POST", "/api/admin/kpi/cycles", map[string]interface{}{"name": "KPI kunci", "period_type": "annual", "year": 2026})
	e.db.Exec(`UPDATE kpi_cycles SET status = 'calibration' WHERE id = $1::uuid`, cyc["id"])
	var scales []map[string]interface{}
	rows, err := e.db.Query(`SELECT score_min, score_max, grade, bonus_multiplier FROM kpi_grade_scales WHERE company_id = $1`, companyID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var lo, hi, mult float64
		var grade string
		rows.Scan(&lo, &hi, &grade, &mult)
		scales = append(scales, map[string]interface{}{"score_min": lo, "score_max": hi, "grade": grade, "bonus_multiplier": mult})
	}
	rows.Close()
	if len(scales) == 0 {
		t.Skip("no grade scales seeded")
	}
	if code, body := e.call(hr, "PUT", "/api/admin/kpi/settings/scales", map[string]interface{}{"scales": scales}); code != http.StatusConflict {
		t.Errorf("changing scales while a cycle is in calibration: want 409 got %d %v", code, body)
	}
}

func TestLeaveAccrualIsOneStatement(t *testing.T) {
	e := newEnv(t)
	var typeID string
	e.db.QueryRow(`SELECT id::text FROM leave_types WHERE company_id = $1 AND is_paid = true ORDER BY created_at LIMIT 1`, companyID).Scan(&typeID)
	if typeID == "" {
		t.Skip("no paid leave type")
	}
	cleanup := func() {
		e.db.Exec(`DELETE FROM leave_balance_ledgers WHERE notes LIKE 'Akrual uji%'`)
		e.db.Exec(`DELETE FROM employee_snapshots WHERE employee_external_id LIKE 'I-L%'`)
	}
	cleanup()
	t.Cleanup(cleanup)
	addEmployees := func(n int) {
		for i := 0; i < n; i++ {
			e.db.Exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status, is_active)
				VALUES ($1, $2, $2, '2020-01-01', 'PERMANENT', 'TK/0', TRUE)`, companyID, fmt.Sprintf("I-L%03d", i))
		}
	}
	accrue := func(note string) (int64, int) {
		counter := useCountingPool(t, e)
		*counter = 0
		code, body := e.call(admin, "POST", "/api/admin/leave/accrue", map[string]interface{}{"leave_type_id": typeID, "amount": 1.5, "notes": note})
		if code != http.StatusOK {
			t.Fatalf("accrue: %d %v", code, body)
		}
		var rows int
		e.db.QueryRow(`SELECT COUNT(*) FROM leave_balance_ledgers WHERE notes = $1 AND amount = 1.5 AND transaction_type = 'accrual'`, note).Scan(&rows)
		if int(body["count"].(float64)) != rows {
			t.Errorf("reported %v accruals but %d ledger rows exist", body["count"], rows)
		}
		return *counter, rows
	}
	addEmployees(3)
	smallQ, smallRows := accrue("Akrual uji kecil")
	addEmployees(30)
	largeQ, largeRows := accrue("Akrual uji besar")
	t.Logf("%d employees -> %d statements, %d employees -> %d statements", smallRows, smallQ, largeRows, largeQ)
	if largeRows-smallRows != 27 {
		t.Fatalf("fixture: %d then %d accruals", smallRows, largeRows)
	}
	if smallQ != largeQ {
		t.Errorf("accrual statement count grew with headcount: %d vs %d", smallQ, largeQ)
	}
}

func TestLeaveAccrualRejectsUnknownType(t *testing.T) {
	e := newEnv(t)
	for _, id := range []string{"bukan-uuid", "99999999-9999-9999-9999-999999999999"} {
		if code, _ := e.call(admin, "POST", "/api/admin/leave/accrue", map[string]interface{}{"leave_type_id": id, "amount": 1}); code != http.StatusBadRequest {
			t.Errorf("leave type %q: want 400 got %d", id, code)
		}
	}
}

func (e *env) rawGet(a actor, path string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+e.tokenFor(a))
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func TestListsAcceptPageAndLimitAndReportTotal(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/api/admin/employees", "/api/admin/kpi/cycles", "/api/admin/contracts", "/api/admin/movements", "/api/admin/discipline", "/api/admin/offboardings", "/api/admin/loans"} {
		kpiCleanup(e)
		plain := e.rawGet(hr, path)
		if plain.Code != http.StatusOK {
			t.Errorf("%s: %d", path, plain.Code)
			continue
		}
		if plain.Header().Get("X-Total-Count") != "" {
			t.Errorf("%s: a plain call must not pay for a count", path)
		}
		paged := e.rawGet(hr, path+"?limit=1&page=1")
		if paged.Code != http.StatusOK {
			t.Errorf("%s paged: %d", path, paged.Code)
			continue
		}
		total, err := strconv.Atoi(paged.Header().Get("X-Total-Count"))
		if err != nil {
			t.Errorf("%s: missing X-Total-Count", path)
			continue
		}
		var all, one []json.RawMessage
		if json.Unmarshal(plain.Body.Bytes(), &all) != nil || json.Unmarshal(paged.Body.Bytes(), &one) != nil {
			continue // wrapped payloads (contracts) carry their own item list
		}
		if len(one) > 1 {
			t.Errorf("%s: limit=1 returned %d rows", path, len(one))
		}
		if total != len(all) && len(all) < 200 {
			t.Errorf("%s: total %d but the full list has %d", path, total, len(all))
		}
	}
	r := e.rawGet(hr, "/api/admin/reports/leave?limit=1")
	if r.Code != http.StatusOK || r.Header().Get("X-Total-Count") == "" {
		t.Errorf("report window: %d total=%q", r.Code, r.Header().Get("X-Total-Count"))
	}
}

func TestOccupationalCostRuleIsVersionedAndShown(t *testing.T) {
	e := newEnv(t)
	code, out := e.call(finance, "GET", "/api/admin/tax-rules?date=2031-11-30", nil)
	if code != http.StatusOK {
		t.Fatalf("read: %d %v", code, out)
	}
	bj := out["biaya_jabatan"].(map[string]interface{})
	if bj["effective_from"] != "2024-01-01" || bj["rate"].(float64) != 0.05 || bj["monthly_cap"].(float64) != 500000 || bj["annual_cap"].(float64) != 6000000 {
		t.Errorf("biaya_jabatan = %v", bj)
	}
	if code, _ := e.call(admin, "POST", "/api/admin/tax-rules/biaya_jabatan", map[string]interface{}{"effective_from": "2041-01-01", "rate": 1.5, "monthly_cap": 1, "annual_cap": 1}); code != http.StatusBadRequest {
		t.Errorf("rate above 1: want 400 got %d", code)
	}
	ruleTable["biaya_jabatan"] = "occupational_cost_rules"
	addRuleVersion(t, e, "biaya_jabatan", map[string]interface{}{"effective_from": "2041-01-01", "rate": 0.04, "monthly_cap": 400000, "annual_cap": 4800000})
	_, later := e.call(finance, "GET", "/api/admin/tax-rules?date=2041-06-30", nil)
	if got := later["biaya_jabatan"].(map[string]interface{}); got["effective_from"] != "2041-01-01" || got["annual_cap"].(float64) != 4800000 {
		t.Errorf("a later version applies from its date: %v", got)
	}
	_, earlier := e.call(finance, "GET", "/api/admin/tax-rules?date=2040-12-31", nil)
	if got := earlier["biaya_jabatan"].(map[string]interface{}); got["effective_from"] != "2024-01-01" {
		t.Errorf("history keeps the old version: %v", got)
	}
}

func TestBPA1TaxYearIsARequestParameter(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	t.Cleanup(func() { purgeRuns(e, inputPeriod) })
	if code, out := e.call(hr, "POST", "/api/admin/payroll/periods/"+inputPeriod+"/calculate", nil); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	path := "/api/admin/tax/bpa1?employee_id=I-001&period=11"
	// The fixture employee has no NIK, so a found row answers 422 (profile incomplete) and a missing one 404.
	if code, _ := e.call(admin, "GET", path+"&year=2031", nil); code != http.StatusUnprocessableEntity {
		t.Errorf("month 11 of the requested year: want 422 got %d", code)
	}
	if code, _ := e.call(admin, "GET", path+"&year=2030", nil); code != http.StatusNotFound {
		t.Errorf("a year without payroll: want 404 got %d", code)
	}
	if code, _ := e.call(admin, "GET", path, nil); code != http.StatusNotFound {
		t.Errorf("default year is the current one, which has no such period: want 404 got %d", code)
	}
	if code, _ := e.call(admin, "GET", path+"&year=abc", nil); code != http.StatusBadRequest {
		t.Errorf("malformed year: want 400 got %d", code)
	}
	if code, _ := e.call(admin, "GET", "/api/admin/tax/bpa1?employee_id=I-001&period="+inputPeriod, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("period given by id needs no year: want 422 got %d", code)
	}
}

// employee_external_id is a soft key (DB-21): money-bearing writes must prove the employee belongs to the actor's company.
func TestPortalRequestRequiresAnEmployeeOfTheSameCompany(t *testing.T) {
	e := newEnv(t)
	ghost := actor{employee.userID, "GHOST-9", employee.email, employee.role}
	t.Cleanup(func() { e.db.Exec(`DELETE FROM employee_requests WHERE employee_external_id = 'GHOST-9'`) })
	code, _ := e.call(ghost, "POST", "/api/portal/requests", map[string]interface{}{"type": "reimbursement", "amount": 150000, "request_date": "2033-01-10", "reason": "Uji karyawan tak dikenal"})
	if code != http.StatusBadRequest {
		t.Errorf("an external id with no active employee in the company: want 400 got %d", code)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM employee_requests WHERE employee_external_id = 'GHOST-9'`).Scan(&n)
	if n != 0 {
		t.Errorf("a request was stored for an unknown employee: %d rows", n)
	}
	if code, body := e.call(employee, "POST", "/api/portal/requests", map[string]interface{}{"type": "reimbursement", "amount": 150000, "request_date": "2033-01-10", "reason": "Uji karyawan sah"}); code != http.StatusCreated {
		t.Errorf("a real employee still submits: %d %v", code, body)
	}
	e.db.Exec(`DELETE FROM employee_requests WHERE reason = 'Uji karyawan sah'`)
}
