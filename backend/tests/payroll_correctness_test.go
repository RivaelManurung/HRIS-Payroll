package tests

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const periodsPath = "/api/admin/payroll/periods/"

func calcPeriod(t *testing.T, e *env) (int, map[string]interface{}) {
	t.Helper()
	return e.call(hr, "POST", periodsPath+inputPeriod+"/calculate", nil)
}

func rawGet(t *testing.T, e *env, a actor, path string) (string, int) {
	t.Helper()
	req, _ := http.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+e.tokenFor(a))
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w.Body.String(), w.Code
}

func addInput(t *testing.T, e *env, code string, amount int64) string {
	t.Helper()
	status, out := e.call(hr, "POST", periodsPath+inputPeriod+"/inputs",
		map[string]interface{}{"employee_external_id": "I-001", "component_code": code, "amount": amount, "notes": "uji"})
	if status != http.StatusCreated {
		t.Fatalf("add input %s: %d %v", code, status, out)
	}
	return out["id"].(string)
}

func itemOf(t *testing.T, e *env, col string) int64 {
	t.Helper()
	var v int64
	err := e.db.QueryRow(`SELECT pi.`+col+` FROM payroll_items pi JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&v)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTERTablesAreContiguousPerCategory(t *testing.T) {
	e := newEnv(t)
	type tier struct{ min, max int64 }
	byCat := map[string][]tier{}
	rows, err := e.db.Query(`SELECT effective_start::text || category, min_gross, max_gross FROM ter_rates ORDER BY 1, min_gross`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		var x tier
		rows.Scan(&c, &x.min, &x.max)
		byCat[c] = append(byCat[c], x)
	}
	if len(byCat) == 0 {
		t.Fatal("no TER rows")
	}
	for cat, ts := range byCat {
		if ts[0].min != 0 {
			t.Errorf("%s: first tier starts at %d", cat, ts[0].min)
		}
		for i := 1; i < len(ts); i++ {
			if ts[i].min != ts[i-1].max+1 {
				t.Errorf("%s: tier %d-%d followed by tier starting %d", cat, ts[i-1].min, ts[i-1].max, ts[i].min)
			}
		}
		if ts[len(ts)-1].max != -1 {
			t.Errorf("%s: last tier is not open ended", cat)
		}
	}
}

func TestCalculationUsesSalaryInForceAndRefusesMissingSalary(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)

	// A raise effective after the period must not leak into it.
	e.db.Exec(`INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
		VALUES (uuid_generate_v4(), $1, 'I-001', 25000000, '2032-01-01')`, companyID)
	if code, out := calcPeriod(t, e); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	if got := itemOf(t, e, "base_salary"); got != 17300000 {
		t.Errorf("base salary = %d, a future-dated raise must not apply", got)
	}

	// No salary at all: refuse, never fall back to a default.
	e.db.Exec(`DELETE FROM salary_structures WHERE employee_external_id = 'I-001'`)
	code, out := calcPeriod(t, e)
	msg, _ := out["error"].(string)
	if code != http.StatusUnprocessableEntity || !strings.Contains(msg, "Ina Input") {
		t.Errorf("want 422 naming the employee, got %d %v", code, out)
	}
}

func TestUnpaidLeaveInputAndApprovedUnpaidLeaveReducePay(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`UPDATE payroll_periods SET start_date = '2031-11-03', end_date = '2031-11-07' WHERE id = $1`, inputPeriod)
	e.db.Exec(`DELETE FROM leave_requests WHERE employee_external_id = 'I-001'`)
	e.call(admin, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"payroll.unpaid_leave_divisor": 20, "attendance.absence_deduction_enabled": false}})

	if code, out := calcPeriod(t, e); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	baseNet := itemOf(t, e, "net_income")

	addInput(t, e, "DED_UNPAID_LEAVE", 500000)
	calcPeriod(t, e)
	if got := itemOf(t, e, "unpaid_leave_deduction"); got != 500000 {
		t.Errorf("DED_UNPAID_LEAVE input: deduction = %d want 500000", got)
	}
	if net := itemOf(t, e, "net_income"); net >= baseNet {
		t.Errorf("net %d must fall below %d", net, baseNet)
	}

	var typeID string
	if err := e.db.QueryRow(`INSERT INTO leave_types (id, company_id, code, name, is_paid, requires_attachment, max_consecutive_days, gender_specific, half_day_allowed)
		VALUES (uuid_generate_v4(), $1, 'UNPAID-W5', 'Cuti Tak Berbayar', FALSE, FALSE, 30, 'all', FALSE) RETURNING id`, companyID).Scan(&typeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM leave_requests WHERE leave_type_id = $1`, typeID)
		e.db.Exec(`DELETE FROM leave_types WHERE id = $1`, typeID)
	})
	e.db.Exec(`INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
		VALUES (uuid_generate_v4(), $1, 'I-001', $2, '2031-11-04', '2031-11-05', 2, 'x', 'approved')`, companyID, typeID)
	calcPeriod(t, e)
	// 2 days * 17.300.000 / 20 + the 500.000 input
	if got := itemOf(t, e, "unpaid_leave_deduction"); got != 1730000+500000 {
		t.Errorf("approved unpaid leave: deduction = %d want %d", got, 1730000+500000)
	}
}

