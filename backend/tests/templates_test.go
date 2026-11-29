package tests

import (
	"net/http"
	"testing"
)

func TestDocumentTemplatesAndLetters(t *testing.T) {
	e := newEnv(t)

	t.Run("permissions", func(t *testing.T) {
		if code, _ := e.call(finance, "GET", "/api/admin/templates", nil); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		if code, _ := e.call(auditor, "POST", "/api/admin/templates/offer_letter/versions", map[string]interface{}{}); code != http.StatusForbidden {
			t.Errorf("auditor write: want 403 got %d", code)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/templates", nil); code != http.StatusOK {
			t.Errorf("hr: got %d", code)
		}
	})

	version := func(body string, extra map[string]interface{}) (int, map[string]interface{}) {
		in := map[string]interface{}{"body": body, "signer_name": "Rina", "signer_title": "Head of HR", "valid_days": 7, "change_note": "Perubahan uji"}
		for k, v := range extra {
			in[k] = v
		}
		return e.call(hr, "POST", "/api/admin/templates/warning_letter/versions", in)
	}

	t.Run("a version must only use fields the document provides", func(t *testing.T) {
		if code, _ := version("Halo {{nik}}", nil); code != http.StatusBadRequest {
			t.Errorf("unknown field: want 400 got %d", code)
		}
		if code, _ := version("   ", nil); code != http.StatusBadRequest {
			t.Errorf("empty body: want 400 got %d", code)
		}
		if code, _ := version("Halo {{nama}}", map[string]interface{}{"change_note": ""}); code != http.StatusBadRequest {
			t.Errorf("missing change note: want 400 got %d", code)
		}
		if code, _ := version("Halo {{nama}}", map[string]interface{}{"letterhead_base64": "AAAA", "letterhead_type": "image/gif"}); code != http.StatusBadRequest {
			t.Errorf("gif letterhead: want 400 got %d", code)
		}
		if code, _ := version("Halo {{nama}}", map[string]interface{}{"letterhead_base64": "AAAAAAAAAAAA", "letterhead_type": "image/png"}); code != http.StatusBadRequest {
			t.Errorf("a file that is not a PNG: want 400 got %d", code)
		}
	})

	t.Run("versions are append-only and can be rolled back", func(t *testing.T) {
		_, before := e.call(hr, "GET", "/api/admin/templates/warning_letter", nil)
		n := len(before["versions"].([]interface{}))
		code, out := version("Versi baru untuk {{nama}}", nil)
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, out)
		}
		_, after := e.call(hr, "GET", "/api/admin/templates/warning_letter", nil)
		if len(after["versions"].([]interface{})) != n+1 {
			t.Error("a new version must be added, not replace the old one")
		}
		newest := int(out["version"].(float64))
		if after["active"].(map[string]interface{})["version"].(float64) != float64(newest) {
			t.Error("the new version becomes active")
		}
		if code, _ := e.call(hr, "POST", "/api/admin/templates/warning_letter/versions/1/activate", nil); code != http.StatusOK {
			t.Fatalf("rollback: %d", code)
		}
		_, rolled := e.call(hr, "GET", "/api/admin/templates/warning_letter", nil)
		if rolled["active"].(map[string]interface{})["version"].(float64) != 1 {
			t.Error("rollback must reactivate version 1")
		}
		if code, _ := e.call(hr, "POST", "/api/admin/templates/warning_letter/versions/999/activate", nil); code != http.StatusNotFound {
			t.Errorf("unknown version: want 404 got %d", code)
		}
		if _, err := e.db.Exec(`UPDATE document_template_versions SET body = 'x'`); err == nil {
			t.Error("the database must refuse to edit a saved version")
		}
		if _, err := e.db.Exec(`DELETE FROM document_template_versions`); err == nil {
			t.Error("the database must refuse to delete a saved version")
		}
	})

	t.Run("letters are generated from the active version and audited", func(t *testing.T) {
		setupBonus(t, e)
		e.db.Exec(`DELETE FROM disciplinary_cases WHERE employee_external_id = 'I-001'`)
		_, d := issue(e, hr, "I-001", "verbal", dayOffset(-2))
		id := d["id"].(string)
		var before int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_DOCUMENT'`).Scan(&before)
		code, _ := e.call(hr, "GET", "/api/admin/discipline/"+id+"/letter", nil)
		if code != http.StatusOK {
			t.Fatalf("letter: %d", code)
		}
		var after int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_DOCUMENT'`).Scan(&after)
		if after != before+1 {
			t.Errorf("download must be audited: %d -> %d", before, after)
		}
		if code, _ := e.call(finance, "GET", "/api/admin/discipline/"+id+"/letter", nil); code != http.StatusForbidden {
			t.Errorf("finance: want 403 got %d", code)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/discipline/00000000-0000-0000-0000-000000000000/letter", nil); code != http.StatusNotFound {
			t.Errorf("unknown: want 404 got %d", code)
		}
		if code, _ := e.call(hr, "GET", "/api/admin/people/I-001/certificate", nil); code != http.StatusOK {
			t.Errorf("certificate: %d", code)
		}
		if code, _ := e.call(auditor, "GET", "/api/admin/people/I-001/certificate", nil); code != http.StatusForbidden {
			t.Errorf("auditor certificate: want 403 got %d", code)
		}
	})
}

func TestTemplatePreview(t *testing.T) {
	e := newEnv(t)
	setupBonus(t, e)
	if code, _ := e.call(finance, "POST", "/api/admin/templates/offer_letter/preview", map[string]interface{}{}); code != http.StatusForbidden {
		t.Errorf("finance: want 403 got %d", code)
	}
	var before, after int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'PREVIEW_DOCUMENT'`).Scan(&before)
	if code, _ := e.call(hr, "POST", "/api/admin/templates/offer_letter/preview", map[string]interface{}{"person_type": "none"}); code != http.StatusOK {
		t.Errorf("sample preview: got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/templates/employment_certificate/preview", map[string]interface{}{"person_type": "employee", "person_id": "I-001"}); code != http.StatusOK {
		t.Errorf("employee preview: got %d", code)
	}
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'PREVIEW_DOCUMENT'`).Scan(&after)
	if after != before+2 {
		t.Errorf("every preview is audited: %d -> %d", before, after)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/templates/offer_letter/preview", map[string]interface{}{"person_type": "employee", "person_id": "NOPE"}); code != http.StatusNotFound {
		t.Errorf("unknown employee: want 404 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/templates/offer_letter/preview", map[string]interface{}{"version": 999}); code != http.StatusNotFound {
		t.Errorf("unknown version: want 404 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/templates/nope/preview", map[string]interface{}{}); code != http.StatusNotFound {
		t.Errorf("unknown kind: want 404 got %d", code)
	}
	_, found := e.callList(hr, "/api/admin/templates/people?type=employee&q=i")
	if len(found) == 0 {
		t.Error("the people search should find employees")
	}
	if code, _ := e.callList(employee, "/api/admin/templates/people?q=a"); code != http.StatusForbidden {
		t.Errorf("employee search: want 403 got %d", code)
	}
}
