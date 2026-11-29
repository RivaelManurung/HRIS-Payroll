package tests

import (
	"net/http"
	"strings"
	"testing"

	"sistem-payroll/backend/internal/infrastructure/security"
)

var ruleTable = map[string]string{"ter": "ter_rates", "pasal17": "pph21_brackets", "ptkp": "ptkp_values", "bpjs": "bpjs_rules"}

// addRuleVersion posts a rule version as Super Admin and removes it afterwards; the guard trigger is bypassed only for this cleanup.
func addRuleVersion(t *testing.T, e *env, kind string, body map[string]interface{}) {
	t.Helper()
	code, out := e.call(admin, "POST", "/api/admin/tax-rules/"+kind, body)
	if code != http.StatusCreated {
		t.Fatalf("add %s version: %d %v", kind, code, out)
	}
	date := body["effective_from"].(string)
	t.Cleanup(func() { purgeExec(e, `DELETE FROM `+ruleTable[kind]+` WHERE effective_start = $1::date`, date) })
}

func zeroTER() map[string]interface{} {
	tiers := []map[string]interface{}{{"min_gross": 0, "max_gross": 99999999, "rate": 0}, {"min_gross": 100000000, "max_gross": -1, "rate": 0}}
	return map[string]interface{}{"A": tiers, "B": tiers, "C": tiers}
}

func calcSnapshot(t *testing.T, e *env) map[string]string {
	t.Helper()
	var ter, bpjsV string
	err := e.db.QueryRow(`SELECT pi.result_snapshot->'rules'->>'ter', pi.result_snapshot->'rules'->>'bpjs' FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id JOIN payroll_runs pr ON pr.id = pi.run_id
		WHERE pr.period_id = $1 AND es.employee_external_id = 'I-001'`, inputPeriod).Scan(&ter, &bpjsV)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"ter": ter, "bpjs": bpjsV}
}