func TestStaleCalculationCannotBeReviewed(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	id := addInput(t, e, "OVERTIME", 5000000)
	if code, out := calcPeriod(t, e); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	if code, out := e.call(hr, "DELETE", periodsPath+inputPeriod+"/inputs/"+id, nil); code != http.StatusOK {
		t.Fatalf("delete input: %d %v", code, out)
	}

	code, out := e.call(admin, "POST", periodsPath+inputPeriod+"/review", nil)
	msg, _ := out["error"].(string)
	if code != http.StatusConflict || !strings.Contains(msg, "Hitung ulang") {
		t.Errorf("review of a stale run: want 409 'Hitung ulang', got %d %v", code, out)
	}
	if code, _ := calcPeriod(t, e); code != http.StatusOK {
		t.Fatal("recalculate")
	}
	if code, out := e.call(admin, "POST", periodsPath+inputPeriod+"/review", nil); code != http.StatusOK {
		t.Errorf("fresh run must be reviewable: %d %v", code, out)
	}
}

func TestNegativeNetBlocksReviewAndBankFile(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	code, out := e.call(hr, "POST", periodsPath+inputPeriod+"/adjustments", map[string]interface{}{
		"employee_external_id": "I-001", "kind": "deduction", "label": "Koreksi besar", "amount": 90000000, "reason": "uji gaji negatif",
	})
	if code != http.StatusCreated {
		t.Fatalf("adjustment: %d %v", code, out)
	}
	calcPeriod(t, e)
	if net := itemOf(t, e, "net_income"); net >= 0 {
		t.Fatalf("setup must produce negative net, got %d", net)
	}
	code, out = e.call(admin, "POST", periodsPath+inputPeriod+"/review", nil)
	msg, _ := out["error"].(string)
	if code != http.StatusConflict || !strings.Contains(msg, "Ina Input") {
		t.Errorf("want 409 listing the employee, got %d %v", code, out)
	}
}

func TestJournalReconcilesWithNetPayAndRunTotals(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	addInput(t, e, "REIMBURSEMENT", 300000)
	addInput(t, e, "OVERTIME", 1200000)
	if code, out := calcPeriod(t, e); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	for _, st := range []struct {
		step string
		who  actor
	}{{"review", hr}, {"approve", admin}} {
		step := st.step
		if code, out := e.call(st.who, "POST", periodsPath+inputPeriod+"/"+step, nil); code != http.StatusOK {
			t.Fatalf("%s: %d %v", step, code, out)
		}
	}

	var gross, net, pph, bpjsE, bpjsR, sumNet int64
	e.db.QueryRow(`SELECT pr.total_gross, pr.total_net, pr.total_pph21, pr.total_bpjs_employee, pr.total_bpjs_employer FROM payroll_runs pr WHERE pr.period_id = $1`, inputPeriod).Scan(&gross, &net, &pph, &bpjsE, &bpjsR)
	var iGross, iNet, iPph, iE, iR int64
	e.db.QueryRow(`SELECT SUM(gross_income), SUM(net_income), SUM(pph21_amount), SUM(bpjs_employee), SUM(bpjs_employer) FROM payroll_items pi JOIN payroll_runs pr ON pr.id = pi.run_id WHERE pr.period_id = $1`, inputPeriod).Scan(&iGross, &iNet, &iPph, &iE, &iR)
	if gross != iGross || net != iNet || pph != iPph || bpjsE != iE || bpjsR != iR || iGross == 0 {
		t.Errorf("run totals %v differ from the items %v", []int64{gross, net, pph, bpjsE, bpjsR}, []int64{iGross, iNet, iPph, iE, iR})
	}
	sumNet = iNet

	body, status := rawGet(t, e, admin, periodsPath+inputPeriod+"/export-journal")
	if status != http.StatusOK {
		t.Fatalf("journal: %d %s", status, body)
	}
	records, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var debit, credit, bank int64
	for _, r := range records[1:] {
		if r[0] == "TOTAL" {
			continue
		}
		d, _ := strconv.ParseInt(r[3], 10, 64)
		c, _ := strconv.ParseInt(r[4], 10, 64)
		debit += d
		credit += c
		if r[1] == "110100" {
			bank = c
		}
	}
	if debit != credit {
		t.Errorf("journal debit %d != credit %d", debit, credit)
	}
	if bank != sumNet {
		t.Errorf("bank credit %d != sum of net pay %d", bank, sumNet)
	}
}

