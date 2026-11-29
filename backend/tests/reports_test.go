package tests

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xuri/excelize/v2"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func TestReports(t *testing.T) {
	e := newEnv(t)
	for _, k := range []string{"headcount", "turnover", "leave", "contracts", "attendance"} {
		if code, out := e.call(hr, "GET", "/api/admin/reports/"+k, nil); code != http.StatusOK || out["columns"] == nil {
			t.Errorf("%s: %d %v", k, code, out)
		}
	}
	if code, _ := e.call(hr, "GET", "/api/admin/reports/nope", nil); code != http.StatusNotFound {
		t.Errorf("unknown kind: want 404 got %d", code)
	}
	if code, _ := e.call(employee, "GET", "/api/admin/reports/headcount", nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	if code, _ := e.call(auditor, "GET", "/api/admin/reports/headcount?format=csv", nil); code != http.StatusForbidden {
		t.Errorf("auditor export: want 403 got %d", code)
	}
	if code, _ := e.call(auditor, "GET", "/api/admin/reports/payroll-cost?period=x", nil); code != http.StatusOK && code != http.StatusBadRequest {
		t.Errorf("auditor payroll-cost: got %d", code)
	}
	if code, _ := e.call(hr, "GET", "/api/admin/reports/payroll-cost?period=not-a-uuid", nil); code != http.StatusBadRequest {
		t.Errorf("bad period: want 400 got %d", code)
	}
	var before int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'EXPORT_REPORT'`).Scan(&before)
	req, _ := e.call(hr, "GET", "/api/admin/reports/headcount?format=csv", nil)
	if req != http.StatusOK {
		t.Fatalf("csv export: %d", req)
	}
	var after int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'EXPORT_REPORT'`).Scan(&after)
	if after != before+1 {
		t.Errorf("export must be audited: %d -> %d", before, after)
	}
}

func TestReportXLSXExport(t *testing.T) {
	e := newEnv(t)
	get := func(a actor) *httptest.ResponseRecorder {
		tok, _ := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
		req, _ := http.NewRequest("GET", "/api/admin/reports/headcount?format=xlsx", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		return w
	}
	if w := get(auditor); w.Code != http.StatusForbidden {
		t.Errorf("auditor xlsx export: want 403 got %d", w.Code)
	}
	var before int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'EXPORT_REPORT'`).Scan(&before)
	w := get(hr)
	if w.Code != http.StatusOK {
		t.Fatalf("hr xlsx export: %d", w.Code)
	}
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatalf("not a workbook: %v", err)
	}
	defer f.Close()
	rows, _ := f.GetRows("Laporan")
	if len(rows) == 0 || rows[0][0] != "Departemen" {
		t.Fatalf("header row = %v", rows)
	}
	if len(rows) > 1 {
		if cell, _ := f.GetCellType("Laporan", "B2"); cell == excelize.CellTypeSharedString || cell == excelize.CellTypeInlineString {
			t.Errorf("a numeric column must not be stored as text, got cell type %v", cell)
		}
		if cell, _ := f.GetCellType("Laporan", "A2"); cell != excelize.CellTypeSharedString && cell != excelize.CellTypeInlineString {
			t.Errorf("a text column must be stored as text, got cell type %v", cell)
		}
	}
	var after int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'EXPORT_REPORT'`).Scan(&after)
	if after != before+1 {
		t.Errorf("export must be audited: %d -> %d", before, after)
	}
}