func TestTaxRulesReadAndPermissions(t *testing.T) {
	e := newEnv(t)
	code, out := e.call(finance, "GET", "/api/admin/tax-rules?date=2031-11-30", nil)
	if code != http.StatusOK {
		t.Fatalf("read: %d %v", code, out)
	}
	ter := out["ter"].(map[string]interface{})
	if ter["effective_from"] != "2024-01-01" || len(ter["categories"].(map[string]interface{})) != 3 {
		t.Errorf("ter: %v", ter)
	}
	if len(out["ptkp"].(map[string]interface{})["values"].([]interface{})) != 8 {
		t.Error("want 8 PTKP statuses")
	}
	if code, _ := e.call(employee, "GET", "/api/admin/tax-rules", nil); code != http.StatusForbidden {
		t.Errorf("employee read: %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/tax-rules/ter", map[string]interface{}{"effective_from": "2040-01-01", "categories": zeroTER()}); code != http.StatusForbidden {
		t.Errorf("hr write: want 403 got %d", code)
	}
	if code, _ := e.call(admin, "POST", "/api/admin/tax-rules/nope", map[string]interface{}{}); code != http.StatusNotFound {
		t.Errorf("unknown kind: %d", code)
	}
}

func TestTaxRuleVersionValidation(t *testing.T) {
	e := newEnv(t)
	gap := zeroTER()
	gap["A"] = []map[string]interface{}{{"min_gross": 0, "max_gross": 100, "rate": 0}, {"min_gross": 500, "max_gross": -1, "rate": 0}}
	bad := []struct {
		kind string
		body map[string]interface{}
		want int
	}{
		{"ter", map[string]interface{}{"effective_from": "2040-01-01", "categories": gap}, 400},
		{"ter", map[string]interface{}{"effective_from": "bukan-tanggal", "categories": zeroTER()}, 400},
		{"ter", map[string]interface{}{"effective_from": "2023-01-01", "categories": zeroTER()}, 409},
		{"ter", map[string]interface{}{"effective_from": "2024-01-01", "categories": zeroTER()}, 409},
		{"pasal17", map[string]interface{}{"effective_from": "2040-01-01", "brackets": []map[string]interface{}{{"layer": 1, "min_taxable_income": 0, "max_taxable_income": 100, "rate": 0.05}}}, 400},
		{"ptkp", map[string]interface{}{"effective_from": "2040-01-01", "values": []map[string]interface{}{{"status_code": "TK/0", "annual_amount": 1}}}, 400},
		{"ptkp", map[string]interface{}{"effective_from": "2040-01-01", "values": []map[string]interface{}{{"status_code": "K/I/0", "annual_amount": 1}}}, 400},
		{"bpjs", map[string]interface{}{"effective_from": "2040-01-01"}, 400},
	}
	for i, c := range bad {
		if code, out := e.call(admin, "POST", "/api/admin/tax-rules/"+c.kind, c.body); code != c.want {
			t.Errorf("case %d: want %d got %d %v", i, c.want, code, out)
		}
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM ter_rates WHERE effective_start > '2024-01-01'`).Scan(&n)
	if n != 0 {
		t.Errorf("rejected versions left %d rows", n)
	}
}

func TestRuleHistoryIsImmutable(t *testing.T) {
	e := newEnv(t)
	for _, q := range []string{
		`UPDATE ter_rates SET rate_percentage = 0`,
		`DELETE FROM pph21_brackets`,
		`UPDATE ptkp_values SET annual_amount = 1`,
		`DELETE FROM bpjs_rules`,
		`TRUNCATE ter_rates`,
	} {
		if _, err := e.db.Exec(q); err == nil {
			t.Errorf("%q must be refused", q)
		}
	}
}

func TestCalculationUsesRuleVersionEffectiveAtPeriodEnd(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	if code, out := calcPeriod(t, e); code != http.StatusOK {
		t.Fatalf("calculate: %d %v", code, out)
	}
	before := itemOf(t, e, "pph21_amount")
	if before == 0 {
		t.Fatal("setup must produce tax")
	}
	if got := calcSnapshot(t, e); got["ter"] != "2024-01-01" || got["bpjs"] != "2024-01-01" {
		t.Errorf("snapshot must name the versions used: %v", got)
	}

	addRuleVersion(t, e, "ter", map[string]interface{}{"effective_from": "2031-06-01", "categories": zeroTER()})
	calcPeriod(t, e)
	if got := itemOf(t, e, "pph21_amount"); got != 0 {
		t.Errorf("new TER version effective before the period end must apply, tax=%d", got)
	}
	if got := calcSnapshot(t, e); got["ter"] != "2031-06-01" {
		t.Errorf("snapshot: %v", got)
	}

	// A version effective after the period end must not leak into it.
	purgeExec(e, `DELETE FROM ter_rates WHERE effective_start = '2031-06-01'`)
	addRuleVersion(t, e, "ter", map[string]interface{}{"effective_from": "2031-12-01", "categories": zeroTER()})
	calcPeriod(t, e)
	if got := itemOf(t, e, "pph21_amount"); got != before {
		t.Errorf("future version changed an earlier period: %d vs %d", got, before)
	}
}

func TestMissingRuleVersionStopsCalculation(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	purgeExec(e, `UPDATE payroll_periods SET start_date = '2020-01-01', end_date = '2020-01-31', year = 2020, month = 1 WHERE id = $1`, inputPeriod)
	code, out := calcPeriod(t, e)
	msg, _ := out["error"].(string)
	if code != http.StatusUnprocessableEntity || !strings.Contains(msg, "belum tersedia") {
		t.Errorf("want 422 about missing rules, got %d %v", code, out)
	}
}

func TestUnknownPTKPStatusStopsCalculation(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`UPDATE employee_snapshots SET ptkp_status = 'K/I/0' WHERE employee_external_id = 'I-001'`)
	code, out := calcPeriod(t, e)
	msg, _ := out["error"].(string)
	if code != http.StatusUnprocessableEntity || !strings.Contains(msg, "Ina Input") || !strings.Contains(msg, "K/I/0") {
		t.Errorf("want 422 naming employee and status, got %d %v", code, out)
	}
	for _, status := range []string{"K/I/1", "XX/1"} {
		if code, _ := e.call(hr, "PUT", "/api/admin/people/I-001", map[string]interface{}{"ptkp_status": status}); code != http.StatusBadRequest {
			t.Errorf("input %s must be rejected, got %d", status, code)
		}
	}
}

func approvePeriod(t *testing.T, e *env) {
	t.Helper()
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
}

func TestMandiriFileNeedsCompanyDebitAccount(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM company_settings`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings`) })
	setupInputs(t, e)
	approvePeriod(t, e)
	path := periodsPath + inputPeriod + "/export-bank?bank=MANDIRI"
	if body, code := rawGet(t, e, admin, path); code != http.StatusConflict || !strings.Contains(body, "rekening debit") {
		t.Fatalf("want 409 about the debit account, got %d %s", code, body)
	}
	if code, _ := e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"payroll.bank_debit_account": "12-ab"}}); code != http.StatusBadRequest {
		t.Errorf("bad format must be rejected, got %d", code)
	}
	e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"payroll.bank_debit_account": "9988776655443"}})
	body, code := rawGet(t, e, admin, path)
	if code != http.StatusOK || !strings.Contains(body, "9988776655443") || strings.Contains(body, "1230098765432") {
		t.Errorf("file must carry the configured account: %d %s", code, body)
	}
	if _, code := rawGet(t, e, admin, periodsPath+inputPeriod+"/export-bank?bank=BCA"); code != http.StatusOK {
		t.Errorf("BCA file needs no debit account: %d", code)
	}
}

func TestRegulatoryOutputsRefuseFabricatedData(t *testing.T) {
	e := newEnv(t)
	setupInputs(t, e)
	e.db.Exec(`DELETE FROM employee_profiles WHERE employee_external_id = 'I-001'`)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM employee_profiles WHERE employee_external_id = 'I-001'`)
		purgeExec(e, `DELETE FROM document_numbers WHERE subject = 'I-001'`)
	})
	approvePeriod(t, e)
	sipp := "/api/admin/bpjs/export-sipp?period=" + inputPeriod
	edabu := "/api/admin/bpjs/export-edabu?period=" + inputPeriod
	a1 := "/api/admin/tax/1721-a1?employee_id=I-001&year=2031"

	for _, p := range []string{sipp, edabu} {
		body, code := rawGet(t, e, admin, p)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Ina Input") || !strings.Contains(body, "NIK") || !strings.Contains(body, "tanggal lahir") {
			t.Errorf("%s: want 422 listing the incomplete employee, got %d %s", p, code, body)
		}
	}
	if body, code := rawGet(t, e, admin, "/api/admin/tax/ebupot?period="+inputPeriod); code != http.StatusUnprocessableEntity {
		t.Errorf("ebupot without NPWP or NIK: %d %s", code, body)
	}
	if _, code := rawGet(t, e, admin, a1); code != http.StatusUnprocessableEntity {
		t.Errorf("A1 without NIK: want 422 got %d", code)
	}
	if _, code := rawGet(t, e, admin, "/api/admin/tax/1721-a1?employee_id=NOPE&year=2031"); code != http.StatusNotFound {
		t.Errorf("A1 without payroll data: want 404 got %d", code)
	}

	nik, _ := security.Encrypt("3171234567890001")
	if _, err := e.db.Exec(`INSERT INTO employee_profiles (company_id, employee_external_id, gender, birth_date, nik_enc) VALUES ($1, 'I-001', 'female', '1992-04-17', $2)`, companyID, nik); err != nil {
		t.Fatal(err)
	}
	e.db.Exec(`UPDATE employee_snapshots SET bpjs_ketenagakerjaan_no = '19012345678', bpjs_kesehatan_no = '0001234567890' WHERE employee_external_id = 'I-001'`)
	// Every other employee in the shared test database needs complete data too, or the whole file is refused by design.
	e.db.Exec(`UPDATE employee_snapshots SET bpjs_ketenagakerjaan_no = 'K' || employee_external_id, bpjs_kesehatan_no = 'H' || employee_external_id
		WHERE company_id = $1 AND employee_external_id <> 'I-001' AND COALESCE(bpjs_ketenagakerjaan_no, '') = ''`, companyID)
	if _, err := e.db.Exec(`INSERT INTO employee_profiles (company_id, employee_external_id, gender, birth_date, nik_enc)
		SELECT DISTINCT company_id, employee_external_id, 'male', DATE '1990-02-02', $2::text FROM employee_snapshots WHERE company_id = $1::uuid AND employee_external_id <> 'I-001'
		ON CONFLICT (company_id, employee_external_id) DO UPDATE SET birth_date = COALESCE(employee_profiles.birth_date, '1990-02-02'), nik_enc = COALESCE(employee_profiles.nik_enc, $2)`, companyID, nik); err != nil {
		t.Fatal(err)
	}

	body, code := rawGet(t, e, admin, sipp)
	if code != http.StatusOK || !strings.Contains(body, "19012345678,3171234567890001,Ina Input,1992-04-17") || strings.Contains(body, "1990-01-01") {
		t.Errorf("SIPP must carry real identity data: %d %s", code, body)
	}
	body, code = rawGet(t, e, admin, edabu)
	if code != http.StatusOK || !strings.Contains(body, "0001234567890,3171234567890001,Ina Input,Peserta,1992-04-17") {
		t.Errorf("e-Dabu: %d %s", code, body)
	}
	if b, code := rawGet(t, e, admin, a1); code != http.StatusOK {
		t.Fatalf("A1 with complete profile: %d %s", code, b)
	}
	rawGet(t, e, admin, a1)
	var n, seq int
	e.db.QueryRow(`SELECT count(*), max(seq) FROM document_numbers WHERE subject = 'I-001' AND year = 2031 AND kind = '1721_A1'`).Scan(&n, &seq)
	if n != 1 || seq < 1 {
		t.Errorf("re-download must reuse the issued number: rows=%d seq=%d", n, seq)
	}
}