func TestRunTotalsEqualItemsForEveryRun(t *testing.T) {
	e := newEnv(t)
	var bad int
	e.db.QueryRow(`SELECT COUNT(*) FROM payroll_runs pr
		JOIN (SELECT run_id, SUM(gross_income) g, SUM(net_income) n, SUM(pph21_amount) p, SUM(bpjs_employee) be, SUM(bpjs_employer) br FROM payroll_items GROUP BY run_id) s ON s.run_id = pr.id
		WHERE (pr.total_gross, pr.total_net, pr.total_pph21, pr.total_bpjs_employee, pr.total_bpjs_employer) IS DISTINCT FROM (s.g, s.n, s.p, s.be, s.br)`).Scan(&bad)
	if bad != 0 {
		t.Errorf("%d runs have total_* different from the sum of their items", bad)
	}
}

func TestDecemberNeedsPriorPeriodsFinal(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	dec, oct := "00000000-0000-0000-0000-0000000000b8", "00000000-0000-0000-0000-0000000000b9"
	purgeRuns(e, dec, oct)
	for _, id := range []string{dec, oct} {
		e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, id)
	}
	e.db.Exec(`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status) VALUES ($1, $2, 'Okt W5', 2033, 10, '2033-10-01', '2033-10-31', 'approved')`, oct, companyID)
	e.db.Exec(`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date, status) VALUES ($1, $2, 'Des W5', 2033, 12, '2033-12-01', '2033-12-31', 'draft')`, dec, companyID)
	t.Cleanup(func() {
		purgeRuns(e, dec, oct)
		for _, id := range []string{dec, oct} {
			e.db.Exec(`DELETE FROM payroll_periods WHERE id = $1`, id)
		}
	})
	code, out := e.call(hr, "POST", periodsPath+dec+"/calculate", nil)
	msg, _ := out["error"].(string)
	if code != http.StatusConflict || !strings.Contains(msg, "Okt W5") {
		t.Errorf("want 409 naming the unfinished month, got %d %v", code, out)
	}
}

func TestCreatePeriodValidation(t *testing.T) {
	e := newEnv(t)
	purgeRunsOfYear(e, 2040)
	e.db.Exec(`DELETE FROM payroll_periods WHERE year = 2040`)
	t.Cleanup(func() { purgeRunsOfYear(e, 2040); e.db.Exec(`DELETE FROM payroll_periods WHERE year = 2040`) })
	mk := func(year, month int, start, end string) (int, map[string]interface{}) {
		return e.call(hr, "POST", "/api/admin/payroll/periods", map[string]interface{}{"name": "Uji", "year": year, "month": month, "start_date": start, "end_date": end})
	}
	bad := []struct {
		name        string
		year, month int
		start, end  string
	}{
		{"month 13", 2040, 13, "2040-01-01", "2040-01-31"},
		{"month 0", 2040, 0, "2040-01-01", "2040-01-31"},
		{"end before start", 2040, 2, "2040-02-20", "2040-02-10"},
		{"dates outside the month", 2040, 2, "2040-03-01", "2040-03-31"},
		{"year too small", 1990, 2, "1990-02-01", "1990-02-28"},
		{"malformed date", 2040, 2, "02/01/2040", "2040-02-28"},
	}
	for _, c := range bad {
		if code, out := mk(c.year, c.month, c.start, c.end); code != http.StatusBadRequest {
			t.Errorf("%s: want 400 got %d %v", c.name, code, out)
		}
	}
	if code, out := mk(2040, 2, "2040-02-01", "2040-02-29"); code != http.StatusCreated {
		t.Fatalf("valid period: %d %v", code, out)
	}
	if code, _ := mk(2040, 2, "2040-02-01", "2040-02-29"); code != http.StatusConflict {
		t.Errorf("duplicate: want 409 got %d", code)
	}
	if _, err := e.db.Exec(`INSERT INTO payroll_periods (id, company_id, name, year, month, start_date, end_date) VALUES (uuid_generate_v4(), $1, 'x', 2040, 13, '2040-01-01', '2040-01-02')`, companyID); err == nil {
		t.Error("the database itself must refuse month 13")
	}
}

func TestBonusItemEditIsAudited(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	code, out := e.call(hr, "POST", "/api/admin/bonus-runs", map[string]interface{}{"kind": "thr", "name": "THR W5", "period_id": inputPeriod, "reference_date": "2031-11-30"})
	if code != http.StatusCreated {
		t.Fatalf("create run: %d %v", code, out)
	}
	runID := out["id"].(string)
	itemID := runItems(t, e, runID)["I-001"]["id"].(string)
	purgeExec(e, `DELETE FROM audit_logs WHERE action = 'UPDATE_BONUS_ITEM'`)

	if code, out := e.call(hr, "PUT", "/api/admin/bonus-runs/"+runID+"/items/"+itemID, map[string]interface{}{"amount": 1234567}); code != http.StatusOK {
		t.Fatalf("update item: %d %v", code, out)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'UPDATE_BONUS_ITEM' AND changes_json->>'amount_after' = '1234567' AND changes_json ? 'amount_before'`).Scan(&n)
	if n != 1 {
		t.Errorf("want one audit row with before/after, got %d", n)
	}
}
